package workbench

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

// gridDigitFormat is presentation for one absolute column. The name has to
// still match, so a different field that lands on that ordinal is not rounded.
// Percent multiplies the returned proportion by 100. A plain digit count does
// not. Parentheses are PERCENT's negative style; PERCENTN keeps a minus sign.
// date9 renders a SAS day count as ddMMMyyyy. yymmdd10 renders that same
// integer day count as yyyy-mm-dd. mmddyy10 renders it as mm/dd/yyyy.
// ddmmyy10 renders it as dd/mm/yyyy. date11 renders that same integer day
// count as dd-mmm-yyyy, the width-11 DATE picture. monyy7 renders that same
// integer day count as MMMyyyy, the width-7 MONYY picture. dollar renders a DOLLAR picture.
// dollarx renders a DOLLARX picture: the same dollar sign and parentheses,
// with the thousands mark and the decimal mark reversed. euro renders a EURO
// picture: the euro sign, with DOLLAR's thousands comma, decimal period, and
// parentheses. The sign is the euro character named by EURO. eurox renders a
// EUROX picture: that same euro sign and parentheses, with the thousands mark
// and the decimal mark reversed. The sign and both separators come from the
// format name. Neither date9, yymmdd10, mmddyy10, ddmmyy10, date11, monyy7,
// dollar, dollarx, euro, nor eurox is a decimal format.
type gridDigitFormat struct {
	absolute    int
	name        string
	digits      int
	percent     bool
	parentheses bool
	date9       bool
	yymmdd10    bool
	mmddyy10    bool
	ddmmyy10    bool
	date11      bool
	monyy7      bool
	dollar      bool
	dollarx     bool
	euro        bool
	eurox       bool
}

func (g *scienceGrid) digitFormat(column int) (int, bool) {
	item, ok := g.columnDigitFormat(column)
	if !ok || item.date9 || item.yymmdd10 || item.mmddyy10 || item.ddmmyy10 || item.date11 || item.monyy7 || item.dollar || item.dollarx || item.euro || item.eurox {
		return 0, false
	}
	return item.digits, true
}

func (g *scienceGrid) columnDigitFormat(column int) (gridDigitFormat, bool) {
	if g == nil || g.page == nil || column < 1 || column > gridFieldCount(g.page) {
		return gridDigitFormat{}, false
	}
	absolute := gridFieldNumber(g.page, column)
	name := gridField(g.page, column).Name
	for _, item := range g.digitFormats {
		if item.absolute == absolute && item.name == name {
			return item, true
		}
	}
	return gridDigitFormat{}, false
}

