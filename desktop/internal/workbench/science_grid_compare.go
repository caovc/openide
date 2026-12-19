package workbench

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/ui"
)

// Compare the raw text the bridge supplied, including empty and missing values.
// Only the display is bounded. Never infer object equality from structural previews.
type gridCompare struct {
	open, different, nested, bounded bool
	cells                            []gridCompareCell
	lines                            []gridCompareLine
	changes                          []int
	list                             ui.ListState
}

type gridCompareCell struct {
	title, position string
	raw             *string
	nested          bool
}

type gridCompareLine struct {
	parts   [3]gridComparePart
	changed bool
}

type gridComparePart struct {
	before, mark, after string
	placeholder         bool
}

func (g *scienceGrid) canCompareValues() bool {
	if g.page == nil || g.stale || g.page.Stale || g.selected.Len() > 3 {
		return false
	}
	left, right := g.cellColumns()
	n := g.selected.Len() * (right - left + 1)
	return left > 0 && right <= len(g.page.Columns) && (n == 2 || n == 3)
}

func (g *scienceGrid) openComparison() {
	if !g.canCompareValues() {
		return
	}
	d := gridCompare{}
	left, right := g.cellColumns()
	for _, row := range g.selection().rows {
		if right > len(g.page.Rows[row]) {
			return
		}
		for pos := left; pos <= right; pos++ {
			col := g.selectedColumn(pos)
			if col > len(g.page.Rows[row]) {
				return
			}
			column := g.page.Columns[col-1]
			position := i18n.SharedFormat(g.language, "desktop.science.grid.compare.location", map[string]string{
				"row": strconv.Itoa(g.page.Offset + row + 1), "column": strconv.Itoa(g.page.ColumnOffset + col),
			})
			if name := g.rowName(row); name != "" {
				position += " · " + gridText(name)
			}
			cell := gridCompareCell{title: gridText(column.Name), position: position, raw: g.raw(row, col), nested: column.Nested}
			d.nested = d.nested || cell.nested
			d.cells = append(d.cells, cell)
		}
	}
	if len(d.cells) != (right-left+1)*g.selected.Len() {
		return
	}
	d.prepare(g.language)
	d.open = true
	g.compare = d
}

const gridCompareMaxLines = 512

func (d *gridCompare) prepare(lang i18n.Language) {
	var lines [3][]string
	first := d.cells[0].raw
	height := 1
	for i, cell := range d.cells {
		raw := cell.raw
		if (first == nil) != (raw == nil) || raw != nil && first != nil && *raw != *first {
			d.different = true
		}
		if raw == nil || *raw == "" {
			continue
		}
		value := *raw
		if len(value) > gridDetailBytes {
			end := gridDetailBytes
			for end > 0 && !utf8.RuneStart(value[end]) {
				end--
			}
			value = value[:end]
			d.bounded = true
		}
		lines[i] = strings.SplitN(value, "\n", gridCompareMaxLines+1)
		if len(lines[i]) > gridCompareMaxLines {
			lines[i] = lines[i][:gridCompareMaxLines]
			d.bounded = true
		}
		height = max(height, len(lines[i]))
	}
	d.lines = make([]gridCompareLine, height)
	for row := range d.lines {
		line := &d.lines[row]
		var values [3]string
		for i, cell := range d.cells {
			part := &line.parts[i]
			if row < len(lines[i]) {
				values[i] = lines[i][row]
			} else {
				part.placeholder = true
				switch {
				case row == 0 && cell.raw == nil:
					values[i] = i18n.Shared(lang, "desktop.scienceGrid.missingValue")
				case row == 0:
					values[i] = i18n.Shared(lang, "desktop.scienceGrid.emptyString")
				default:
					values[i] = "—"
				}
			}
			if values[i] != values[0] || part.placeholder != line.parts[0].placeholder {
				line.changed = true
			}
		}
		if line.changed {
			d.changes = append(d.changes, row)
		}
		d.annotate(line, values[:len(d.cells)])
	}
	if len(d.changes) > 0 {
		d.list.ScrollTo(d.changes[0], ui.ListCenter)
	}
}

// Align by physical line, then mark the range between the common prefix and
// suffix across all cells. The work is linear even for very long repeated text.
func (d *gridCompare) annotate(line *gridCompareLine, values []string) {
	var text [3][]rune
	for i, value := range values {
		text[i] = []rune(value)
	}
	prefix, suffix := 0, 0
	if line.changed {
		prefix, suffix = len(text[0]), len(text[0])
		for i := 1; i < len(values); i++ {
			if line.parts[i].placeholder || line.parts[0].placeholder {
				prefix, suffix = 0, 0
				break
			}
			a, b := text[0], text[i]
			p := 0
			for p < min(prefix, len(b)) && a[p] == b[p] {
				p++
			}
			prefix = p
			s := 0
			for s < min(suffix, len(b)-p, len(a)-p) && a[len(a)-1-s] == b[len(b)-1-s] {
				s++
			}
			suffix = s
		}
	}
	display := func(r []rune) string {
		if len(r) > 128 {
			d.bounded = true
			return gridWhitespace.Replace(string(r[:128])) + "…"
		}
		return gridWhitespace.Replace(string(r))
	}
	for i := range values {
		part, r := &line.parts[i], text[i]
		if !line.changed {
			part.after = display(r)
			continue
		}
		if prefix > 8 {
			d.bounded = true
			part.before = "…" + display(r[prefix-6:prefix])
		} else {
			part.before = display(r[:prefix])
		}
		part.mark = display(r[prefix : len(r)-suffix])
		part.after = display(r[len(r)-suffix:])
	}
}

func (d *gridCompare) neighbor(forward bool) int {
	row := d.list.Selected()
	if forward {
		for _, n := range d.changes {
			if n > row {
				return n
			}
		}
	} else {
		for i := len(d.changes) - 1; i >= 0; i-- {
			if d.changes[i] < row {
				return d.changes[i]
			}
		}
	}
	return -1
}
