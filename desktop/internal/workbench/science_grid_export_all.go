package workbench

import (
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"slices"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/documentio"
)

const (
	gridResultBytes      = 1 << 30
	gridResultBatchBytes = 32 << 20
	gridResultColumns    = 16_384
	gridResultRows       = 10_000_000
	gridResultCells      = 100_000_000
	gridResultWindow     = 64
)

var (
	errScienceResultChanged = errors.New("table export source no longer matches the accepted result")
	errGridResultUnstable   = errors.New("full result requires more than one read without stable paging")
)

// gridResultSinglePage checks the SAS COM bridge's limits. Each ReadTable
// executes its own SELECT. Even a sorted result can reorder ties between
// reads, and neither a row identity nor a snapshot token is available.
func gridResultSinglePage(page *datasession.Table) bool {
	return page != nil && page.Total >= 0 && page.Total <= 500 && page.TotalColumns >= 1 && page.TotalColumns <= 100
}

// These exact diagnostics come from session.R's cell and encoded-frame
// budgets. Never retry an unrelated R condition or a transport failure.
func gridResultPageTooLarge(message string) bool {
	return message == "Table data exceeds 8 MiB. Please request a smaller page" ||
		message == "Session result exceeds 16 MiB"
}

// The caller reserves the existing trusted session for this job. Query only
// the accepted result, never execute code or re-evaluate an object path. A
// pinned preview stays pinned even if the original name was reassigned.
func exportScienceResult(ctx context.Context, path string, source *datasession.Table, req datasession.Request, delimiter rune, headers, safe, includeRowNames bool, fetch func(datasession.Request) (*datasession.Table, error), progress func(done, total int)) error {
	opts := gridFileOptions{headers: headers, safe: safe, includeRowNames: includeRowNames}
	return exportScienceResultWithOptions(ctx, path, source, req, delimiter, opts, fetch, progress)
}

// Captured on the UI thread before the file chooser opens. Every batch
// uses the same field names, encoding and missing-value representation.
type gridFileOptions struct {
	headers, safe, includeRowNames, labels bool
	distinguishEmpty, markMissing          bool
}