// displayCell applies one numeric preview. A percent format multiplies by
// 100. A DATE9. column renders an integer day count as ddMMMyyyy. A YYMMDD10.
// column renders that same integer day count as yyyy-mm-dd. An MMDDYY10.
// column renders it as mm/dd/yyyy. A DDMMYY10. column renders it as
// dd/mm/yyyy. A DATE11. column renders it as dd-mmm-yyyy. A MONYY7. column
// renders that same integer day count as MMMyyyy. A DOLLAR column renders
// a dollar picture, a DOLLARX column renders that picture with the separators
// reversed, a EURO column renders the DOLLAR separators with a euro sign, and
// a EUROX column renders the DOLLARX separators with that same euro sign.
// Anything else uses a fixed decimal count. Exponent text, infinities, NaN
// and tokens such as ".A" stay as returned, and a non-numeric column never
// uses a leftover format.
func (g *scienceGrid) displayCell(column int, raw string) string {
	item, ok := g.columnDigitFormat(column)
	if !ok {
		return gridText(raw)
	}
	col := gridField(g.page, column)
	if item.date9 {
		if gridDate9Style(col) {
			if shown, ok := gridDate9Preview(raw); ok {
				return shown
			}
		}
		return gridText(raw)
	}
	if item.yymmdd10 {
		if gridYymmdd10Style(col) {
			if shown, ok := gridYymmdd10Preview(raw); ok {
				return shown
			}
		}
		return gridText(raw)
	}
	if item.mmddyy10 {
		if gridMmddyy10Style(col) {
			if shown, ok := gridMmddyy10Preview(raw); ok {
				return shown
			}
		}
		return gridText(raw)
	}
	if item.ddmmyy10 {
		if gridDdmmyy10Style(col) {
			if shown, ok := gridDdmmyy10Preview(raw); ok {
				return shown
			}
		}
		return gridText(raw)
	}
	if item.date11 {
		if gridDate11Style(col) {
			if shown, ok := gridDate11Preview(raw); ok {
				return shown
			}
		}
		return gridText(raw)
	}
	if item.monyy7 {
		if gridMonyy7Style(col) {
			if shown, ok := gridMonyy7Preview(raw); ok {
				return shown
			}
		}
		return gridText(raw)
	}
	if gridKindOf(col) != gridNumber {
		return gridText(raw)
	}
	if item.percent {
		digits, parentheses, ok := gridPercentStyle(col)
		if ok && digits == item.digits && parentheses == item.parentheses {
			if shown, ok := gridPercentPreview(raw, digits, parentheses); ok {
				return shown
			}
		}
		return gridText(raw)
	}
	if item.dollar {
		digits, ok := gridDollarStyle(col)
		if ok && digits == item.digits {
			if shown, ok := gridDollarPreview(raw, digits); ok {
				return shown
			}
		}
		return gridText(raw)
	}
	if item.dollarx {
		digits, ok := gridDollarXStyle(col)
		if ok && digits == item.digits {
			if shown, ok := gridDollarXPreview(raw, digits); ok {
				return shown
			}
		}
		return gridText(raw)
	}
	if item.euro {
		digits, ok := gridEuroStyle(col)
		if ok && digits == item.digits {
			if shown, ok := gridEuroPreview(raw, digits); ok {
				return shown
			}
		}
		return gridText(raw)
	}
	if item.eurox {
		digits, ok := gridEuroXStyle(col)
		if ok && digits == item.digits {
			if shown, ok := gridEuroXPreview(raw, digits); ok {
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
	number := strings.TrimSpace(text)
	// Adjacent integer64 IDs beyond 2^53 can map to the same float.
	// A fixed decimal preview must preserve the integer part exactly.
	if len(number) >= 16 && !strings.Contains(number, ".") {
		id, err := strconv.ParseInt(number, 10, 64)
		if err != nil {
			return "", false
		}
		number = strconv.FormatInt(id, 10)
		if digits > 0 {
			number += "." + strings.Repeat("0", digits)
		}
		return number, true
	}
	value, err := strconv.ParseFloat(number, 64)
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

func (g *scienceGrid) setDollarDisplay(column int) {
	if g == nil || g.page == nil || column < 1 || column > len(g.page.Columns) {
		return
	}
	col := g.page.Columns[column-1]
	digits, ok := gridDollarStyle(col)
	if !ok {
		return
	}
	g.storeDigitFormat(gridDigitFormat{
		absolute: g.page.ColumnOffset + column, name: col.Name, digits: digits, dollar: true,
	})
}

func (g *scienceGrid) setDollarXDisplay(column int) {
	if g == nil || g.page == nil || column < 1 || column > len(g.page.Columns) {
		return
	}
	col := g.page.Columns[column-1]
	digits, ok := gridDollarXStyle(col)
	if !ok {
		return
	}
	g.storeDigitFormat(gridDigitFormat{
		absolute: g.page.ColumnOffset + column, name: col.Name, digits: digits, dollarx: true,
	})
}

func (g *scienceGrid) setEuroDisplay(column int) {
	if g == nil || g.page == nil || column < 1 || column > len(g.page.Columns) {
		return
	}
	col := g.page.Columns[column-1]
	digits, ok := gridEuroStyle(col)
	if !ok {
		return
	}
	g.storeDigitFormat(gridDigitFormat{
		absolute: g.page.ColumnOffset + column, name: col.Name, digits: digits, euro: true,
	})
}

func (g *scienceGrid) setEuroXDisplay(column int) {
	if g == nil || g.page == nil || column < 1 || column > len(g.page.Columns) {
		return
	}
	col := g.page.Columns[column-1]
	digits, ok := gridEuroXStyle(col)
	if !ok {
		return
	}
	g.storeDigitFormat(gridDigitFormat{
		absolute: g.page.ColumnOffset + column, name: col.Name, digits: digits, eurox: true,
	})
}

func (g *scienceGrid) setDate9Display(column int) {
	if g == nil || g.page == nil || column < 1 || column > len(g.page.Columns) {
		return
	}
	col := g.page.Columns[column-1]
	if !gridDate9Style(col) {
		return
	}
	g.storeDigitFormat(gridDigitFormat{
		absolute: g.page.ColumnOffset + column, name: col.Name, date9: true,
	})
}

func (g *scienceGrid) setYymmdd10Display(column int) {
	if g == nil || g.page == nil || column < 1 || column > len(g.page.Columns) {
		return
	}
	col := g.page.Columns[column-1]
	if !gridYymmdd10Style(col) {
		return
	}
	g.storeDigitFormat(gridDigitFormat{
		absolute: g.page.ColumnOffset + column, name: col.Name, yymmdd10: true,
	})
}

func (g *scienceGrid) setMmddyy10Display(column int) {
	if g == nil || g.page == nil || column < 1 || column > len(g.page.Columns) {
		return
	}
	col := g.page.Columns[column-1]
	if !gridMmddyy10Style(col) {
		return
	}
	g.storeDigitFormat(gridDigitFormat{
		absolute: g.page.ColumnOffset + column, name: col.Name, mmddyy10: true,
	})
}

func (g *scienceGrid) setDdmmyy10Display(column int) {
	if g == nil || g.page == nil || column < 1 || column > len(g.page.Columns) {
		return
	}
	col := g.page.Columns[column-1]
	if !gridDdmmyy10Style(col) {
		return
	}
	g.storeDigitFormat(gridDigitFormat{
		absolute: g.page.ColumnOffset + column, name: col.Name, ddmmyy10: true,
	})
}

func (g *scienceGrid) setDate11Display(column int) {
	if g == nil || g.page == nil || column < 1 || column > len(g.page.Columns) {
		return
	}
	col := g.page.Columns[column-1]
	if !gridDate11Style(col) {
		return
	}
	g.storeDigitFormat(gridDigitFormat{
		absolute: g.page.ColumnOffset + column, name: col.Name, date11: true,
	})
}

func (g *scienceGrid) setMonyy7Display(column int) {
	if g == nil || g.page == nil || column < 1 || column > len(g.page.Columns) {
		return
	}
	col := g.page.Columns[column-1]
	if !gridMonyy7Style(col) {
		return
	}
	g.storeDigitFormat(gridDigitFormat{
		absolute: g.page.ColumnOffset + column, name: col.Name, monyy7: true,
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
// longer the same field. A format for a column outside the window stays, so
// scrolling back does not forget it.
func (g *scienceGrid) retainDigitFormats(page *datasession.Table) {
	if page == nil || len(g.digitFormats) == 0 {
		return
	}
	kept := make([]gridDigitFormat, 0, len(g.digitFormats))
	for _, item := range g.digitFormats {
		local := item.absolute - page.ColumnOffset
		if local >= 1 && local <= len(page.Columns) {
			col := page.Columns[local-1]
			if col.Name != item.name {
				continue
			}
			if item.date9 {
				if !gridDate9Style(col) {
					continue
				}
			} else if item.yymmdd10 {
				if !gridYymmdd10Style(col) {
					continue
				}
			} else if item.mmddyy10 {
				if !gridMmddyy10Style(col) {
					continue
				}
			} else if item.ddmmyy10 {
				if !gridDdmmyy10Style(col) {
					continue
				}
			} else if item.date11 {
				if !gridDate11Style(col) {
					continue
				}
			} else if item.monyy7 {
				if !gridMonyy7Style(col) {
					continue
				}
			} else if gridKindOf(col) != gridNumber {
				continue
			} else if item.percent {
				digits, parentheses, ok := gridPercentStyle(col)
				if !ok || digits != item.digits || parentheses != item.parentheses {
					continue
				}
			} else if item.dollar {
				digits, ok := gridDollarStyle(col)
				if !ok || digits != item.digits {
					continue
				}
			} else if item.dollarx {
				digits, ok := gridDollarXStyle(col)
				if !ok || digits != item.digits {
					continue
				}
			} else if item.euro {
				digits, ok := gridEuroStyle(col)
				if !ok || digits != item.digits {
					continue
				}
			} else if item.eurox {
				digits, ok := gridEuroXStyle(col)
				if !ok || digits != item.digits {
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

// gridDollarStyle reads a native SAS DOLLAR format already stored on the
// column. The dollar sign and the comma between thousands come from that
// format name, not from a locale. DOLLARX, EURO, EUROX, NLDOLLAR and NLMNY
// are different pictures. Length must be positive: a format attribute on an
// ordinary vector is metadata. The fractional digit must already be one
// digit from 0 through 8, so DOLLAR12. does not invent a precision.
func gridDollarStyle(col datasession.Column) (int, bool) {
	if col.Length <= 0 || gridKindOf(col) != gridNumber {
		return 0, false
	}
	if gridSASFormatName(col.Format) != "DOLLAR" {
		return 0, false
	}
	digits, ok := gridFormatDecimalDigits(col.Format)
	if !ok {
		return 0, false
	}
	return digits, true
}

// gridDollarXStyle reads a native SAS DOLLARX format already stored on the
// column. DOLLARX uses the same dollar sign as DOLLAR, but a period between
// thousands and a comma before the fraction. Those marks come from the format
// name, not from a locale. EURO, EUROX, NLDOLLAR and NLMNY are different
// pictures. Length must be positive. The fractional digit must already be one
// digit from 0 through 8, so DOLLARX12. does not invent a precision.
func gridDollarXStyle(col datasession.Column) (int, bool) {
	if col.Length <= 0 || gridKindOf(col) != gridNumber {
		return 0, false
	}
	if gridSASFormatName(col.Format) != "DOLLARX" {
		return 0, false
	}
	digits, ok := gridFormatDecimalDigits(col.Format)
	if !ok {
		return 0, false
	}
	return digits, true
}

// gridEuroMark is the euro sign named by the EURO format. SAS prints the
// letter E only when the session encoding has no euro sign. This preview
// does not look up an encoding or a locale.
const gridEuroMark = "€"

// gridEuroStyle reads a native SAS EURO format already stored on the column.
// EURO uses a leading euro sign, a comma between thousands, and a period
// before the fraction: the DOLLAR separators with the euro sign. Those marks
// come from the format name, not from a locale. EUROX reverses the two
// separators. DOLLAR, DOLLARX, NLDOLLAR and NLMNY are different pictures.
// Length must be positive. The fractional digit must already be one digit
// from 0 through 8, so EURO12. does not invent a precision.
func gridEuroStyle(col datasession.Column) (int, bool) {
	if col.Length <= 0 || gridKindOf(col) != gridNumber {
		return 0, false
	}
	if gridSASFormatName(col.Format) != "EURO" {
		return 0, false
	}
	digits, ok := gridFormatDecimalDigits(col.Format)
	if !ok {
		return 0, false
	}
	return digits, true
}

// gridEuroXStyle reads a native SAS EUROX format already stored on the column.
// EUROX uses the euro sign named by EURO, a period between thousands, and a
// comma before the fraction: the DOLLARX separators with the euro sign. Those
// marks come from the format name, not from a locale or a session encoding.
// DOLLAR, DOLLARX, EURO, NLDOLLAR and NLMNY are different pictures. Length
// must be positive. The fractional digit must already be one digit from 0
// through 8, so EUROX12. does not invent a precision.
func gridEuroXStyle(col datasession.Column) (int, bool) {
	if col.Length <= 0 || gridKindOf(col) != gridNumber {
		return 0, false
	}
	if gridSASFormatName(col.Format) != "EUROX" {
		return 0, false
	}
	digits, ok := gridFormatDecimalDigits(col.Format)
	if !ok {
		return 0, false
	}
	return digits, true
}

// Day counts outside this span cannot be a four-digit year in DATE9.,
// YYMMDD10., MMDDYY10., or DDMMYY10. The bounds also stay inside time.AddDate, so a
// huge token is left as returned text.
const (
	gridDate9MinDay = -1_000_000
	gridDate9MaxDay = 4_000_000
)

// gridDate9Style reports a native numeric DATE9. column. DATE9 and DATE9. are
// the same format. A two-digit year needs YEARCUTOFF, which is not stored on
// the column, and NLDATE follows a locale that is not stored either. An R
// Date uses 1970-01-01, so the class is not a SAS day count. Length must be
// positive: a format attribute on an ordinary vector is metadata.
func gridDate9Style(col datasession.Column) bool {
	if col.Length <= 0 || col.Nested || gridKindOf(col) != gridDate {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(col.Type)) {
	case "numeric", "double", "integer", "integer64", "float", "decimal", "number":
	default:
		return false
	}
	format := strings.ToUpper(strings.TrimSpace(col.Format))
	return format == "DATE9" || format == "DATE9."
}

// gridSASDay reads an integer SAS day count, with 1960-01-01 as day zero.
// A fractional day is left unchanged: this preview does not choose a
// truncation rule. Clock text such as 24:00:00 contains a colon and is not
// a day count. Years outside 1000–9999 stay as returned text.
func gridSASDay(text string) (time.Time, bool) {
	if text == "" || len(text) > 128 || strings.ContainsAny(text, "eExX_.,:%/\n\r\t()") {
		return time.Time{}, false
	}
	body := strings.TrimSpace(text)
	if body == "" || strings.ContainsAny(body, " ") {
		return time.Time{}, false
	}
	sign := 1
	switch body[0] {
	case '-':
		sign = -1
		body = body[1:]
	case '+':
		body = body[1:]
	}
	if body == "" || !decimalDigitsOnly(body) {
		return time.Time{}, false
	}
	magnitude, err := strconv.ParseInt(body, 10, 64)
	if err != nil || magnitude > gridDate9MaxDay {
		return time.Time{}, false
	}
	days := magnitude
	if sign < 0 {
		days = -magnitude
	}
	if days < gridDate9MinDay || days > gridDate9MaxDay {
		return time.Time{}, false
	}
	shown := time.Date(1960, time.January, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, int(days))
	year := shown.Year()
	if year < 1000 || year > 9999 {
		return time.Time{}, false
	}
	return shown, true
}

// gridDate9Preview renders an integer SAS day count as ddMMMyyyy.
func gridDate9Preview(text string) (string, bool) {
	shown, ok := gridSASDay(text)
	if !ok {
		return "", false
	}
	return strings.ToUpper(shown.Format("02Jan2006")), true
}

// gridYymmdd10Style reports a native numeric YYMMDD10. column. YYMMDD10 and
// YYMMDD10. are the same format: width 10 writes yyyy-mm-dd. The hyphens and
// the four-digit year come from that format name, not from a locale. A
// two-digit year needs YEARCUTOFF, which is not stored on the column, so
// YYMMDD8. and YYMMDD6. are not this picture. Separator suffixes are different
// pictures. MMDDYY10. and DDMMYY10. have their own previews. NLDATE
// follows a locale that is not stored either. DATE9. stays on its own preview.
// An R Date uses 1970-01-01, so the class is not a SAS day count. Length must
// be positive: a format attribute on an ordinary vector is metadata. A column
// label is not a code-to-label map.
func gridYymmdd10Style(col datasession.Column) bool {
	if col.Length <= 0 || col.Nested || gridKindOf(col) != gridDate {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(col.Type)) {
	case "numeric", "double", "integer", "integer64", "float", "decimal", "number":
	default:
		return false
	}
	format := strings.ToUpper(strings.TrimSpace(col.Format))
	return format == "YYMMDD10" || format == "YYMMDD10."
}

// gridYymmdd10Preview renders an integer SAS day count as yyyy-mm-dd.
// Width padding is not applied. Fractional days, clock text, and years
// outside 1000–9999 stay as returned text, the same limits as DATE9.
func gridYymmdd10Preview(text string) (string, bool) {
	shown, ok := gridSASDay(text)
	if !ok {
		return "", false
	}
	return shown.Format("2006-01-02"), true
}

// gridMmddyy10Style reports a native numeric MMDDYY10. column. MMDDYY10 and
// MMDDYY10. are the same format: width 10 writes mm/dd/yyyy. The slashes and
// the four-digit year come from that format name, not from a locale. A
// two-digit year needs YEARCUTOFF, which is not stored on the column, so
// MMDDYY8. and MMDDYY6. are not this picture. Separator suffixes, DDMMYY10.,
// YYMMDD10 and DATE9 are different pictures. DDMMYY10. has its own preview.
// NLDATE follows a locale that is not stored either. An R Date uses 1970-01-01, so the class is not a SAS
// day count. Length must be positive: a format attribute on an ordinary
// vector is metadata. A column label is not a code-to-label map.
func gridMmddyy10Style(col datasession.Column) bool {
	if col.Length <= 0 || col.Nested || gridKindOf(col) != gridDate {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(col.Type)) {
	case "numeric", "double", "integer", "integer64", "float", "decimal", "number":
	default:
		return false
	}
	format := strings.ToUpper(strings.TrimSpace(col.Format))
	return format == "MMDDYY10" || format == "MMDDYY10."
}

// gridMmddyy10Preview renders an integer SAS day count as mm/dd/yyyy.
// Width padding is not applied. Fractional days, clock text, and years
// outside 1000–9999 stay as returned text, the same limits as DATE9 and
// YYMMDD10.
func gridMmddyy10Preview(text string) (string, bool) {
	shown, ok := gridSASDay(text)
	if !ok {
		return "", false
	}
	return shown.Format("01/02/2006"), true
}

// gridDdmmyy10Style reports a native numeric DDMMYY10. column. DDMMYY10 and
// DDMMYY10. are the same format: width 10 writes dd/mm/yyyy. The slashes and
// the four-digit year come from that format name, not from a locale or
// YEARCUTOFF. A two-digit year is a narrower width, so DDMMYY8. and DDMMYY6.
// are not this picture. Separator suffixes, MMDDYY10., YYMMDD10. and DATE9.
// are different pictures and keep their own previews. NLDATE follows a locale
// that is not stored on the column. An R Date uses 1970-01-01, so the class
// is not a SAS day count. Length must be positive: a format attribute on an
// ordinary vector is metadata. A column label is not a code-to-label map.
func gridDdmmyy10Style(col datasession.Column) bool {
	if col.Length <= 0 || col.Nested || gridKindOf(col) != gridDate {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(col.Type)) {
	case "numeric", "double", "integer", "integer64", "float", "decimal", "number":
	default:
		return false
	}
	format := strings.ToUpper(strings.TrimSpace(col.Format))
	return format == "DDMMYY10" || format == "DDMMYY10."
}

// gridDdmmyy10Preview renders an integer SAS day count as dd/mm/yyyy.
// Width padding is not applied. Fractional days, clock text, and years
// outside 1000–9999 stay as returned text, the same limits as DATE9,
// YYMMDD10 and MMDDYY10.
func gridDdmmyy10Preview(text string) (string, bool) {
	shown, ok := gridSASDay(text)
	if !ok {
		return "", false
	}
	return shown.Format("02/01/2006"), true
}

// gridDate11Style reports a native numeric DATE11. column. DATE11 and DATE11.
// are the same format: width 11 writes dd-mmm-yyyy. The hyphens and the
// four-digit year come from that width, not from a locale, a separator
// suffix, or YEARCUTOFF. DATE9. is ddMMMyyyy. DATE7. and DATE8. are two-digit
// years, and DATE5. and DATE6. omit the year, so none of those widths is this
// picture. NLDATE follows a locale that is not stored on the column. An R
// Date uses 1970-01-01, so the class is not a SAS day count. Length must be
// positive: a format attribute on an ordinary vector is metadata. A column
// label is not a code-to-label map.
func gridDate11Style(col datasession.Column) bool {
	if col.Length <= 0 || col.Nested || gridKindOf(col) != gridDate {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(col.Type)) {
	case "numeric", "double", "integer", "integer64", "float", "decimal", "number":
	default:
		return false
	}
	format := strings.ToUpper(strings.TrimSpace(col.Format))
	return format == "DATE11" || format == "DATE11."
}

// gridDate11Preview renders an integer SAS day count as dd-mmm-yyyy.
// Width padding is not applied. Fractional days, clock text, and years
// outside 1000–9999 stay as returned text, the same limits as DATE9,
// YYMMDD10, MMDDYY10 and DDMMYY10.
func gridDate11Preview(text string) (string, bool) {
	shown, ok := gridSASDay(text)
	if !ok {
		return "", false
	}
	return strings.ToUpper(shown.Format("02-Jan-2006")), true
}

// gridMonyy7Style reports a native numeric MONYY7. column. MONYY7 and MONYY7.
// are the same format: width 7 writes MMMyyyy. The four-digit year comes from
// that width, not from a locale or YEARCUTOFF. MONYY5. and MONYY6. are
// two-digit years, and the default MONYY. width is 5, so none of those is
// this picture. DTMONYY expects a datetime count. YYMON7. writes yyyymmm.
// NLDATE follows a locale that is not stored on the column. An R Date uses
// 1970-01-01, so the class is not a SAS day count. Length must be positive:
// a format attribute on an ordinary vector is metadata. A column label is
// not a code-to-label map.
func gridMonyy7Style(col datasession.Column) bool {
	if col.Length <= 0 || col.Nested || gridKindOf(col) != gridDate {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(col.Type)) {
	case "numeric", "double", "integer", "integer64", "float", "decimal", "number":
	default:
		return false
	}
	format := strings.ToUpper(strings.TrimSpace(col.Format))
	return format == "MONYY7" || format == "MONYY7."
}

// gridMonyy7Preview renders an integer SAS day count as MMMyyyy.
// Width padding is not applied. Fractional days, clock text, and years
// outside 1000–9999 stay as returned text, the same limits as DATE9,
// YYMMDD10, MMDDYY10, DDMMYY10 and DATE11.
func gridMonyy7Preview(text string) (string, bool) {
	shown, ok := gridSASDay(text)
	if !ok {
		return "", false
	}
	return strings.ToUpper(shown.Format("Jan2006")), true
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

// gridDollarPreview renders a plain decimal as a DOLLAR picture: a leading
// $, commas between thousands, and a period before the fraction.
func gridDollarPreview(text string, digits int) (string, bool) {
	return gridSignedMoneyPreview(text, digits, "$", ',', '.')
}

// gridDollarXPreview renders a plain decimal as a DOLLARX picture: a leading
// $, periods between thousands, and a comma before the fraction. The sign
// and the parentheses match the DOLLAR preview. Only the two separators change.
func gridDollarXPreview(text string, digits int) (string, bool) {
	return gridSignedMoneyPreview(text, digits, "$", '.', ',')
}

// gridEuroPreview renders a plain decimal as a EURO picture: a leading euro
// sign, commas between thousands, and a period before the fraction. The
// parentheses match the DOLLAR preview. Only the currency mark changes.
// EUROX is not this picture.
func gridEuroPreview(text string, digits int) (string, bool) {
	return gridSignedMoneyPreview(text, digits, gridEuroMark, ',', '.')
}

// gridEuroXPreview renders a plain decimal as a EUROX picture: a leading euro
// sign, periods between thousands, and a comma before the fraction. The
// parentheses match the EURO preview. The separators match DOLLARX. The sign
// and both separators come from the format name, not from a locale.
func gridEuroXPreview(text string, digits int) (string, bool) {
	return gridSignedMoneyPreview(text, digits, gridEuroMark, '.', ',')
}

// gridSignedMoneyPreview renders a plain decimal as a currency picture.
// symbol is the mark named by the format ($ for DOLLAR and DOLLARX, the euro
// sign for EURO and EUROX). thousands separates groups of three digits, and
// decimalMark separates the fraction. The fraction mark is omitted when
// digits is 0. A negative is wrapped in parentheses, with the currency mark
// inside. A value that rounds to zero stays unsigned. Width padding is not
// applied. Exponent
// text, clock text such as 24:00:00, and tokens that already contain a dollar
// sign, comma or parenthesis stay as returned. The loaded token still uses a
// period as its decimal mark; a comma in that token is not a fraction.
func gridSignedMoneyPreview(text string, digits int, symbol string, thousands, decimalMark byte) (string, bool) {
	if digits < 0 || digits > 8 || text == "" || len(text) > 128 {
		return "", false
	}
	if strings.ContainsAny(text, "eExX_$%\n\r\t,():") {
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
	whole, frac = roundDecimalPlaces(whole, frac, digits)
	number := symbol + groupThousands(whole, thousands)
	if digits > 0 {
		number += string(decimalMark) + frac
	}
	if negative && !decimalAllZero(whole, frac) {
		return "(" + number + ")", true
	}
	return number, true
}

func groupThousands(whole string, sep byte) string {
	if len(whole) <= 3 {
		return whole
	}
	lead := len(whole) % 3
	if lead == 0 {
		lead = 3
	}
	var b strings.Builder
	b.Grow(len(whole) + (len(whole)-1)/3)
	b.WriteString(whole[:lead])
	for i := lead; i < len(whole); i += 3 {
		b.WriteByte(sep)
		b.WriteString(whole[i : i+3])
	}
	return b.String()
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

func gridDecimalPlaceLabel(lang i18n.Language, digits int) string {
	// Use a short example even for wide IDs, empty columns and missing cells.
	return i18n.SharedFormat(lang, "desktop.science.grid.context.decimalPreview", map[string]string{
		"digits":  strconv.Itoa(digits),
		"example": strconv.FormatFloat(1.23456789, 'f', digits, 64),
	})
}

func (g *scienceGrid) gridDecimalMenu(menu *ui.MenuItems, column int) {
	if g.page == nil || column < 1 || column > len(g.page.Columns) {
		return
	}
	col := g.page.Columns[column-1]
	if gridDate9Style(col) {
		item, active := g.columnDigitFormat(column)
		label := i18n.Shared(g.language, "desktop.science.grid.context.date9Format")
		if menu.Item(label).Icon(icons.CalendarDays).Checked(active && item.date9).Clicked() {
			g.setDate9Display(column)
		}
		if menu.Item(i18n.Shared(g.language, "desktop.science.grid.context.restoreDecimals")).Icon(icons.Undo2).Disabled(!active).Clicked() {
			g.clearDisplayDigits(column)
		}
		return
	}
	if gridYymmdd10Style(col) {
		item, active := g.columnDigitFormat(column)
		label := i18n.Shared(g.language, "desktop.science.grid.context.yymmdd10Format")
		if menu.Item(label).Icon(icons.CalendarDays).Checked(active && item.yymmdd10).Clicked() {
			g.setYymmdd10Display(column)
		}
		if menu.Item(i18n.Shared(g.language, "desktop.science.grid.context.restoreDecimals")).Icon(icons.Undo2).Disabled(!active).Clicked() {
			g.clearDisplayDigits(column)
		}
		return
	}
	if gridMmddyy10Style(col) {
		item, active := g.columnDigitFormat(column)
		label := i18n.Shared(g.language, "desktop.science.grid.context.mmddyy10Format")
		if menu.Item(label).Icon(icons.CalendarDays).Checked(active && item.mmddyy10).Clicked() {
			g.setMmddyy10Display(column)
		}
		if menu.Item(i18n.Shared(g.language, "desktop.science.grid.context.restoreDecimals")).Icon(icons.Undo2).Disabled(!active).Clicked() {
			g.clearDisplayDigits(column)
		}
		return
	}
	if gridDdmmyy10Style(col) {
		item, active := g.columnDigitFormat(column)
		label := i18n.Shared(g.language, "desktop.science.grid.context.ddmmyy10Format")
		if menu.Item(label).Icon(icons.CalendarDays).Checked(active && item.ddmmyy10).Clicked() {
			g.setDdmmyy10Display(column)
		}
		if menu.Item(i18n.Shared(g.language, "desktop.science.grid.context.restoreDecimals")).Icon(icons.Undo2).Disabled(!active).Clicked() {
			g.clearDisplayDigits(column)
		}
		return
	}
	if gridDate11Style(col) {
		item, active := g.columnDigitFormat(column)
		label := i18n.Shared(g.language, "desktop.science.grid.context.date11Format")
		if menu.Item(label).Icon(icons.CalendarDays).Checked(active && item.date11).Clicked() {
			g.setDate11Display(column)
		}
		if menu.Item(i18n.Shared(g.language, "desktop.science.grid.context.restoreDecimals")).Icon(icons.Undo2).Disabled(!active).Clicked() {
			g.clearDisplayDigits(column)
		}
		return
	}
	if gridMonyy7Style(col) {
		item, active := g.columnDigitFormat(column)
		label := i18n.Shared(g.language, "desktop.science.grid.context.monyy7Format")
		if menu.Item(label).Icon(icons.CalendarDays).Checked(active && item.monyy7).Clicked() {
			g.setMonyy7Display(column)
		}
		if menu.Item(i18n.Shared(g.language, "desktop.science.grid.context.restoreDecimals")).Icon(icons.Undo2).Disabled(!active).Clicked() {
			g.clearDisplayDigits(column)
		}
		return
	}
	if gridKindOf(col) != gridNumber {
		return
	}
	item, active := g.columnDigitFormat(column)
	plain := active && !item.percent && !item.date9 && !item.yymmdd10 && !item.mmddyy10 && !item.ddmmyy10 && !item.date11 && !item.monyy7 && !item.dollar && !item.dollarx && !item.euro && !item.eurox
	if menu.Item(i18n.Shared(g.language, "desktop.science.grid.context.twoDecimals")).Icon(icons.Hash).Checked(plain && item.digits == 2).Clicked() {
		g.setDisplayDigits(column, 2)
	}
	menu.Sub(i18n.Shared(g.language, "desktop.science.grid.context.decimalPlaces"), func(sub *ui.MenuItems) {
		sub.WidthRange(158, 210)
		for digits := 0; digits <= 8; digits++ {
			if sub.Item(gridDecimalPlaceLabel(g.language, digits)).Chosen(plain && item.digits == digits).Clicked() {
				g.setDisplayDigits(column, digits)
			}
		}
	}).Icon(icons.ListOrdered)
	if precision, ok := gridFormatDecimalDigits(col.Format); ok {
		label := i18n.SharedFormat(g.language, "desktop.science.grid.context.formatDecimals", map[string]string{"digits": strconv.Itoa(precision)})
		if menu.Item(label).Icon(icons.TableProperties).Checked(plain && item.digits == precision).Clicked() {
			g.setDisplayDigits(column, precision)
		}
	}
	if dollarDigits, ok := gridDollarStyle(col); ok {
		label := i18n.SharedFormat(g.language, "desktop.science.grid.context.dollarFormat", map[string]string{"digits": strconv.Itoa(dollarDigits)})
		if menu.Item(label).Icon(icons.Banknote).Checked(active && item.dollar && item.digits == dollarDigits).Clicked() {
			g.setDollarDisplay(column)
		}
	}
	if dollarXDigits, ok := gridDollarXStyle(col); ok {
		label := i18n.SharedFormat(g.language, "desktop.science.grid.context.dollarxFormat", map[string]string{"digits": strconv.Itoa(dollarXDigits)})
		if menu.Item(label).Icon(icons.Banknote).Checked(active && item.dollarx && item.digits == dollarXDigits).Clicked() {
			g.setDollarXDisplay(column)
		}
	}
	if euroDigits, ok := gridEuroStyle(col); ok {
		label := i18n.SharedFormat(g.language, "desktop.science.grid.context.euroFormat", map[string]string{"digits": strconv.Itoa(euroDigits)})
		if menu.Item(label).Icon(icons.Banknote).Checked(active && item.euro && item.digits == euroDigits).Clicked() {
			g.setEuroDisplay(column)
		}
	}
	if euroXDigits, ok := gridEuroXStyle(col); ok {
		label := i18n.SharedFormat(g.language, "desktop.science.grid.context.euroxFormat", map[string]string{"digits": strconv.Itoa(euroXDigits)})
		if menu.Item(label).Icon(icons.Banknote).Checked(active && item.eurox && item.digits == euroXDigits).Clicked() {
			g.setEuroXDisplay(column)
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
