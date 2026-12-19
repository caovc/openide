package workbench

import (
	"math/bits"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/ui"
)

// Only the loaded data window participates. Keep the field, the selection
// snapshot and the match bitmap out of tabs that have never opened Find.
type gridFind struct {
	open, restoreFocus bool
	*gridFindSession
}

type gridFindSession struct {
	page                 *datasession.Table
	field                ui.Field
	focus                bool
	query                string
	matches              []uint64
	cell, current, total int
	lang                 i18n.Language
	count, location      string
	before               gridFindAnchor
}

// Preserve the native Shift anchor as well as disjoint rows and cell ranges.
// TableState.Selection refers to the live selection, so keep its keys separately.
type gridFindAnchor struct {
	table               ui.TableState
	rows                []int
	cells               gridCells
	active              int
	rowHeight           float32
	inspecting, dropped bool
}

func (g *scienceGrid) findDisabled() bool {
	return g.stale || g.page == nil || g.Len() == 0 || len(g.page.Columns) == 0 ||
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
		page: g.page, focus: true, cell: -1,
		before: gridFindAnchor{
			table: g.state, rows: slices.Collect(g.selected.All()), cells: g.cells,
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
	g.state, g.cells, g.active = b.table, b.cells, b.active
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

// Search the original values. The 256-byte display preview, row names and
// localized missing-value placeholder are not data cells. A bit per cell also
// bounds memory for a common value matching every row in a continuous window.
func (g *scienceGrid) updateFind() {
	f := &g.find
	if !f.open || f.gridFindSession == nil || f.page != g.page || g.stale {
		return
	}
	query := f.field.Text()
	if f.query == query {
		if f.lang != g.language {
			f.labels(g.language)
		}
		return
	}
	f.query = query
	f.cell, f.current, f.total = -1, 0, 0
	f.matches = f.matches[:0]
	if query == "" {
		g.restoreGridFind()
		f.labels(g.language)
		return
	}
	columns := gridFieldCount(f.page)
	words := (len(f.page.Rows)*columns + 63) / 64
	if cap(f.matches) < words {
		f.matches = make([]uint64, words)
	} else {
		f.matches = f.matches[:words]
		clear(f.matches)
	}
	pattern := newGridFindPattern(query)
	for row, values := range f.page.Rows {
		for col, value := range values[:min(len(values), len(f.page.Columns))] {
			if value != nil && pattern.contains(*value) {
				i := row*columns + col
				f.matches[i/64] |= uint64(1) << uint(i%64)
				f.total++
			}
		}
	}
	// Reference fields share the accepted rows. Visit only active pins,
	// preserving the fast contiguous loop over the ordinary window.
	for _, local := range g.pinLocals {
		if !g.projected(local) {
			continue
		}
		pin := &f.page.PinColumns[local-len(f.page.Columns)-1]
		for row, value := range pin.Values {
			if value != nil && pattern.contains(*value) {
				i := row*columns + local - 1
				f.matches[i/64] |= uint64(1) << uint(i%64)
				f.total++
			}
		}
	}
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
	n := 0
	for _, r := range text {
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
	if !f.open || f.gridFindSession == nil || f.page != g.page || g.stale || f.total == 0 || row < 0 || row >= len(f.page.Rows) || column < 1 || column > gridFieldCount(f.page) {
		return false, false
	}
	i := row*gridFieldCount(f.page) + column - 1
	return f.matches[i/64]&(uint64(1)<<uint(i%64)) != 0, i == f.cell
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
	g.startCells(row, column, true)
	g.revealLoadedRow(row)
	f.labels(g.language)
}

func (f *gridFindSession) position() (int, int) {
	n := gridFieldCount(f.page)
	return f.cell / n, f.cell%n + 1
}

func (f *gridFindSession) labels(lang i18n.Language) {
	f.lang, f.count, f.location = lang, "", ""
	if f.query == "" {
		return
	}
	if f.total == 0 {
		f.count = i18n.Shared(lang, "native.noMatches")
		return
	}
	row, col := f.position()
	f.count = i18n.SharedFormat(lang, "desktop.science.grid.find.count", map[string]string{"current": strconv.Itoa(f.current), "total": strconv.Itoa(f.total)})
	f.location = i18n.SharedFormat(lang, "desktop.science.grid.find.location", map[string]string{"row": strconv.Itoa(f.page.Offset + row + 1), "column": strconv.Itoa(gridFieldNumber(f.page, col))})
}