func exportScienceResultWithOptions(ctx context.Context, path string, source *datasession.Table, req datasession.Request, delimiter rune, opts gridFileOptions, fetch func(datasession.Request) (*datasession.Table, error), progress func(done, total int)) (err error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	if fetch == nil || delimiter != ',' && delimiter != '\t' {
		return os.ErrInvalid
	}
	if source == nil || source.Stale || source.QueryVersion != 1 || len(source.RejectedColumns) > 0 ||
		source.Name == "" || req.Op != "table" || req.Name != source.Name || req.PreviewID != source.PreviewID ||
		req.Environment != "" || len(req.ObjectPath) != 0 || len(req.ObjectMembers) != 0 || req.AgentCall != "" ||
		source.Total < 0 || source.TotalColumns < 1 || source.SourceTotal != nil && *source.SourceTotal < source.Total ||
		source.Offset < 0 || source.Offset > source.Total-len(source.Rows) ||
		source.ColumnOffset < 0 || source.ColumnOffset > source.TotalColumns-len(source.Columns) ||
		len(source.SourceRows) > 0 && len(source.SourceRows) != len(source.Rows) ||
		len(source.RowNames) > 0 && len(source.RowNames) != len(source.Rows) {
		return errScienceResultChanged
	}
	// StableOnly is explicitly set by the desktop for the bundled R session.
	// Without it, fail closed before touching the file or fetching a page.
	if !req.StableOnly && !gridResultSinglePage(source) {
		return errGridResultUnstable
	}
	if source.TotalColumns > gridResultColumns || source.Total > gridResultRows || source.Total > gridResultCells/source.TotalColumns {
		return documentio.ErrTooLarge
	}
	for _, row := range source.Rows {
		if len(row) != len(source.Columns) {
			return errScienceResultChanged
		}
	}
	if req, err = gridResultRequest(source, req); err != nil {
		return err
	}

	// documentio requires an exact byte length before publishing. A private
	// temporary file holds the encoded batches, never a whole result in RAM
	// or a partly written destination. Only documentio installs the final file.
	before := gridResultStream{ctx: ctx}
	hash := sha256.New()
	before.size, err = documentio.ReadStream(ctx, path, gridResultBytes, func(part []byte) error {
		_, e := hash.Write(part)
		return e
	})
	missing := errors.Is(err, os.ErrNotExist)
	if err != nil && !missing {
		return err
	}
	before.sum = [sha256.Size]byte(hash.Sum(nil))
	temp, err := os.CreateTemp("", "openide-grid-*.tmp")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, temp.Close(), os.Remove(temp.Name())) }()
	data := gridResultStream{ctx: ctx, file: temp}
	hash.Reset()
	output := io.MultiWriter(temp, hash)

	// R limits each request to 25,000 cells. Also bound the combined
	// horizontal slices, not just the individual page received on the wire.
	schema := make([]datasession.Column, source.TotalColumns)
	seen := newGridExportOrdinals(source)
	// A repeated boundary value is not enough to prove two independent
	// windows are still aligned. Keep the first accepted revision across
	// every horizontal window, row batch and retry of an oversized batch.
	if req.StableOnly {
		read, revision := fetch, ""
		fetch = func(q datasession.Request) (*datasession.Table, error) {
			q.ExportWindow, q.ExportStart = true, revision == ""
			part, err := read(q)
			if err != nil {
				return nil, err
			}
			if part == nil || part.ExportRevision == "" || revision != "" && revision != part.ExportRevision {
				return nil, errScienceResultChanged
			}
			revision = part.ExportRevision
			return part, nil
		}
	}
	step := max(1, source.Total)
	if req.StableOnly {
		step = min(req.Limit, 25_000/source.TotalColumns)
	}
	for offset := 0; ; {
		n := min(step, source.Total-offset)
		req.Offset, req.Limit = offset, max(1, n)
		page, err := gridResultBatch(ctx, source, req, schema, fetch)
		if req.StableOnly && n > 1 && errors.Is(err, documentio.ErrTooLarge) {
			// No part of this batch has been written. Retry the same offset,
			// reducing all horizontal windows to the same smaller row count.
			step = n / 2
			continue
		}
		if err != nil {
			return err
		}
		// Only a complete batch consumes source positions. A smaller retry
		// must be free to read the same partial window again.
		if !seen.add(page.SourceRows) {
			return errScienceResultChanged
		}
		selection := gridSelection{
			page: page, rows: make([]int, n), includeRowNames: opts.includeRowNames, labels: opts.labels,
			distinguishEmpty: opts.distinguishEmpty, markMissing: opts.markMissing,
		}
		for i := range selection.rows {
			selection.rows[i] = i
		}
		text, err := selection.encode(ctx, delimiter, opts.headers && offset == 0, opts.safe)
		if err != nil {
			return err
		}
		if int64(len(text)) > gridResultBytes-data.size {
			return documentio.ErrTooLarge
		}
		if _, err = io.WriteString(output, text); err != nil {
			return err
		}
		data.size += int64(len(text))
		offset += n
		if progress != nil {
			progress(offset, source.Total)
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		if offset == source.Total {
			break
		}
	}
	if !seen.unique() {
		return errScienceResultChanged
	}
	data.sum = [sha256.Size]byte(hash.Sum(nil))
	if missing {
		return documentio.WriteAtomicText(ctx, path, &data, nil, gridResultBytes)
	}
	return documentio.WriteAtomicText(ctx, path, &data, &before, gridResultBytes)
}

// A filter can select only a few rows from a much larger source. Use a
// bitmap for dense source IDs, or one 32-bit ordinal per accepted row if
// that costs less. Even the largest supported result takes at most 40 MB.
// Ordinals are R's one-based signed integer positions.
type gridExportOrdinals struct {
	bound  int
	bits   []uint64
	sparse []uint32
}

func newGridExportOrdinals(source *datasession.Table) gridExportOrdinals {
	var seen gridExportOrdinals
	if len(source.SourceRows) == 0 || source.Total == 0 {
		return seen
	}
	seen.bound = 1<<31 - 1
	if source.SourceTotal != nil {
		seen.bound = min(seen.bound, *source.SourceTotal)
	}
	words := (seen.bound-1)/64 + 1
	if words <= max(1, source.Total/2) {
		seen.bits = make([]uint64, words)
	} else {
		seen.sparse = make([]uint32, 0, source.Total)
	}
	return seen
}

