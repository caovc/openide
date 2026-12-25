package workbench

import (
	"strconv"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

// A queued click must still belong to this tab, client, row and field when
// it reaches the session. Never start a new interpreter for a record lookup.
func (a *App) sendGridRecord(p *project, tab *scienceTableTab, req datasession.Request) {
	g := &tab.grid
	r := g.catalog.record
	if r == nil || g.catalog.token != req.CatalogToken {
		return
	}
	if a.project == p && !p.science.busy && r.client == p.science.client && p.trust.allowed() &&
		p.science.tables.open[tab.member] == tab && tab.page == g.page && g.recordReadCurrent(r) {
		a.sendScienceTo(p, req, tab)
		if p.science.busy {
			return
		}
	}
	tab.receiveCatalog(req, datasession.Response{Interrupted: true})
}

func (a *App) gridRecordValue(c ui.C, g *scienceGrid, field gridRecordField, submitted, busy bool, send func(datasession.Request)) {
	lang, r := g.language, g.detail.read
	if r != nil && r.verified {
		name := recordColumnName(lang, field.Column, field.Number)
		a.recordFieldHeading(c, field.Column, field.Number, func() {
			if r.value != nil {
				if _, clicked := a.toolIconButton(c.Part("copy-record"), i18n.Shared(lang, "desktop.scienceGrid.copyCell"), icons.Copy, false, false); clicked {
					a.copyMenuText(*r.value)
				}
			}
		})
		scope := i18n.SharedFormat(lang, "desktop.science.grid.recordRead.scope", map[string]string{"row": strconv.Itoa(g.page.Offset + r.row + 1), "column": strconv.Itoa(r.number)})
		ui.Text(c, scope).PadX(8).FillWidth().Shrink(0).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).Ellipsis().EllipsisTooltip(true)
		if r.value == nil || *r.value == "" {
			text := i18n.Shared(lang, "desktop.scienceGrid.missingValue")
			if r.value != nil {
				text = i18n.Shared(lang, "desktop.scienceGrid.emptyString")
			}
			ui.Text(c, text).PadX(8).FillWidth().Color(a.colors.Subtle)
			return
		}
		a.gridPagedText(c, &r.gridTextPage, *r.value, name, nil)
		return
	}
	a.recordFieldHeading(c, field.Column, field.Number, nil)
	if r != nil && g.catalog.record == r {
		ui.Row(c.Part("loading")).FillWidth().Height(28).PadX(8).Gap(6).Items(ui.Center).Children(func() {
			ui.Spinner(c).Size(14, 14)
			ui.Text(c, i18n.Shared(lang, "native.loading")).Color(a.colors.Subtle)
		})
		return
	}
	message := i18n.Shared(lang, "desktop.science.grid.record.unloaded")
	if r != nil && r.failed {
		message = i18n.Shared(lang, "desktop.science.grid.recordRead.failed")
	} else if r != nil || field.Column.Nested {
		message = i18n.Shared(lang, "desktop.science.grid.recordRead.unverified")
	}
	ui.Wrap(c, message).PadX(8).FillWidth().Shrink(0).Color(a.colors.Subtle)
	if a.project == nil || a.project.science.client == nil || field.Column.Nested || r != nil && !r.failed {
		return
	}
	disabled := busy || g.stale || g.page.Stale || g.scrollPending() || g.catalog.token != 0
	label := i18n.Shared(lang, "desktop.science.grid.recordRead.load")
	ui.Row(c.Part("fetch")).FillWidth().Height(32).PadX(8).Items(ui.Center).Children(func() {
		clicked := ui.Button(c.Part("read"), label).Outline().Small().Icon(icons.Search).Disabled(disabled).
			Tooltip(i18n.Shared(lang, "desktop.science.grid.recordRead.hint")).Clicked()
		if disabled || !clicked && !submitted {
			return
		}
		if req, ok := g.recordReadRequest(a.project.science.client); ok {
			if submitted {
				a.performed("science.grid.record.load", surfaceShortcut)
			} else {
				a.performed("science.grid.record.load", surfaceButton)
			}
			send(req)
		} else {
			a.operationRejected("science_grid_record_read", "identity")
		}
	})
}
