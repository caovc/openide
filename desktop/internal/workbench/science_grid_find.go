package workbench

import (
	"context"
	"math/bits"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/ui"
)

// Only the loaded data window participates. Keep the field, the selection
// snapshot and the match bitmap out of tabs that have never opened Find.
type gridFind struct {
	open, restoreFocus bool
	*gridFindSession
}

// A cached caret can outlive the Find bar. Allocate the field separately
// so pointers into it cannot retain the page, match bitmap or selection.
type gridFindSession struct {
	gridFindSource
	turn                             gridFindTurn
	outside                          *gridColumnPin
	options                          gridFindOptions
	key                              gridFindKey
	effect                           *ui.EffectState[gridFindResult, gridFindKey]
	pending                          bool
	problem                          gridFindProblem
	field                            *ui.Field
	focus                            bool
	matches                          []uint64
	cell, current, total             int
	reveal                           int // temporarily show a hidden local column
	lang                             i18n.Language
	count, location                  string
	compactLocation                  string
	selectionHint                    string
	startHint, startMark, startScope string
	before                           gridFindAnchor
}

// Preserve the native Shift anchor as well as disjoint rows and cell ranges.
// TableState.Selection refers to the live selection, so keep its keys separately.
type gridFindAnchor struct {
	table               ui.TableState
	rows                []int
	occurrences         []int
	occurrenceBase      int
	cells               gridCells
	active              int
	rowHeight           float32
	inspecting, dropped bool
}

func (g *scienceGrid) findDisabled() bool {
	return g.stale || g.page == nil || g.Len() == 0 ||
		len(g.page.Columns) == 0 && len(g.page.RowNames) != g.Len() ||
		!g.find.open && g.gridInteractionBlocked()
}

func (g *scienceGrid) toggleFind() {
	if g.find.open {
		g.restoreGridFind()
		g.find = gridFind{restoreFocus: g.currentRow() >= 0}
		return
	}
	if g.findDisabled() {
		return
	}
	g.find = gridFind{open: true, gridFindSession: &gridFindSession{
		gridFindSource: newGridFindSource(g), field: new(ui.Field), focus: true, cell: -1,
		// An n-by-zero matrix can still carry explicit row names. They
		// are its only searchable values, independent of index visibility.
		options: gridFindOptions{rowNames: len(g.page.Columns) == 0},
		before: gridFindAnchor{
			table: g.state, rows: slices.Collect(g.selected.All()), cells: g.cells,
			occurrences: slices.Clone(g.occurrenceRows), occurrenceBase: g.occurrenceBase,
			active: g.active, rowHeight: g.rowHeight(), inspecting: g.inspecting, dropped: g.selectionDropped,
		},
	}}
}

func (g *scienceGrid) restoreGridFind() {
	f := &g.find
	if !f.open || f.gridFindSession == nil || f.page != g.page || g.stale {
		return
	}
	b := &f.before
	f.reveal = 0
	g.state, g.cells, g.active = b.table, b.cells, b.active
	g.occurrenceRows, g.occurrenceBase = slices.Clone(b.occurrences), b.occurrenceBase
	// If the user changed row spacing while searching, keep the same
	// top record (and the same fraction of a partially visible record).
	if h := g.rowHeight(); h != b.rowHeight {
		g.state.Scroll.ScrollTo(b.table.Scroll.Offset * h / b.rowHeight)
	}
	g.selected.Clear()
	for _, row := range b.rows {
		g.selected.Add(row)
	}
	g.syncGridSelection()
	g.inspecting, g.selectionDropped = b.inspecting, b.dropped
	g.focusColumn(b.active, false)
}

// Keep ordinary, small literal searches synchronous. Regex work and larger
// snapshots are owned by a cancellable page effect. Neither path reads R or SAS.
func (g *scienceGrid) updateFind() {
	f := &g.find
	if !f.open || f.gridFindSession == nil || f.page != g.page || g.stale {
		return
	}
	// Field.Text includes provisional IME input. Keep the last committed
	// selection and avoid scanning a large page for each candidate.
	if f.field.GetEditor().CompositionActive() {
		return
	}
	key := gridFindKey{query: f.field.Text(), gridFindOptions: f.options}
	if f.key == key {
		if f.lang != g.language || f.startHint == "" {
			f.labels(g.language)
		}
		return
	}
	f.key = key
	f.cell, f.current, f.total = -1, 0, 0
	f.matches = f.matches[:0]
	f.problem, f.pending, f.field.Invalid = gridFindProblem{}, false, false
	if key.query == "" || key.columnOnly && f.outside != nil || key.rowNames && !f.hasRowNames() {
		if key.query == "" {
			f.turn = gridFindTurn{}
		}
		g.restoreGridFind()
		f.labels(g.language)
		return
	}
	small := f.small
	if key.rowNames {
		small = f.smallNames
	}
	if key.regex || !small || len(key.query) > gridFindLiveBytes {
		if f.effect == nil {
			f.effect = ui.NewEffectKeyed(f.gridFindSource.search).Sequential()
		}
		f.pending = true
		g.restoreGridFind()
		f.labels(g.language)
		return
	}
	g.applyGridFind(f.scan(context.Background(), key, f.matches))
}