func (s *gridExportOrdinals) add(rows []int) bool {
	if s.bound == 0 {
		return len(rows) == 0
	}
	for _, row := range rows {
		if row < 1 || row > s.bound {
			return false
		}
		if s.bits == nil {
			s.sparse = append(s.sparse, uint32(row))
			continue
		}
		i, mask := (row-1)/64, uint64(1)<<((row-1)%64)
		if s.bits[i]&mask != 0 {
			return false
		}
		s.bits[i] |= mask
	}
	return true
}

func (s *gridExportOrdinals) unique() bool {
	slices.Sort(s.sparse)
	for i := 1; i < len(s.sparse); i++ {
		if s.sparse[i] == s.sparse[i-1] {
			return false
		}
	}
	return true
}

func gridResultRequest(source *datasession.Table, req datasession.Request) (datasession.Request, error) {
	// Reconstruct a read-only request. FilterDraft stays local, including
	// paused predicates. Their column identities may still be guarded.
	columns := gridRuleColumns(req)
	if len(columns) > queryMaxFilters+queryMaxSort {
		return datasession.Request{}, errScienceResultChanged
	}
	if req.PreviewID == "" && len(columns) > 0 && len(req.ColumnGuards) == 0 {
		grid := scienceGrid{page: source, request: req}
		guards, rejected := grid.refreshColumns()
		if len(rejected) > 0 {
			return datasession.Request{}, errScienceResultChanged
		}
		req.ColumnGuards = guards
	}
	if req.PreviewID == "" || len(req.ColumnGuards) > 0 {
		if len(req.ColumnGuards) != len(columns) {
			return datasession.Request{}, errScienceResultChanged
		}
		for _, n := range columns {
			if n < 1 || n > source.TotalColumns || !slices.ContainsFunc(req.ColumnGuards, func(g datasession.ColumnGuard) bool {
				return g.Column == n && g.Name != "" && g.Type != "" && g.Paused != gridActiveColumn(req, n)
			}) {
				return datasession.Request{}, errScienceResultChanged
			}
		}
	}
	return datasession.Request{
		Op: "table", Silent: true, StableOnly: req.StableOnly, Name: req.Name, PreviewID: req.PreviewID, Query: req.Query,
		Filters: req.Filters, SortColumn: req.SortColumn, Descending: req.Descending,
		SortKeys: req.SortKeys, ColumnGuards: req.ColumnGuards, Limit: min(250, max(req.Limit, 50)),
	}, nil
}

