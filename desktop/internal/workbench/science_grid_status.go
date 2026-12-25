package workbench

import (
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func gridShortLabel(text string, n int) string {
	for i := range text {
		if n <= 0 {
			return text[:i] + "…"
		}
		n--
	}
	return text
}

func gridRuleLabel(lang i18n.Language, rule datasession.Filter) string {
	op := scienceOperatorLabel(lang, rule.Op)
	switch rule.Op {
	case "present", "missing":
		return op
	case "between":
		return op + " " + rule.Value + " – " + rule.Upper
	case "in", "not_in":
		values := make([]string, 0, 4)
		for _, v := range rule.Values[:min(len(rule.Values), 3)] {
			values = append(values, strconv.Quote(gridText(v)))
		}
		if n := len(rule.Values) - 3; n > 0 {
			values = append(values, "+"+strconv.Itoa(n))
		}
		return op + " " + strings.Join(values, ", ")
	}
	return op + " " + strconv.Quote(gridText(rule.Value))
}

// Keep the last accepted query visible while the user changes a draft. The
// local page is never used as an estimate of the size of the source table.
type gridQuerySummary struct {
	filters, matches, order  string
	shortMatches, shortOrder string
}

func (g *scienceGrid) querySummary(lang i18n.Language) gridQuerySummary {
	r := g.request
	active := len(r.Filters)
	if r.Query != "" {
		active++
	}
	var status gridQuerySummary
	if active > 0 {
		if active == 1 {
			status.filters = i18n.Shared(lang, "desktop.science.grid.filteredOne")
		} else {
			status.filters = i18n.SharedFormat(lang, "desktop.science.grid.filteredCount", map[string]string{"count": strconv.Itoa(active)})
		}
		count := strconv.Itoa(g.page.Total)
		if n := g.page.SourceTotal; n != nil {
			status.shortMatches = count + " / " + strconv.Itoa(*n)
			if *n > 0 {
				status.matches = profileShare(g.page.Total, *n)
			} else {
				status.matches = status.shortMatches
			}
		} else {
			status.shortMatches = count + " / ?"
			status.matches = i18n.SharedFormat(lang, "desktop.science.grid.unknownCount", map[string]string{"count": count})
		}
	}
	if n := len(gridSavedFilters(r)) - len(r.Filters); n > 0 {
		if status.filters != "" {
			status.filters += " · "
		}
		status.filters += i18n.SharedFormat(lang, "desktop.science.grid.pausedCount", map[string]string{"count": strconv.Itoa(n)})
	}
	if r.SortColumn > 0 {
		q := scienceQuery{source: g.page, metadata: g.queryMetadata}
		key := func(n int, desc bool) {
			mark := " ↑"
			if desc {
				mark = " ↓"
			}
			if status.order != "" {
				status.order += "  ·  "
				status.shortOrder += "  ·  "
			}
			status.order += q.columnName(lang, n) + mark
			status.shortOrder += "#" + strconv.Itoa(n) + mark
		}
		key(r.SortColumn, r.Descending)
		for _, k := range r.SortKeys {
			key(k.Column, k.Descending)
		}
	}
	return status
}

func (g *scienceGrid) withoutFilters() datasession.Request {
	req := g.filtered("")
	req.Filters, req.FilterDraft, req.ColumnGuards = nil, nil, nil
	return req
}

func (g *scienceGrid) withoutSort() datasession.Request {
	req := g.request
	req.SortColumn, req.Descending, req.SortKeys, req.ColumnGuards, req.Offset = 0, false, nil, nil, 0
	return req
}

func (g *scienceGrid) emptyLabel(lang i18n.Language) string {
	switch {
	case g.page.Total > 0:
		return i18n.Shared(lang, "desktop.science.grid.emptyPage")
	case g.request.Query == "" && len(g.request.Filters) == 0:
		return i18n.Shared(lang, "desktop.scienceGrid.empty")
	case g.page.SourceTotal == nil:
		return i18n.Shared(lang, "desktop.science.grid.noRowsUnknown")
	case *g.page.SourceTotal > 0:
		return i18n.Shared(lang, "desktop.science.grid.noRows")
	default:
		return i18n.Shared(lang, "desktop.scienceGrid.empty")
	}
}

func (a *App) scienceGridSummary(c ui.C, g *scienceGrid, busy bool, send func(datasession.Request)) {
	s, lang := g.summary, a.language()
	canUndo := g.canUndoGridFilter()
	if s.filters == "" && s.order == "" && !canUndo {
		return
	}
	showCode := a.project != nil && a.project.science.active() == &integrations.R
	ui.Container(c).FillWidth().MinWidth(0).Shrink(0).Children(func() {
		narrow, compact := !c.AtLeast(ui.Width(480)), !c.AtLeast(ui.Width(300))
		stacked := narrow && s.filters != "" && s.order != ""
		line := func(content func()) {
			row := ui.Row(c).FillWidth().Height(28).Items(ui.Center).Shrink(0).PadX(8).Gap(5).Clip()
			if compact {
				row.PadX(4).Gap(3)
			}
			row.Children(content)
		}
		text := func(part, value, compact string) ui.Box {
			shown := value
			if compact != "" {
				shown = compact
			}
			box := ui.Text(c, shown).MinWidth(0).Shrink(1).FontSize(a.theme.Metrics.FontSizeS).Ellipsis().EllipsisTooltip(true)
			if shown != value {
				// Preserve the full names and denominator for assistive
				// technology, even when there is room for ordinals only.
				box.HitWith(ui.ID(c.Part(part)), value, gfx.HitOptions{Role: gfx.RoleStatus, SkipFocus: true}).Tooltip(value)
			}
			return box
		}
		filters := func() {
			if canUndo {
				if _, clicked := a.toolIconButton(c.Part("undo-filter"), i18n.Shared(lang, "desktop.science.grid.undoFilter"), icons.Undo2, false, busy); clicked {
					if undo, ok := g.undoFilterRequest(); ok {
						g.filterUndo = nil
						send(undo)
					}
				}
			}
			if s.filters == "" {
				return
			}
			if !compact {
				ui.Icon(c, icons.ListFilter).Size(14, 14).Color(a.colors.Subtle).Shrink(0)
			}
			text("conditions", s.filters, "").Color(a.colors.Subtle)
			if s.matches != "" {
				short := ""
				if compact || showCode && !stacked && !c.AtLeast(ui.Width(400)) || g.page.SourceTotal == nil && !c.AtLeast(ui.Width(640)) {
					short = s.shortMatches
				}
				text("matching-rows", s.matches, short)
			}
			if stacked {
				ui.Spacer(c)
			}
			if g.Len() > 0 || s.matches == "" || g.page.Total > 0 {
				if _, clicked := a.toolIconButton(c.Part("clear-filters"), i18n.Shared(lang, "desktop.science.grid.clearFilters"), icons.X, false, busy); clicked {
					send(g.withoutFilters())
				}
			}
		}
		order := func() {
			if s.order == "" {
				return
			}
			if s.filters != "" && !stacked {
				ui.Divider(c).Height(14)
			}
			ui.Icon(c, icons.ArrowDownAZ).Size(14, 14).Color(a.colors.Subtle).Shrink(0)
			short := ""
			if narrow || s.filters != "" && !c.AtLeast(ui.Width(600)) {
				short = s.shortOrder
			}
			text("sort-order", s.order, short).Color(a.colors.Subtle)
			if stacked {
				ui.Spacer(c)
			}
			if _, clicked := a.toolIconButton(c.Part("clear-sort"), i18n.Shared(lang, "desktop.science.grid.clearSort"), icons.X, false, busy); clicked {
				send(g.withoutSort())
			}
		}
		actions := func() {
			if !showCode {
				return
			}
			if stacked {
				ui.Divider(c).Height(14)
			}
			if _, clicked := a.toolIconButton(c.Part("preview-query"), i18n.Shared(lang, "desktop.science.grid.queryPreview.open"), icons.FileCode, false, busy); clicked {
				if req, ok := g.queryCodeRequest(true); ok {
					send(req)
				}
			}
			if _, clicked := a.toolIconButton(c.Part("copy-query"), i18n.Shared(lang, "desktop.science.objects.copyExpression"), icons.Copy, false, busy); clicked {
				if req, ok := g.queryCodeRequest(false); ok {
					send(req)
				}
			}
		}
		if stacked {
			line(filters)
			line(func() { order(); actions() })
		} else {
			line(func() { filters(); order(); actions() })
		}
	})
}

func (a *App) scienceGridEmpty(c ui.C, g *scienceGrid, busy bool, send func(datasession.Request)) {
	lang := a.language()
	ui.Row(c).FillWidth().PadX(6).PadY(5).Gap(6).Shrink(0).Items(ui.Center).Justify(ui.Center).Children(func() {
		ui.Text(c, g.emptyLabel(lang)).MinWidth(0).Shrink(1).Ellipsis().EllipsisTooltip(true).Color(a.colors.Subtle)
		if g.page.Total > 0 && g.page.Offset > 0 {
			if ui.Button(c.Part("first-page"), i18n.Shared(lang, "desktop.science.grid.firstPage")).Small().Outline().Disabled(busy).Clicked() {
				req := g.request
				req.Offset = 0
				send(req)
			}
		} else if g.page.Total == 0 && (g.request.Query != "" || len(g.request.Filters) > 0) {
			if ui.Button(c.Part("clear-filters"), i18n.Shared(lang, "desktop.science.grid.clearFilters")).Small().Outline().Disabled(busy).Clicked() {
				send(g.withoutFilters())
			}
		}
	})
}
