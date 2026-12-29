package workbench

import (
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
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

// Remove the field width and precision only, keeping the 8601 prefix.
func gridSASFormatName(format string) string {
	return strings.TrimRight(strings.ToUpper(strings.TrimSpace(format)), "0123456789.")
}

func gridSASNumericKind(format string) gridColumnKind {
	base := gridSASFormatName(format)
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
		// Display formats decorate native SAS numbers without changing the
		// comparison units or interpreting imported R format attributes.
		if col.Length > 0 {
			switch gridSASFormatName(col.Format) {
			case "PERCENT", "PERCENTN":
				return icons.Percent, a.colors.Accent
			case "DOLLAR", "DOLLARX", "EURO", "EUROX", "NLDOLLAR", "NLMNY":
				return icons.Banknote, a.colors.Accent
			}
		}
		return icons.Hash, a.colors.Accent
	case gridTextual:
		return icons.Type, a.colors.Success
	case gridBoolean:
		return icons.ToggleLeft, violet
	case gridCategory:
		if strings.EqualFold(col.Type, "ordered") {
			return icons.ListOrdered, violet
		}
		return icons.Tag, violet
	case gridDate:
		return icons.CalendarDays, a.colors.Warning
	case gridDateTime:
		return icons.CalendarClock, a.colors.Warning
	case gridTime:
		return icons.Clock, a.colors.Warning
	}
	switch strings.ToLower(strings.TrimSpace(col.Type)) {
	case "matrix":
		return icons.Grid3x3, a.colors.Accent
	case "array":
		return icons.Box, a.colors.Accent
	case "null":
		return icons.CircleSlash, a.colors.Subtle
	case "raw":
		return icons.Binary, a.colors.Subtle
	case "difftime":
		return icons.Timer, a.colors.Warning
	case "ts", "mts", "xts", "zoo":
		return icons.ChartLine, a.colors.Accent
	case "lm", "glm", "mlm", "nls":
		return icons.TrendingUp, a.colors.Accent
	case "htest":
		return icons.FlaskConical, violet
	case "ggplot", "ggplot2::ggplot", "recordedplot":
		return icons.ChartColumn, a.colors.Accent
	case "r6":
		return icons.Boxes, violet
	case "s4":
		return icons.Component, violet
	case "expression", "call", "language", "name", "symbol":
		return icons.Parentheses, violet
	case "formula":
		return icons.SquareSigma, violet
	case "data.frame", "tbl_df", "tbl", "data.table":
		return icons.Sheet, a.colors.Accent
	case "function", "closure", "builtin", "special":
		return icons.SquareFunction, a.colors.Subtle
	case "environment":
		return icons.Layers, a.colors.Subtle
	case "list", "asis", "pairlist":
		return icons.ListTree, violet
	case "complex":
		return icons.Variable, a.colors.Accent
	}
	return icons.Braces, a.colors.Subtle
}

// Use R's display zone, never the desktop's. Time-of-day fields and
// unzoned SAS datetimes deliberately carry no implicit offset.
func gridTimeZoneHint(lang i18n.Language, col datasession.Column) string {
	zone := strings.TrimSpace(col.TimeZone)
	if zone == "" {
		if col.Type != "POSIXct" && col.Type != "POSIXlt" {
			return ""
		}
		zone = i18n.Shared(lang, "desktop.science.grid.timeZone.session")
	}
	return i18n.SharedFormat(lang, "desktop.science.grid.timeZone.label", map[string]string{"zone": gridText(zone)})
}

// Explain only non-obvious ordering. In particular, an R format.sas
// attribute does not mean this table is sorted by SAS.
func (a *App) gridOrderHint(col datasession.Column) string {
	if a.project == nil {
		return ""
	}
	lang := a.language()
	switch a.project.science.active() {
	case &integrations.SAS:
		if col.Format != "" && (col.Type == "numeric" || col.Type == "character") {
			return i18n.Shared(lang, "desktop.science.grid.order.unformatted")
		}
	case &integrations.R:
		// R's build_index turns matrices and lists into text, including
		// POSIXlt. POSIXct keeps its instant even across a DST rollback.
		if col.Nested {
			return i18n.Shared(lang, "desktop.science.grid.order.asText")
		}
		switch col.Type {
		case "factor", "ordered":
			return i18n.Shared(lang, "desktop.science.grid.order.levels")
		case "character":
			return i18n.Shared(lang, "desktop.science.grid.order.text")
		case "POSIXct":
			return i18n.Shared(lang, "desktop.science.grid.order.instant")
		case "POSIXlt":
			return i18n.Shared(lang, "desktop.science.grid.order.wall")
		case "complex", "raw":
			return i18n.Shared(lang, "desktop.science.grid.order.asText")
		}
	}
	return ""
}

func (a *App) scienceColumnTooltip(col datasession.Column) string {
	lang := a.language()
	lines := make([]string, 0, 7)
	if col.Name != "" {
		lines = append(lines, i18n.SharedFormat(lang, "desktop.science.grid.nameHint", map[string]string{"name": gridText(col.Name)}))
	}
	if col.Type != "" {
		lines = append(lines, i18n.SharedFormat(lang, "desktop.science.grid.typeHint", map[string]string{"kind": gridText(col.Type)}))
	}
	if col.Storage != "" && col.Storage != col.Type {
		lines = append(lines, i18n.SharedFormat(lang, "desktop.science.grid.headers.storage", map[string]string{"kind": gridText(col.Storage)}))
	}
	if zone := gridTimeZoneHint(lang, col); zone != "" {
		lines = append(lines, zone)
	}
	label := strings.TrimSpace(col.Label)
	if label != "" && label != col.Name {
		lines = append(lines, i18n.SharedFormat(lang, "desktop.science.grid.labelHint", map[string]string{"label": gridText(label)}))
	}
	if col.Format != "" {
		lines = append(lines, i18n.SharedFormat(lang, "desktop.science.grid.formatHint", map[string]string{"format": gridText(col.Format)}))
	}
	if col.Length > 0 {
		lines = append(lines, i18n.SharedFormat(lang, "desktop.science.grid.bytesHint", map[string]string{"length": strconv.Itoa(col.Length)}))
	}
	if len(col.Name) > gridTextPreviewBytes || len(col.Type) > gridTextPreviewBytes ||
		len(col.Storage) > gridTextPreviewBytes || len(col.TimeZone) > gridTextPreviewBytes || len(label) > gridTextPreviewBytes || len(col.Format) > gridTextPreviewBytes {
		lines = append(lines, i18n.Shared(lang, "desktop.science.grid.headers.shortened"))
	}
	return strings.Join(lines, "\n")
}

type gridHeading struct {
	rect                     gfx.Rect
	title, label, hint, rank string
	metadata                 string
	keyboardTip              gridHeadingTip
	reference                string
	referenceWidth           float32
	direction                gfx.SortDirection
}

func (g *scienceGrid) headerMode() gridHeaderMode { return g.mode }
func (g *scienceGrid) setHeaderMode(mode gridHeaderMode) {
	if mode > gridHeaderLabels || mode == g.mode {
		return
	}
	g.mode = mode
	g.measured = false
	g.refreshPreviewHeaders()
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
	if column == 0 {
		return g.titles[column], ""
	}
	return g.columnHeading(g.titles[column], gridField(g.page, column))
}

func (g *scienceGrid) columnHeading(name string, col datasession.Column) (string, string) {
	if g.mode == gridHeaderNames {
		return name, ""
	}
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
