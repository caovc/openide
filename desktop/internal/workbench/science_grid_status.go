package workbench

import (
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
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
	filters, matches, order string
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
			if *n > 0 {
				status.matches = profileShare(g.page.Total, *n)
			} else {
				status.matches = count + " / " + strconv.Itoa(*n)
			}
		} else {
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
		key := func(n int, desc bool) string {
			mark := " ↑"
			if desc {
				mark = " ↓"
			}
			return q.columnName(lang, n) + mark
		}
		status.order = key(r.SortColumn, r.Descending)
		for _, k := range r.SortKeys {
			status.order += "  ·  " + key(k.Column, k.Descending)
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
	undo, canUndo := g.undoFilterRequest()
	if s.filters == "" && s.order == "" && !canUndo {
		return
	}
	ui.Row(c).FillWidth().Height(28).Items(ui.Center).Shrink(0).PadX(8).Gap(5).Clip().Children(func() {
		text := func(value string) {
			ui.Text(c, value).MinWidth(0).Shrink(1).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).Ellipsis().EllipsisTooltip(true)
		}
		if canUndo {
			if _, clicked := a.toolIconButton(c.Part("undo-filter"), i18n.Shared(lang, "desktop.science.grid.undoFilter"), icons.Undo2, false, busy); clicked {
				g.filterUndo = nil
				send(undo)
			}
		}
		if s.filters != "" {
			ui.Icon(c, icons.ListFilter).Size(14, 14).Color(a.colors.Subtle)
			text(s.filters)
			if s.matches != "" {
				ui.Text(c, s.matches).MinWidth(0).Shrink(1).FontSize(a.theme.Metrics.FontSizeS).Ellipsis().EllipsisTooltip(true)
			}
			if g.Len() > 0 || s.matches == "" || g.page.Total > 0 {
				if _, clicked := a.toolIconButton(c.Part("clear-filters"), i18n.Shared(lang, "desktop.science.grid.clearFilters"), icons.X, false, busy); clicked {
					send(g.withoutFilters())
				}
			}
		}
		if s.order != "" {
			if s.filters != "" {
				ui.Divider(c).Height(14)
			}
			ui.Icon(c, icons.ArrowDownAZ).Size(14, 14).Color(a.colors.Subtle)
			text(s.order)
			if _, clicked := a.toolIconButton(c.Part("clear-sort"), i18n.Shared(lang, "desktop.science.grid.clearSort"), icons.X, false, busy); clicked {
				send(g.withoutSort())
			}
		}
		if a.project != nil && a.project.science.active() == &integrations.R {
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
