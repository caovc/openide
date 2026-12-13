package workbench

import (
	"math"
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

// gridDigitFormat is presentation for one absolute column. The name has to
// still match, so a different field that lands on that ordinal is not rounded.
type gridDigitFormat struct {
	absolute int
	name     string
	digits   int
}

func (g *scienceGrid) digitFormat(column int) (int, bool) {
	if g == nil || g.page == nil || column < 1 || column > len(g.page.Columns) {
		return 0, false
	}
	absolute := g.page.ColumnOffset + column
	name := g.page.Columns[column-1].Name
	for _, item := range g.digitFormats {
		if item.absolute == absolute && item.name == name {
			return item.digits, true
		}
	}
	return 0, false
}

// displayCell rounds a finite plain decimal for the grid preview. Exponent
// text, infinities, NaN and tokens such as ".A" stay as returned, and a
// non-numeric column never uses a leftover format.
func (g *scienceGrid) displayCell(column int, raw string) string {
	digits, ok := g.digitFormat(column)
	if ok && gridKindOf(g.page.Columns[column-1]) == gridNumber {
		if shown, ok := gridFixedDecimals(raw, digits); ok {
			return shown
		}
	}
	return gridText(raw)
}

func gridFixedDecimals(text string, digits int) (string, bool) {
	if digits < 0 || digits > 8 || text == "" || len(text) > 128 {
		return "", false
	}
	if strings.ContainsAny(text, "eExX_\n\r\t") {
		return "", false
	}
	value, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	if err != nil || math.IsInf(value, 0) || math.IsNaN(value) {
		return "", false
	}
	return strconv.FormatFloat(value, 'f', digits, 64), true
}

func (g *scienceGrid) setDisplayDigits(column, digits int) {
	if g == nil || g.page == nil || digits < 0 || digits > 8 || column < 1 || column > len(g.page.Columns) {
		return
	}
	col := g.page.Columns[column-1]
	if gridKindOf(col) != gridNumber {
		return
	}
	item := gridDigitFormat{absolute: g.page.ColumnOffset + column, name: col.Name, digits: digits}
	for i, existing := range g.digitFormats {
		if existing.absolute != item.absolute {
			continue
		}
		if existing == item {
			return
		}
		g.digitFormats[i] = item
		g.previews = make([][]string, len(g.page.Rows))
		return
	}
	g.digitFormats = append(g.digitFormats, item)
	g.previews = make([][]string, len(g.page.Rows))
}

func (g *scienceGrid) clearDisplayDigits(column int) {
	if g == nil || g.page == nil || column < 1 || column > len(g.page.Columns) {
		return
	}
	absolute := g.page.ColumnOffset + column
	kept := make([]gridDigitFormat, 0, len(g.digitFormats))
	removed := false
	for _, item := range g.digitFormats {
		if item.absolute == absolute {
			removed = true
			continue
		}
		kept = append(kept, item)
	}
	if !removed {
		return
	}
	g.digitFormats = kept
	g.previews = make([][]string, len(g.page.Rows))
}

// retainDigitFormats drops a format whose column is in this window but is no
// longer the same numeric field. A format for a column outside the window
// stays, so scrolling back does not forget it.
func (g *scienceGrid) retainDigitFormats(page *datasession.Table) {
	if page == nil || len(g.digitFormats) == 0 {
		return
	}
	kept := make([]gridDigitFormat, 0, len(g.digitFormats))
	for _, item := range g.digitFormats {
		local := item.absolute - page.ColumnOffset
		if local >= 1 && local <= len(page.Columns) {
			col := page.Columns[local-1]
			if col.Name != item.name || gridKindOf(col) != gridNumber {
				continue
			}
		}
		kept = append(kept, item)
	}
	g.digitFormats = kept
}

// gridFormatDecimalDigits reads a w.d precision already stored on the column.
// The fractional part must be one digit from 0 through 8, and the width must
// contain a digit, so a note, a bare trailing dot, or a longer fraction is
// not a preview precision. Callers still have to require a numeric column:
// a datetime format can end in the same shape and must not be rounded.
func gridFormatDecimalDigits(format string) (int, bool) {
	format = strings.TrimSpace(format)
	if format == "" || len(format) > 128 {
		return 0, false
	}
	dot := strings.LastIndex(format, ".")
	if dot <= 0 || dot == len(format)-1 {
		return 0, false
	}
	fraction := format[dot+1:]
	if len(fraction) != 1 || fraction[0] < '0' || fraction[0] > '8' {
		return 0, false
	}
	width := false
	for _, r := range format[:dot] {
		switch {
		case r >= '0' && r <= '9':
			width = true
		case r >= 'A' && r <= 'Z', r >= 'a' && r <= 'z':
		default:
			return 0, false
		}
	}
	if !width {
		return 0, false
	}
	return int(fraction[0] - '0'), true
}

func (g *scienceGrid) gridDecimalMenu(menu *ui.MenuItems, column int) {
	if g.page == nil || column < 1 || column > len(g.page.Columns) {
		return
	}
	col := g.page.Columns[column-1]
	if gridKindOf(col) != gridNumber {
		return
	}
	digits, active := g.digitFormat(column)
	if menu.Item(i18n.Shared(g.language, "desktop.science.grid.context.twoDecimals")).Icon(icons.Hash).Checked(active && digits == 2).Clicked() {
		g.setDisplayDigits(column, 2)
	}
	if precision, ok := gridFormatDecimalDigits(col.Format); ok {
		label := i18n.SharedFormat(g.language, "desktop.science.grid.context.formatDecimals", map[string]string{"digits": strconv.Itoa(precision)})
		if menu.Item(label).Icon(icons.Hash).Checked(active && digits == precision).Clicked() {
			g.setDisplayDigits(column, precision)
		}
	}
	if menu.Item(i18n.Shared(g.language, "desktop.science.grid.context.restoreDecimals")).Icon(icons.Undo2).Disabled(!active).Clicked() {
		g.clearDisplayDigits(column)
	}
}