func gridResultBatch(ctx context.Context, source *datasession.Table, req datasession.Request, schema []datasession.Column, fetch func(datasession.Request) (*datasession.Table, error)) (*datasession.Table, error) {
	n := min(req.Limit, source.Total-req.Offset)
	batch := &datasession.Table{Columns: schema, Rows: make([][]*string, n)}
	for i := range batch.Rows {
		batch.Rows[i] = make([]*string, len(schema))
	}
	bytes, window := 0, gridResultWindow
	for filled := 0; filled < len(schema); {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		// Overlap is a consistency check for R, never a substitute for
		// a provider with stable ordering. SAS always reads the full width.
		start := max(0, filled-1)
		if window == 1 {
			// One column cannot both overlap and advance.
			start = filled
		}
		req.ColumnOffset, req.ColumnLimit = start, len(schema)-start
		if req.StableOnly {
			req.ColumnLimit = min(window, req.ColumnLimit)
		} else if start != 0 || req.Offset != 0 || n != source.Total {
			return nil, errGridResultUnstable
		}
		part, err := fetch(req)
		if req.StableOnly && n <= 1 && req.ColumnLimit > 1 && errors.Is(err, documentio.ErrTooLarge) {
			// A single wide row or a large header still exceeded the frame.
			// Each retry shrinks strictly, down to one indivisible cell.
			window = req.ColumnLimit / 2
			continue
		}
		if err != nil {
			return nil, err
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if part == nil || part.Stale || len(part.RejectedColumns) > 0 || part.QueryVersion != 1 ||
			part.Name != source.Name || part.PreviewID != source.PreviewID ||
			part.Total != source.Total || part.TotalColumns != source.TotalColumns ||
			(part.SourceTotal == nil) != (source.SourceTotal == nil) || part.SourceTotal != nil && *part.SourceTotal != *source.SourceTotal ||
			part.Offset != req.Offset || part.ColumnOffset != start || len(part.Rows) != n || len(part.Columns) != req.ColumnLimit ||
			!gridSourceRowShape(source, part) || (len(part.RowNames) > 0) != (len(source.RowNames) > 0) || len(part.RowNames) > 0 && len(part.RowNames) != n {
			return nil, errScienceResultChanged
		}
		if filled == 0 {
			batch.RowNames = part.RowNames
			batch.SourceRows = part.SourceRows
		} else if !slices.Equal(batch.RowNames, part.RowNames) || !slices.Equal(batch.SourceRows, part.SourceRows) {
			return nil, errScienceResultChanged
		}
		for i, col := range part.Columns {
			j := start + i
			if old, ok := queryPageColumn(source, j+1); ok && old != col {
				return nil, errScienceResultChanged
			}
			if req.Offset > 0 || j < filled {
				if col != schema[j] {
					return nil, errScienceResultChanged
				}
			} else {
				schema[j] = col
			}
			bytes += len(col.Name) + len(col.Storage) + len(col.Type) + len(col.Label) + len(col.Format)
		}
		for i, row := range part.Rows {
			if len(row) != len(part.Columns) || start < filled && !gridResultCellEqual(row[0], batch.Rows[i][start]) {
				return nil, errScienceResultChanged
			}
			if len(part.RowNames) > 0 {
				bytes += len(part.RowNames[i])
			}
			for _, value := range row {
				if value != nil {
					bytes += len(*value)
				}
			}
			copy(batch.Rows[i][start:], row)
		}
		if bytes > gridResultBatchBytes {
			return nil, documentio.ErrTooLarge
		}
		filled = start + req.ColumnLimit
	}
	if req.Offset == 0 {
		for _, guard := range req.ColumnGuards {
			col := schema[guard.Column-1]
			if col.Ambiguous || col.Name != guard.Name || col.Type != guard.Type || col.Format != guard.Format ||
				col.Storage != guard.Storage || col.TimeZone != guard.TimeZone || col.Nested != guard.Nested {
				return nil, errScienceResultChanged
			}
		}
	}
	// A shape check alone cannot detect a same-sized replacement. Compare
	// every overlapping value with the accepted, immutable editor snapshot.
	for i, row := range batch.Rows {
		j := req.Offset + i - source.Offset
		if j < 0 || j >= len(source.Rows) {
			continue
		}
		if len(batch.SourceRows) > 0 && batch.SourceRows[i] != source.SourceRows[j] ||
			len(batch.RowNames) > 0 && batch.RowNames[i] != source.RowNames[j] ||
			!slices.EqualFunc(row[source.ColumnOffset:source.ColumnOffset+len(source.Columns)], source.Rows[j], gridResultCellEqual) {
			return nil, errScienceResultChanged
		}
	}
	return batch, nil
}

func gridResultCellEqual(a, b *string) bool { return a == b || a != nil && b != nil && *a == *b }

// Use documentio's native no-clobber and guarded replacement paths. Stream
// both the saved baseline and staged data through cancellable digest checks.
type gridResultStream struct {
	largeIdentity
	ctx  context.Context
	file *os.File
}

type gridResultReader struct {
	ctx context.Context
	src io.Reader
}

func (r gridResultReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.src.Read(p)
}

func (s *gridResultStream) EqualReader(r io.Reader) (bool, error) {
	return s.largeIdentity.EqualReader(gridResultReader{s.ctx, r})
}

func (s *gridResultStream) WriteTo(w io.Writer) (int64, error) {
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(w, h), gridResultReader{s.ctx, io.NewSectionReader(s.file, 0, s.size)})
	if err != nil {
		return n, err
	}
	if n != s.size || [sha256.Size]byte(h.Sum(nil)) != s.sum {
		return n, io.ErrUnexpectedEOF
	}
	return n, s.ctx.Err()
}
