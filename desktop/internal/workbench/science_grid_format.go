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
// Percent multiplies the returned proportion by 100. A plain digit count does
// not. Parentheses are PERCENT's negative style; PERCENTN keeps a minus sign.
type gridDigitFormat struct {
	absolute    int
	name        string
	digits      int
	percent     bool
	parentheses bool
}

func (g *scienceGrid) digitFormat(column int) (int, bool) {
	item, ok := g.columnDigitFormat(column)
	if !ok {
		return 0, false
	}
	return item.digits, true
}

func (g *scienceGrid) columnDigitFormat(column int) (gridDigitFormat, bool) {
	if g == nil || g.page == nil || column < 1 || column > len(g.page.Columns) {
		return gridDigitFormat{}, false
	}
	absolute := g.page.ColumnOffset + column
	name := g.page.Columns[column-1].Name
	for _, item := range g.digitFormats {
		if item.absolute == absolute && item.name == name {
			return item, true
		}
	}
	return gridDigitFormat{}, false
}

// displayCell applies one numeric preview. A percent format multiplies by
// 100. Anything else uses a fixed decimal count. Exponent text, infinities,
// NaN and tokens such as ".A" stay as returned, and a non-numeric column
// never uses a leftover format.
func (g *scienceGrid) displayCell(column int, raw string) string {
	item, ok := g.columnDigitFormat(column)
	if !ok || gridKindOf(g.page.Columns[column-1]) != gridNumber {
		return gridText(raw)
	}
	col := g.page.Columns[column-1]
	if item.percent {
		digits, parentheses, ok := gridPercentStyle(col)
		if ok && digits == item.digits && parentheses == item.parentheses {
			if shown, ok := gridPercentPreview(raw, digits, parentheses); ok {
				return shown
			}
		}
		return gridText(raw)
	}
	if shown, ok := gridFixedDecimals(raw, item.digits); ok {
		return shown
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
	g.storeDigitFormat(gridDigitFormat{absolute: g.page.ColumnOffset + column, name: col.Name, digits: digits})
}

func (g *scienceGrid) setPercentDisplay(column int) {
	if g == nil || g.page == nil || column < 1 || column > len(g.page.Columns) {
		return
	}
	col := g.page.Columns[column-1]
	digits, parentheses, ok := gridPercentStyle(col)
	if !ok {
		return
	}
	g.storeDigitFormat(gridDigitFormat{
		absolute: g.page.ColumnOffset + column, name: col.Name, digits: digits,
		percent: true, parentheses: parentheses,
	})
}

func (g *scienceGrid) storeDigitFormat(item gridDigitFormat) {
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
			if item.percent {
				digits, parentheses, ok := gridPercentStyle(col)
				if !ok || digits != item.digits || parentheses != item.parentheses {
					continue
				}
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

// gridPercentStyle reads a native SAS PERCENT or PERCENTN format already
// stored on the column. Length must be positive: a haven format on an
// ordinary R vector is metadata, not a conversion. The fractional digit must
// already be one digit from 0 through 8, so PERCENT8. does not invent a
// precision. The preview multiplies by 100. It does not pad to the format
// width or choose BEST notation.
func gridPercentStyle(col datasession.Column) (int, bool, bool) {
	if col.Length <= 0 || gridKindOf(col) != gridNumber {
		return 0, false, false
	}
	name := gridSASFormatName(col.Format)
	if name != "PERCENT" && name != "PERCENTN" {
		return 0, false, false
	}
	parentheses := name == "PERCENT"
	digits, ok := gridFormatDecimalDigits(col.Format)
	if !ok {
		return 0, false, false
	}
	return digits, parentheses, true
}

// gridPercentPreview shifts a plain decimal two places and appends %. PERCENT
// wraps a negative in parentheses. PERCENTN keeps a minus sign. The percent
// sign sits at the end of the number, inside the parentheses when those are
// used. Width padding is not applied.
func gridPercentPreview(text string, digits int, parentheses bool) (string, bool) {
	if digits < 0 || digits > 8 || text == "" || len(text) > 128 {
		return "", false
	}
	if strings.ContainsAny(text, "eExX_%\n\r\t,()") {
		return "", false
	}
	body := strings.TrimSpace(text)
	if body == "" || strings.ContainsAny(body, " ") {
		return "", false
	}
	negative := false
	switch body[0] {
	case '-':
		negative = true
		body = body[1:]
	case '+':
		body = body[1:]
	}
	if body == "" || strings.Count(body, ".") > 1 {
		return "", false
	}
	whole, frac, _ := strings.Cut(body, ".")
	if (whole == "" && frac == "") || !decimalDigitsOnly(whole) || !decimalDigitsOnly(frac) {
		return "", false
	}
	if whole == "" {
		whole = "0"
	}
	whole, frac = shiftDecimalRight(whole, frac, 2)
	whole, frac = roundDecimalPlaces(whole, frac, digits)
	number := whole
	if digits > 0 {
		number += "." + frac
	}
	if negative && !decimalAllZero(whole, frac) {
		if parentheses {
			return "(" + number + "%)", true
		}
		return "-" + number + "%", true
	}
	return number + "%", true
}

func decimalDigitsOnly(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func decimalAllZero(whole, frac string) bool {
	for i := 0; i < len(whole); i++ {
		if whole[i] != '0' {
			return false
		}
	}
	for i := 0; i < len(frac); i++ {
		if frac[i] != '0' {
			return false
		}
	}
	return true
}

func shiftDecimalRight(whole, frac string, places int) (string, string) {
	if len(frac) < places {
		return trimDecimalInt(whole + frac + strings.Repeat("0", places-len(frac))), ""
	}
	return trimDecimalInt(whole + frac[:places]), frac[places:]
}

func trimDecimalInt(s string) string {
	i := 0
	for i+1 < len(s) && s[i] == '0' {
		i++
	}
	return s[i:]
}

func roundDecimalPlaces(whole, frac string, digits int) (string, string) {
	if len(frac) <= digits {
		return trimDecimalInt(whole), frac + strings.Repeat("0", digits-len(frac))
	}
	keep := frac[:digits]
	if frac[digits] < '5' {
		return trimDecimalInt(whole), keep
	}
	return incrementDecimal(trimDecimalInt(whole), keep)
}

func incrementDecimal(whole, frac string) (string, string) {
	fraction := []byte(frac)
	for i := len(fraction) - 1; i >= 0; i-- {
		if fraction[i] < '9' {
			fraction[i]++
			return whole, string(fraction)
		}
		fraction[i] = '0'
	}
	integer := []byte(whole)
	for i := len(integer) - 1; i >= 0; i-- {
		if integer[i] < '9' {
			integer[i]++
			return string(integer), string(fraction)
		}
		integer[i] = '0'
	}
	return "1" + string(integer), string(fraction)
}

func (g *scienceGrid) gridDecimalMenu(menu *ui.MenuItems, column int) {
	if g.page == nil || column < 1 || column > len(g.page.Columns) {
		return
	}
	col := g.page.Columns[column-1]
	if gridKindOf(col) != gridNumber {
		return
	}
	item, active := g.columnDigitFormat(column)
	if menu.Item(i18n.Shared(g.language, "desktop.science.grid.context.twoDecimals")).Icon(icons.Hash).Checked(active && !item.percent && item.digits == 2).Clicked() {
		g.setDisplayDigits(column, 2)
	}
	if precision, ok := gridFormatDecimalDigits(col.Format); ok {
		label := i18n.SharedFormat(g.language, "desktop.science.grid.context.formatDecimals", map[string]string{"digits": strconv.Itoa(precision)})
		if menu.Item(label).Icon(icons.Hash).Checked(active && !item.percent && item.digits == precision).Clicked() {
			g.setDisplayDigits(column, precision)
		}
	}
	if percentDigits, parentheses, ok := gridPercentStyle(col); ok {
		label := i18n.SharedFormat(g.language, "desktop.science.grid.context.percentFormat", map[string]string{"digits": strconv.Itoa(percentDigits)})
		if menu.Item(label).Icon(icons.Percent).Checked(active && item.percent && item.parentheses == parentheses && item.digits == percentDigits).Clicked() {
			g.setPercentDisplay(column)
		}
	}
	if menu.Item(i18n.Shared(g.language, "desktop.science.grid.context.restoreDecimals")).Icon(icons.Undo2).Disabled(!active).Clicked() {
		g.clearDisplayDigits(column)
	}
}
