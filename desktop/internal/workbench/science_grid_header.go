package workbench

import (
	"strconv"
	"strings"

	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
	"github.com/1lck/Lithe-IDEA/desktop/internal/i18n"
	"github.com/1lck/Lithe-IDEA/desktop/internal/icons"
	"github.com/vivaui/viva/gfx"
)

type gridHeaderMode uint8

const (
	gridHeaderBoth gridHeaderMode = iota
	gridHeaderNames
	gridHeaderLabels
)

type gridColumnKind uint8

const (
	gridOther gridColumnKind = iota
	gridNumber
	gridTextual
	gridBoolean
	gridDate
	gridDateTime
	gridTime
	gridCategory
)

// The icon and the available predicates use the same interpretation. A
// haven format on an ordinary R vector is metadata, not a conversion rule.
// Native SAS variables also carry a positive storage length.
func gridKindOf(col datasession.Column) gridColumnKind {
	if col.Nested {
		return gridOther
	}
	switch strings.ToLower(strings.TrimSpace(col.Type)) {
	case "numeric", "double", "integer", "integer64", "float", "decimal", "number":
		if col.Length > 0 && col.Format != "" {
			return gridSASNumericKind(col.Format)
		}
		return gridNumber
	case "character", "char", "string", "text":
		return gridTextual
	case "factor", "ordered", "haven_labelled", "haven_labelled_spss", "labelled", "category":
		return gridCategory
	case "logical", "bool", "boolean":
		return gridBoolean
	case "date":
		return gridDate
	case "posixct", "posixlt", "posixt", "datetime", "timestamp":
		return gridDateTime
	case "time", "hms":
		return gridTime
	}
	return gridOther
}

func gridSASNumericKind(format string) gridColumnKind {
	// Remove the field width and precision only, keeping the 8601 prefix.
	base := strings.TrimRight(strings.ToUpper(strings.TrimSpace(format)), "0123456789.")
	switch base {
	case "DATE", "DAY", "DOWNAME", "JULDAY", "JULIAN", "MONNAME", "MONTH", "MONYY", "QTR", "QTRR", "WEEKDATE", "WEEKDATX", "WEEKDAY", "WEEKU", "WEEKV", "WEEKW", "WORDDATE", "WORDDATX", "YEAR", "YYMON", "E8601DA", "B8601DA", "IS8601DA", "NLDATE":
		return gridDate
	case "TIME", "TIMEAMPM", "HHMM", "HOUR", "MMSS", "TOD", "E8601TM", "B8601TM", "IS8601TM", "NLTIME":
		return gridTime
	case "DATETIME", "DATEAMPM", "MDYAMPM", "DTDATE", "DTMONYY", "DTMONTH", "DTWKDATX", "DTYEAR", "E8601DT", "B8601DT", "IS8601DT", "NLDATM":
		return gridDateTime
	}
	for _, prefix := range [...]string{"DDMMYY", "MMDDYY", "YYMMDD", "MMYY", "YYMM", "YYQ", "YYQR"} {
		if suffix, ok := strings.CutPrefix(base, prefix); ok && (suffix == "" || len(suffix) == 1 && strings.Contains("BCDNPS", suffix)) {
			return gridDate
		}
	}
	return gridNumber
}

func (a *App) scienceColumnIcon(col datasession.Column) (gfx.Icon, gfx.Color) {
	var violet = gfx.RGB24(0x7754B7)
	if a.colors.Ground.Red < 0.5 {
		violet = gfx.RGB24(0xB49AE8)
	}
	switch gridKindOf(col) {
	case gridNumber:
		return icons.Hash, a.colors.Accent
	case gridTextual:
		return icons.Type, a.colors.Success
	case gridBoolean:
		return icons.ToggleLeft, violet
	case gridCategory:
		return icons.Tag, violet
	case gridDate:
		return icons.CalendarDays, a.colors.Warning
	case gridDateTime:
		return icons.CalendarClock, a.colors.Warning
	case gridTime:
		return icons.Clock, a.colors.Warning
	}
	switch strings.ToLower(col.Type) {
	case "matrix", "data.frame", "tbl_df", "array":
		return icons.LayoutGrid, a.colors.Accent
	case "list", "asis", "pairlist":
		return icons.ListTree, violet
	case "complex":
		return icons.Variable, a.colors.Accent
	}
	return icons.Braces, a.colors.Subtle
}

func (a *App) scienceColumnTooltip(col datasession.Column) string {
	lang := a.language()
	lines := make([]string, 0, 5)
	if col.Name != "" {
		lines = append(lines, i18n.SharedFormat(lang, "desktop.science.grid.nameHint", map[string]string{"name": gridText(col.Name)}))
	}
	if col.Type != "" {
		lines = append(lines, i18n.SharedFormat(lang, "desktop.science.grid.typeHint", map[string]string{"kind": gridText(col.Type)}))
	}
	if s := strings.TrimSpace(col.Label); s != "" && s != col.Name {
		lines = append(lines, i18n.SharedFormat(lang, "desktop.science.grid.labelHint", map[string]string{"label": gridText(s)}))
	}
	if col.Format != "" {
		lines = append(lines, i18n.SharedFormat(lang, "desktop.science.grid.formatHint", map[string]string{"format": gridText(col.Format)}))
	}
	if col.Length > 0 {
		lines = append(lines, i18n.SharedFormat(lang, "desktop.science.grid.bytesHint", map[string]string{"length": strconv.Itoa(col.Length)}))
	}
	return strings.Join(lines, "\n")
}

type gridHeading struct {
	rect                     gfx.Rect
	title, label, hint, rank string
	direction                gfx.SortDirection
}

func (g *scienceGrid) headerMode() gridHeaderMode { return g.mode }
func (g *scienceGrid) setHeaderMode(mode gridHeaderMode) {
	if mode > gridHeaderLabels || mode == g.mode {
		return
	}
	g.mode = mode
	g.measured = false
}

func (g *scienceGrid) hasColumnLabels() bool { return g.labelled }
func (g *scienceGrid) headerHeight() float32 {
	if g.mode == gridHeaderBoth && g.hasColumnLabels() {
		return 46
	}
	return 30
}
func (g *scienceGrid) rowHeight() float32 {
	if g.wideRows {
		return 32
	}
	return 24
}

func (g *scienceGrid) headerText(column int) (string, string) {
	name := g.titles[column]
	if g.mode == gridHeaderNames {
		return name, ""
	}
	col := g.page.Columns[column-1]
	label := strings.TrimSpace(col.Label)
	if label == "" || label == col.Name {
		return name, ""
	}
	if g.mode == gridHeaderLabels {
		return gridText(label), ""
	}
	return name, gridText(label)
}

func (g *scienceGrid) headerRect(column int) (gfx.Rect, bool) {
	if column < 0 || column >= len(g.headings) {
		return gfx.Rect{}, false
	}
	r := g.headings[column].rect
	return r, r.Width > 0
}
