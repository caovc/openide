package workbench

import (
	"strconv"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/ui"
)

// A queued click must still belong to this tab, client, row and field when
// it reaches the session. Never start a new interpreter for a record lookup.
func (a *App) sendGridRecord(p *project, tab *scienceTableTab, req datasession.Request) {
	g := &tab.grid
	if g.catalog.token != req.CatalogToken {
		return
	}
	r, step := g.catalog.record, g.catalog.step
	current := r != nil && r.client == p.science.client && (!r.field.Nested || p.science.active() == &integrations.R) && g.recordReadCurrent(r) ||
		step != nil && step.client == p.science.client && g.recordPageCurrent(step)
	if a.project == p && !p.science.busy && p.trust.allowed() && current &&
		p.science.tables.open[tab.member] == tab && tab.page == g.page {
		a.sendScienceTo(p, req, tab)
		if p.science.busy {
			return
		}
	}
	tab.receiveCatalog(req, datasession.Response{Interrupted: true})
}

func (r *gridRecordRead) copyLabel(lang i18n.Language) string {
	if r.structure != "" {
		return i18n.Shared(lang, "desktop.science.grid.copyStructure")
	}
	return gridCopyCellLabel(lang, r.field.Nested)
}

func (a *App) gridRecordValue(c ui.C, g *scienceGrid, field gridRecordField, submitted, busy bool, send func(datasession.Request)) {
	lang, r := g.language, g.detail.read
	if r != nil && r.verified {
		name := recordColumnName(lang, field.Column, field.Number)
		text := r.displayText()
		a.recordFieldHeading(c, field.Column, field.Number, func() {
			if text != nil {
				label := r.copyLabel(lang)
				if _, clicked := a.toolIconButton(c.Part("copy-record"), label, icons.Copy, false, false); clicked {
					a.copyMenuText(*text)
				}
			}
		})
		scope := i18n.SharedFormat(lang, "desktop.science.grid.recordRead.scope", map[string]string{"row": strconv.Itoa(g.page.Offset + r.row + 1), "column": strconv.Itoa(r.number)})
		ui.Wrap(c, scope).PadX(8).FillWidth().Shrink(0).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle)
		if text == nil || *text == "" {
			status := i18n.Shared(lang, "desktop.scienceGrid.missingValue")
			if text != nil {
				status = i18n.Shared(lang, "desktop.scienceGrid.emptyString")
			}
			ui.Text(c, status).PadX(8).FillWidth().Color(a.colors.Subtle)
			return
		}
		if field.Column.Nested {
			status := i18n.Shared(lang, "desktop.science.grid.preview.summary")
			if r.structure != "" {
				status = i18n.Shared(lang, "desktop.science.grid.structure")
			}
			ui.Text(c, status).PadX(8).FillWidth().Shrink(0).Color(a.colors.Subtle).Ellipsis().EllipsisTooltip(true)
			if r.drillToken != "" && a.project != nil && a.project.science.active() == &integrations.R {
				label := i18n.Shared(lang, "desktop.science.grid.drill.open")
				if a.gridOverviewAction(c.Part("open-source"), label, icons.ListTree, icons.ChevronRight, busy || g.scrollPending()) {
					level := gridDrillLevel{
						step: datasession.DrillStep{Row: r.sourceRow, Column: r.number},
						kind: r.drillKind, name: r.field.Name, record: r,
					}
					a.openGridDrill(g, level, send)
				}
			} else if r.drillKind == gridDrillUnverified {
				a.gridDrillUnavailable(c, lang)
			}
		}
		a.gridPagedText(c, &r.gridTextPage, *text, name, nil)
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
	blocked := field.Column.Nested && (a.project == nil || a.project.science.active() != &integrations.R || g.recordSourceRow(g.currentRow()) == 0)
	if r != nil && r.failed {
		message = i18n.Shared(lang, "desktop.science.grid.recordRead.failed")
	} else if r != nil || blocked {
		message = i18n.Shared(lang, "desktop.science.grid.recordRead.unverified")
	}
	ui.Wrap(c, message).PadX(8).FillWidth().Shrink(0).Color(a.colors.Subtle)
	if a.project == nil || a.project.science.client == nil || blocked || r != nil && !r.failed {
		return
	}
	disabled := busy || g.stale || g.page.Stale || g.scrollPending() || g.catalog.token != 0
	label := i18n.Shared(lang, "desktop.science.grid.recordRead.load")
	hint := i18n.Shared(lang, "desktop.science.grid.recordRead.hint")
	if field.Column.Nested {
		label = i18n.Shared(lang, "desktop.science.grid.recordRead.loadSummary")
		hint = i18n.Shared(lang, "desktop.science.grid.recordRead.summaryHint")
	}
	ui.Row(c.Part("fetch")).FillWidth().Height(32).PadX(8).Items(ui.Center).Children(func() {
		button := ui.Button(c.Part("read"), label).Outline().Small().Disabled(disabled).Tooltip(hint)
		if g.viewport > 0 && g.viewport < 245 {
			button.FillWidth().MinWidth(0).Children(func() {
				caption := label
				if !field.Column.Nested {
					caption = i18n.Shared(lang, "desktop.science.grid.recordRead.loadCompact")
				}
				ui.Icon(c, icons.Search).Size(14, 14).Shrink(0)
				ui.Text(c, caption).MinWidth(0).Shrink(1).Ellipsis().EllipsisTooltip(true)
			})
		} else {
			button.Icon(icons.Search)
		}
		clicked := button.Clicked()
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