func (g *scienceGrid) applyGridFind(result gridFindResult) {
	f := &g.find
	f.matches, f.total, f.problem = result.matches, result.total, result.problem
	f.pending, f.field.Invalid = false, result.problem != (gridFindProblem{})
	if f.total == 0 {
		g.restoreGridFind()
		f.labels(g.language)
		return
	}
	g.moveFind(false)
}

// Build the KMP prefix table once per edit. Even a long, repeated prefix
// followed by a mismatch costs one linear pass and no allocation per cell.
type gridFindPattern struct {
	chars  []rune
	prefix []int
}

func newGridFindPattern(query string) gridFindPattern {
	chars := []rune(query)
	p := gridFindPattern{chars: chars, prefix: make([]int, len(chars))}
	for i, r := range chars {
		chars[i] = gridFindFold(r)
		if i > 0 {
			p.prefix[i] = p.advance(p.prefix[i-1], chars[i])
		}
	}
	return p
}

// Use the smallest rune in the Unicode simple-fold cycle so that, for
// example, both Greek lowercase sigmas match their common uppercase form.
func gridFindFold(r rune) rune {
	for {
		next := unicode.SimpleFold(r)
		if next <= r {
			return next
		}
		r = next
	}
}

func (p gridFindPattern) advance(n int, r rune) int {
	for n > 0 && p.chars[n] != r {
		n = p.prefix[n-1]
	}
	if p.chars[n] == r {
		n++
	}
	return n
}

func (p gridFindPattern) contains(text string) bool {
	return p.containsContext(context.Background(), text)
}

func (p gridFindPattern) containsContext(ctx context.Context, text string) bool {
	if len(p.chars) == 0 {
		return true
	}
	if len(text) < len(p.chars) {
		return false
	}
	// Quickly rule out large cells without the final character. Byte search
	// is safe only when the entire case-fold cycle fits in two ASCII bytes.
	if len(text) >= 4096 {
		last := p.chars[len(p.chars)-1]
		alt := unicode.SimpleFold(last)
		if last <= unicode.MaxASCII && alt <= unicode.MaxASCII && unicode.SimpleFold(alt) == last &&
			strings.IndexByte(text, byte(last)) < 0 && (alt == last || strings.IndexByte(text, byte(alt)) < 0) {
			return false
		}
	}
	n, check := 0, gridFindCheckBytes
	for at, r := range text {
		if at >= check {
			if ctx.Err() != nil {
				return false
			}
			check = at + gridFindCheckBytes
		}
		if r > unicode.MaxASCII {
			r = gridFindFold(r)
		} else if 'a' <= r && r <= 'z' {
			r -= 'a' - 'A'
		}
		n = p.advance(n, r)
		if n == len(p.chars) {
			return true
		}
	}
	return false
}

func (g *scienceGrid) findHit(row, column int) (matched, current bool) {
	f := &g.find
	if !f.open || f.gridFindSession == nil || f.page != g.page || g.stale || f.total == 0 || row < 0 || row >= len(f.page.Rows) || column < 0 || column > gridFieldCount(f.page) {
		return false, false
	}
	i := f.resultBit(row, column)
	if i < 0 {
		return false, false
	}
	return f.matches[i/64]&(uint64(1)<<uint(i%64)) != 0, i == f.cell
}

// A split can shrink after Find used the previous frame's viewport.
// Once the new headers and body are measured, keep only the still-active
// match in view. Normal scrolling must not snap back to it each frame.
func (g *scienceGrid) revealResizedFind() bool {
	row := g.currentRow()
	if _, current := g.findHit(row, g.active); !current {
		return false
	}
	scroll := &g.state.Scroll
	x, y := scroll.OffsetX, scroll.Offset
	g.focusColumn(g.active, true)
	g.revealLoadedRow(row)
	return scroll.OffsetX != x || scroll.Offset != y
}

