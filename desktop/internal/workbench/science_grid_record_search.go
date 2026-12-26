package workbench

import (
	"strconv"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

// The first Enter chooses a match and focuses the list. Only a second
// Enter on a selected off-window field can request the value.
func (a *App) recordSearch(c ui.C, g *scienceGrid, busy bool, send func(datasession.Request)) bool {
	d, lang := &g.detail, g.language
	search := i18n.Shared(lang, "desktop.science.grid.record.search")
	hint := search
	if g.catalog.columns != nil {
		if d.hintColumns != g.page.TotalColumns || d.hintLanguage != lang {
			d.catalogHint = i18n.SharedFormat(lang, "desktop.science.grid.catalog.all", map[string]string{"total": strconv.Itoa(g.page.TotalColumns)})
			d.hintColumns, d.hintLanguage = g.page.TotalColumns, lang
		}
		hint = d.catalogHint
	}
	choose := false
	ui.Row(c).FillWidth().Height(28).Shrink(0).PadX(8).Items(ui.Center).Children(func() {
		field := ui.TextField(c, &d.search, search, search).MinWidth(0).Grow(1).Tooltip(hint)
		if d.search.Text() != "" && field.Action(icons.X, i18n.Shared(lang, "ui.clear")).ActionClicked() {
			d.search.SetText("")
			c.Canvas().RequestFocusOnce(field.N().ID)
		}
		choose = field.Submitted() && !d.search.GetEditor().CompositionActive()
	})
	if g.catalog.columns == nil && g.page.TotalColumns > len(g.page.Columns) && a.gridProfileCanRead() {
		a.gridCatalogScope(c.Part("catalog"), g, busy || g.stale || g.page.Stale || g.scrollPending() || send == nil, send)
		if g.catalog.failed {
			ui.Paragraph(c, i18n.Shared(lang, "desktop.science.grid.catalog.failed"), 2).PadX(8).FillWidth().Color(a.colors.Warning)
		}
	}
	return choose
}

// Keep type-ahead usable by starting labels with names. Two fields with
// the same name still need distinct accessible names.
func (g *scienceGrid) recordMatchLabel(i int) string {
	fields := g.detail.index.matches
	if i < 0 || i >= len(fields) {
		return ""
	}
	m := fields[i]
	if m.name == "" {
		return "#" + strconv.Itoa(m.number)
	}
	if m.local == 0 && m.number > 0 && m.number <= len(g.catalog.columns) && g.catalog.columns[m.number-1].Ambiguous ||
		m.local > 0 && g.page != nil && m.local <= gridFieldCount(g.page) && gridField(g.page, m.local).Ambiguous {
		return m.name + " #" + strconv.Itoa(m.number)
	}
	return m.name
}

func (g *scienceGrid) recordPosition() int {
	d := &g.detail
	if d.outside {
		pos := d.index.position(d.outsideNumber)
		if pos >= 0 && g.recordField(d.index.matches[pos]).Local == 0 {
			return pos
		}
		d.outside, d.outsideNumber, d.read = false, 0, nil
		d.index.resync = true
	}
	return d.index.position(gridFieldNumber(g.page, g.active))
}
