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
	filters, matches, order    string
	shortMatches, shortOrder   string
	sortCount, description     string
	rowNumber, sortNumber      string
	filterNumber, pausedNumber string
}

func (g *scienceGrid) querySummary(lang i18n.Language) gridQuerySummary {
	r := g.request
	active := len(r.Filters)
	if r.Query != "" {
		active++
	}
	var status gridQuerySummary
	if active > 0 {
		status.filterNumber = strconv.Itoa(active)
		if active == 1 {
			status.filters = i18n.Shared(lang, "desktop.science.grid.filteredOne")
		} else {
			status.filters = i18n.SharedFormat(lang, "desktop.science.grid.filteredCount", map[string]string{"count": status.filterNumber})
		}
		count := strconv.Itoa(g.page.Total)
		status.rowNumber = count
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
		status.pausedNumber = strconv.Itoa(n)
		if status.filters != "" {
			status.filters += " · "
		}
		status.filters += i18n.SharedFormat(lang, "desktop.science.grid.pausedCount", map[string]string{"count": status.pausedNumber})
	}
	if r.SortColumn > 0 {
		status.sortNumber = strconv.Itoa(1 + len(r.SortKeys))
		if len(r.SortKeys) == 0 {
			status.sortCount = i18n.Shared(lang, "desktop.science.grid.summary.sortOne")
		} else {
			status.sortCount = i18n.SharedFormat(lang, "desktop.science.grid.summary.sortCount", map[string]string{"count": status.sortNumber})
		}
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
	for _, line := range [...]string{status.filters, status.matches, status.order} {
		if line != "" {
			if status.description != "" {
				status.description += "\n"
			}
			status.description += line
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
	hasSummary := s.filters != "" || s.order != ""
	if !hasSummary && !canUndo {
		return
	}
	// An undo-only row has no query to summarize. Keep its button
	// reachable even when the last active query was collapsed.
	collapsed := hasSummary && g.summaryCollapsed
	showCode := a.project != nil && a.project.science.active() == &integrations.R
	ui.Container(c).FillWidth().MinWidth(0).Shrink(0).Children(func() {
		narrow, compact := !c.AtLeast(ui.Width(480)), !c.AtLeast(ui.Width(300))
		split := !c.AtLeast(ui.Width(240))
		// The short fraction contains digits and ASCII separators only.
		// Prefer an exact numerator to the first few digits of a long row
		// count. The full fraction remains the tooltip and accessible name.
		longCount := len(s.shortMatches) > 10
		lowerCount := compact && longCount || split && s.matches != ""
		stacked := lowerCount || (narrow || longCount && !c.AtLeast(ui.Width(640))) && s.filters != "" && s.order != ""
		fraction := s.shortMatches
		if split || longCount && (compact || len(fraction) > 14 && !c.AtLeast(ui.Width(400))) {
			fraction = s.rowNumber
		}
		line := func(content func()) {
			row := ui.Row(c).FillWidth().Height(28).Items(ui.Center).Shrink(0).PadX(8).Gap(5).Clip()
			if split {
				row.PadX(2).Gap(1)
			} else if compact {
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
		toggle := func() {
			if !hasSummary {
				return
			}
			key := c.Part("summary-toggle")
			label, icon := i18n.Shared(lang, "desktop.science.grid.summary.collapse"), icons.ChevronDown
			if collapsed {
				label, icon = i18n.Shared(lang, "desktop.science.grid.summary.expand"), icons.ChevronRight
			}
			button := ui.Button(key, label).Icon(icon).IconOnly().Ghost().Size(22, 22).Shrink(0).
				HitWith(ui.ID(key), label, gfx.HitOptions{
					Role: gfx.RoleButton, Cursor: gfx.PointerCursorHand, Description: s.description,
					Expandable: true, Expanded: !collapsed,
				}).Tooltip(label)
			if button.Clicked() {
				g.summaryCollapsed = !collapsed
			}
		}
		conditions := func() {
			if s.filters == "" {
				return
			}
			if !split {
				box := text("conditions", s.filters, "").Shrink(0)
				if !collapsed {
					box.Color(a.colors.Subtle)
				}
				return
			}
			// A split at the minimum window width can be under 200 px.
			// Keep active and paused counts separate and the full localized
			// explanation available to screen readers and on hover.
			ui.Row(c).Items(ui.Center).Gap(1).Shrink(0).HitWith(ui.ID(c.Part("conditions")), s.filters,
				gfx.HitOptions{Role: gfx.RoleStatus, SkipFocus: true}).Tooltip(s.filters).Children(func() {
				if s.filterNumber != "" {
					ui.Icon(c, icons.ListFilter).Size(12, 12).Color(a.colors.Subtle)
					ui.Text(c, s.filterNumber).FontSize(a.theme.Metrics.FontSizeS)
				}
				if s.pausedNumber != "" {
					ui.Icon(c, icons.Pause).Size(12, 12).Color(a.colors.Subtle)
					ui.Text(c, s.pausedNumber).FontSize(a.theme.Metrics.FontSizeS)
				}
			})
		}
		if collapsed {
			line(func() {
				toggle()
				conditions()
				if s.matches != "" {
					ui.Divider(c).Height(14).Shrink(0)
					text("matching-rows", s.matches, fraction)
				}
				if s.order != "" {
					if s.filters != "" {
						ui.Divider(c).Height(14).Shrink(0)
					}
					short := s.sortCount
					if compact {
						short = s.sortNumber
					}
					if !narrow || compact {
						ui.Icon(c, icons.ArrowDownAZ).Size(14, 14).Color(a.colors.Subtle).Shrink(0)
					}
					text("sort-order", s.order, short).Color(a.colors.Subtle).Shrink(0)
				}
			})
			return
		}
		filters := func() {
			toggle()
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
			if c.AtLeast(ui.Width(600)) {
				ui.Icon(c, icons.ListFilter).Size(14, 14).Color(a.colors.Subtle).Shrink(0)
			}
			conditions()
			if s.matches != "" && !lowerCount {
				short := ""
				if compact || showCode && !stacked && !c.AtLeast(ui.Width(400)) || (longCount || g.page.SourceTotal == nil) && !c.AtLeast(ui.Width(640)) {
					short = fraction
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
			if lowerCount {
				text("matching-rows", s.matches, fraction).Shrink(0)
			}
			if s.order == "" {
				return
			}
			if lowerCount || s.filters != "" && !stacked {
				ui.Divider(c).Height(14)
			}
			ui.Icon(c, icons.ArrowDownAZ).Size(14, 14).Color(a.colors.Subtle).Shrink(0)
			short := ""
			if narrow || s.filters != "" && !c.AtLeast(ui.Width(600)) {
				short = s.shortOrder
			}
			if split {
				short = s.sortNumber
			} else if lowerCount || compact && len(g.request.SortKeys) > 1 {
				short = s.sortCount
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
			if stacked && !split {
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
				req := g.pagingRequest()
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
