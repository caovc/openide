package workbench

import (
	"bytes"
	"context"
	"sort"
	"strings"
	"time"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/editorview"
	"github.com/caovc/openide/integrations"
	"github.com/caovc/openide/integrations/rcode"
)

// Keep a small navigation menu per open editor. The full source and
// the provider's ranges belong to the worker only.
const (
	scienceRSectionLimit     = 128
	scienceRSectionLineLimit = 256 << 10
)

type scienceRSection struct {
	line, end      int
	title          string
	fold, provided bool
}

type scienceRSections struct {
	items     []scienceRSection
	omittedAt int
}

// at returns the section containing this zero-based line, or -1 for
// the preamble and any headings beyond the menu limit.
func (s *scienceRSections) at(line int) int {
	if s.omittedAt > 0 && line >= s.omittedAt {
		return -1
	}
	return sort.Search(len(s.items), func(i int) bool { return s.items[i].line > line }) - 1
}

func scienceRSectionTitle(line string) string {
	line = strings.TrimSpace(line)
	if len(line) < 7 || line[0] != '#' {
		return ""
	}
	line = strings.TrimLeft(line, "#")
	if line == "" || line[0] == '\'' {
		return ""
	}
	tail := line[len(line)-1]
	if tail != '-' && tail != '=' && tail != '#' {
		return ""
	}
	end := len(line)
	for end > 0 && line[end-1] == tail {
		end--
	}
	if len(line)-end < 4 || end == 0 || line[end-1] != ' ' && line[end-1] != '\t' {
		return ""
	}
	// Do not let a short title keep a large physical line alive.
	return strings.Clone(truncateDisplayText(strings.TrimSpace(line[:end]), 96))
}

// Scan top-level comment headings without interpreting R, loading a
// workspace or changing the script cell and expression boundaries.
func scienceRSectionRanges(ctx context.Context, text []byte, folds []editorview.FoldRange) ([]editorview.FoldRange, *scienceRSections) {
	if ctx.Err() != nil || len(text) > foldIndentLimit ||
		!bytes.Contains(text, []byte("----")) && !bytes.Contains(text, []byte("====")) && !bytes.Contains(text, []byte("####")) {
		return folds, nil
	}
	var index scienceRSections
	var scanner rcode.Scanner
	line := 0
	for raw := range bytes.SplitSeq(text, []byte{'\n'}) {
		if ctx.Err() != nil || len(raw) > scienceRSectionLineLimit {
			return folds, nil
		}
		source := string(raw)
		// A pending assignment or if condition still owns its next
		// statement even at brace depth zero.
		if scanner.TopLevel() && !scanner.Incomplete() {
			if title := scienceRSectionTitle(source); title != "" {
				if len(index.items) == scienceRSectionLimit {
					index.omittedAt = line
					break
				}
				index.items = append(index.items, scienceRSection{line: line, end: line, title: title})
			}
		}
		if n := len(index.items); n > 0 && strings.TrimSpace(source) != "" {
			entry := &index.items[n-1]
			entry.end, entry.fold = line, line > entry.line
		}
		scanner.Scan(source)
		if scanner.TopLevel() && !scanner.Incomplete() {
			scanner = rcode.Scanner{}
		}
		line++
	}
	if len(index.items) == 0 || ctx.Err() != nil {
		return folds, nil
	}
	// Sections do not overlap one another. A provider's existing range
	// can only cross a section at its start or end. Leave identical
	// start lines to the provider too, since the editor keeps one fold
	// per starting line. Preserve full containment in either direction.
	for _, other := range folds {
		if ctx.Err() != nil {
			return folds, nil
		}
		if other.StartLine < 0 || other.EndLine <= other.StartLine || index.omittedAt == 0 && other.EndLine >= line {
			continue
		}
		if i := index.at(other.StartLine); i >= 0 {
			entry := &index.items[i]
			if other.StartLine == entry.line && other.EndLine == entry.end {
				entry.provided = true
			} else if other.StartLine == entry.line || other.StartLine <= entry.end && other.EndLine > entry.end {
				entry.fold = false
			}
		}
		if i := index.at(other.EndLine); i >= 0 {
			entry := &index.items[i]
			if other.StartLine < entry.line && other.EndLine < entry.end {
				entry.fold = false
			}
		}
	}
	for _, entry := range index.items {
		if entry.fold && !entry.provided {
			folds = append(folds, editorview.FoldRange{StartLine: entry.line, EndLine: entry.end})
		}
	}
	return folds, &index
}

func scienceRSectionDocument(p *project, d *document) bool {
	// Locking a document does not change its revision or folding source.
	// Keep the index current while locked so unlocking needs no new edit.
	return scienceSource(p, d) == &integrations.R && !d.large
}

// Fold providers and language servers must remain authoritative. Calculate
// the additions before installing a single set of ranges, so refreshing a
// provider does not transiently expand the user's collapsed sections.
func (a *App) finishDocumentFoldRanges(p *project, d *document, ranges []core.FoldingRange, revision int) {
	if !scienceRSectionDocument(p, d) || d.view.TextSnapshot().Len() > foldIndentLimit {
		setDocumentFoldRanges(d, ranges)
		a.startDefaultFolds(p, d, ranges, revision)
		return
	}
	f := &d.folds
	snapshot, generation, path := d.view.TextSnapshot(), f.generation, d.path
	f.cancel = a.background(p, 10*time.Second, func(ctx context.Context) func(*App) {
		folds, sections := scienceRSectionRanges(ctx, snapshot.Bytes(), documentFoldRanges(ranges))
		return func(a *App) {
			if p.docs.find(d.id) != d || f.generation != generation || d.path != path ||
				d.view.Revision() != revision || !snapshot.Same(d.view.TextSnapshot()) {
				return
			}
			f.cancel, f.sections = nil, sections
			d.view.SetFoldRanges(folds)
			a.startDefaultFolds(p, d, ranges, revision)
		}
	})
}