// Move in row-major order. Skip whole empty words and wrap at either end.
func (g *scienceGrid) moveFind(back bool) {
	f := &g.find
	if !f.open || f.gridFindSession == nil || f.page != g.page || f.total == 0 || g.stale {
		return
	}
	if back {
		if f.current <= 1 {
			f.current = f.total
			f.cell = len(f.matches) * 64
		} else {
			f.current--
		}
		i := f.cell - 1
		word := f.matches[i/64] & (^uint64(0) >> uint(63-i%64))
		for word == 0 {
			i = i/64*64 - 1
			word = f.matches[i/64]
		}
		f.cell = i/64*64 + bits.Len64(word) - 1
	} else {
		if f.current >= f.total {
			f.current = 0
			f.cell = -1
		}
		f.current++
		i := f.cell + 1
		word := f.matches[i/64] & (^uint64(0) << uint(i%64))
		for word == 0 {
			i = (i/64 + 1) * 64
			word = f.matches[i/64]
		}
		f.cell = i/64*64 + bits.TrailingZeros64(word)
	}
	row, column := f.position()
	if g.inspecting && g.viewport < 580 {
		g.inspecting = false
	}
	// Keep only the active hidden match visible. Changing this override
	// moves other headers too, so reveal the new target after layout.
	previous := f.reveal
	f.reveal = 0
	if f.key.rowNames {
		g.selectGridRow(row)
		g.revealLoadedRow(row)
		f.labels(g.language)
		return
	}
	if column <= len(g.page.Columns) && !g.columnShown(column) {
		f.reveal = column
	}
	g.startCells(row, column, previous == f.reveal)
	if previous != f.reveal {
		g.pendingColumn = column
	}
	g.revealLoadedRow(row)
	f.labels(g.language)
}

// The active key describes the completed bitmap. The draft option may
// already have changed while an IME is still composing text.
func (f *gridFindSession) resultBit(row, column int) int {
	if column == 0 || f.key.rowNames {
		if column == 0 && f.key.rowNames {
			return row
		}
		return -1
	}
	if f.key.columnOnly {
		if column != f.startColumn {
			return -1
		}
		return row
	}
	return row*gridFieldCount(f.page) + column - 1
}

func (f *gridFindSession) position() (int, int) {
	if f.key.rowNames {
		return f.cell, 0
	}
	if f.key.columnOnly {
		return f.cell, f.startColumn
	}
	n := gridFieldCount(f.page)
	return f.cell / n, f.cell%n + 1
}

func (f *gridFindSession) labels(lang i18n.Language) {
	if f.lang != lang || f.startHint == "" {
		if pin, ok := f.startField(); ok {
			number := pin.absolute
			name := gridText(recordColumnName(lang, pin.field, number))
			f.startMark = "#" + strconv.Itoa(number)
			f.startHint = i18n.SharedFormat(lang, "desktop.science.grid.find.startHint", map[string]string{"column": strconv.Itoa(number), "field": name})
			f.startScope = i18n.SharedFormat(lang, "desktop.science.grid.find.startScope", map[string]string{"column": strconv.Itoa(number)})
			if f.outside != nil {
				f.startHint = i18n.SharedFormat(lang, "desktop.science.grid.find.outside", map[string]string{"column": strconv.Itoa(number), "field": name})
				f.startScope = i18n.SharedFormat(lang, "desktop.science.grid.find.outsideScope", map[string]string{"column": strconv.Itoa(number)})
			}
		} else {
			f.startHint = i18n.Shared(lang, "desktop.science.grid.find.noColumn")
		}
	}
	f.lang, f.count, f.location, f.compactLocation = lang, "", "", ""
	f.selectionHint = ""
	if f.pending {
		f.count = i18n.Shared(lang, "desktop.editorFind.loading")
		return
	}
	if f.key.query == "" || f.field.Invalid {
		return
	}
	if f.options.columnOnly && f.outside != nil || f.options.rowNames && !f.hasRowNames() {
		f.count = i18n.Shared(lang, "desktop.science.grid.find.paused")
		return
	}
	if f.total == 0 {
		f.count = i18n.Shared(lang, "native.noMatches")
		return
	}
	row, col := f.position()
	f.count = i18n.SharedFormat(lang, "desktop.science.grid.find.count", map[string]string{"current": strconv.Itoa(f.current), "total": strconv.Itoa(f.total)})
	r := strconv.Itoa(f.page.Offset + row + 1)
	if f.key.rowNames {
		name := gridText(f.page.RowNames[row])
		f.location = i18n.SharedFormat(lang, "desktop.science.grid.find.rowLocation", map[string]string{"row": r, "name": name})
		f.compactLocation = r + " · " + name
		f.selectionHint = i18n.SharedFormat(lang, "desktop.science.grid.find.selectRowsHint", map[string]string{"keys": gridFindColumnKeys})
		return
	}
	c := strconv.Itoa(gridFieldNumber(f.page, col))
	f.location = i18n.SharedFormat(lang, "desktop.science.grid.find.location", map[string]string{"row": r, "column": c})
	f.compactLocation = i18n.SharedFormat(lang, "desktop.science.grid.find.compactLocation", map[string]string{"row": r, "column": c})
	f.selectionHint = i18n.SharedFormat(lang, "desktop.science.grid.find.selectColumnHint", map[string]string{
		"column": c, "rows": strconv.Itoa(len(f.page.Rows)), "keys": gridFindColumnKeys,
	})
}
