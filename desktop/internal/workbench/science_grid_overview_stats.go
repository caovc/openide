package workbench

import (
	"strconv"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

// The profile lives in the same popover as the column search. Accepting a
// different table page discards the entire overview, including these counts.
type gridProfileView struct {
	*gridColumnProfile
	loadedPage               *datasession.Table
	loadedSAS                bool
	chart                    *gridAggregateChart
	chartLang                i18n.Language
	bars                     ui.ListState
	field                    datasession.Column
	span                     *gridProfileRange
	focus                    bool
	resetScroll              bool
	scope                    gridProfileScope
	picker                   gridProfileScope
	local, absolute, preview int
	loading, failed          bool
	unavailable              bool
	read                     gridProfileRead
	whole                    *gridColumnProfile
	wholeScope               gridProfileScope
	wholeRead                gridProfileRead
	wholeLoading             bool
	wholeFailed              bool
	wholeUnavailable         bool
	matched, source          gridMatchedProfile
	remote                   *gridMatchedProfile
	outliers                 *gridSourceRecords
	frequencies              *gridFrequencyList
	columnRange              gridColumnRange
}

func (o *gridOverview) showProfile(g *scienceGrid, index int) {
	if g.page == nil || index < 0 || index >= len(g.page.Columns) {
		return
	}
	o.quality = nil
	o.duplicateOpen = false
	o.duplicateScan = nil
	// Formatted SAS dates may look like ordinary serial numbers.
	// Compare their displayed values without interpreting their units.
	o.profile = &gridProfileView{
		gridColumnProfile: o.columnProfile(g.page, index),
		loadedPage:        g.page, loadedSAS: o.sas,
		focus: true, scope: gridProfileScopeLoaded, local: index,
		absolute: g.page.ColumnOffset + index + 1, preview: -1, field: g.page.Columns[index],
	}
}

func (a *App) scienceGridProfile(c ui.C, g *scienceGrid, height float32, busy bool, send func(datasession.Request)) {
	o, lang := &g.overview, g.language
	p := o.profile
	ui.Column(c.Part("profile")).FillWidth().Gap(5).Children(func() {
		if p.frequencies != nil {
			a.gridFrequencyBrowser(c.Part("frequencies"), g, p, height, busy)
			return
		}
		if p.outliers != nil {
			ui.Row(c.Part("outlier-header")).FillWidth().Items(ui.Center).Gap(5).PadX(3).Children(func() {
				if _, clicked := a.toolIconButton(c.Part("back"), i18n.Shared(lang, "desktop.science.grid.analysis.backToProfile"), icons.ChevronLeft, false, false); clicked {
					p.outliers = nil
				}
				ui.Text(c, i18n.SharedFormat(lang, "desktop.science.grid.analysis.outliers", map[string]string{"count": strconv.Itoa(p.remote.outside)})).Bold().Shrink(0)
				ui.Text(c, g.titles[p.local+1]).Grow(1).MinWidth(0).TextEnd().Ellipsis().EllipsisTooltip(true).Color(a.colors.Subtle)
			})
			if p.outliers != nil {
				ui.Divider(c)
				a.gridSourceRecordList(c, g, p.outliers, busy, send)
			}
			return
		}
		compact := c.Bounds().Width < 245
		browse := p.scope == gridProfileScopeLoaded && len(g.page.Columns) > 1
		ui.Row(c.Part("header")).FillWidth().Items(ui.Center).Gap(4).PadX(3).Children(func() {
			back, clicked := a.toolIconButton(c.Part("back"), i18n.Shared(lang, "desktop.science.grid.profile.back"), icons.ChevronLeft, false, false)
			if clicked {
				o.profile, o.refocus = nil, true
			}
			if p.focus && len(p.bins) == 0 {
				c.Canvas().RequestFocusOnce(back.N().ID)
				p.focus = false
			}
			if !compact && (!browse || c.Bounds().Width >= 360) {
				ui.Text(c, i18n.Shared(lang, "desktop.science.grid.analysis.summary")).Bold().Shrink(0)
			}
			ui.Button(c.Part("scope-help"), i18n.Shared(lang, "native.moreInformation")).Icon(icons.Info).IconOnly().Ghost().Size(18, 18).Shrink(0).
				Tooltip(i18n.Shared(lang, "desktop.science.grid.analysis.scopeHelp"))
			if compact && browse {
				ui.Spacer(c)
			} else {
				a.gridProfileField(c, g, p)
			}
			if browse && o.profile == p {
				a.gridProfileBrowse(c, g, p, busy, send)
			}
		})
		if o.profile != p {
			return
		}
		if compact && browse {
			ui.Row(c.Part("field")).FillWidth().Height(20).Gap(4).PadX(3).Items(ui.Center).Children(func() {
				a.gridProfileField(c, g, p)
			})
			height -= 25
		}
		a.gridProfileScopes(c, g, busy, send)
		a.offerColumnProfile(g, busy, send)
		moved := p.syncProfileRange(lang)
		if p.scope == gridProfileScopeLoaded && len(p.bins) > 0 {
			height -= 30
			if p.preview >= 0 {
				height -= 82
			}
		}
		gap := float32(7)
		if p.span != nil {
			gap = 3
			// Keep both handles and review accessible below the scrolling bars.
			if p.remote == nil {
				height -= 44
				if c.Bounds().Width < 245 {
					height -= 32
				}
			} else {
				height -= 76
			}
		}
		ui.Divider(c)
		expand := p.gridColumnProfile != nil && (len(p.ranks) > 0 || p.remote != nil && len(p.remote.returned) > 0)
		if expand {
			height -= 33
		}
		stats := ui.Scroll(c.Part("statistics")).Scrollbars().FillWidth().MaxHeight(max(88, height-148)).PadX(6).PadY(4).Gap(gap)
		if p.resetScroll {
			stats.ScrollState().Offset = 0
			p.resetScroll = false
		} else if moved {
			// Reveal the affected bars on a slider gesture in a short split.
			// Leave the initial summary and manual scrolling alone.
			stats.ScrollState().ScrollToEnd()
		}
		selectOutliers := false
		stats.Children(func() {
			note := func(text string) {
				ui.Paragraph(c, text, 0).FillWidth().Shrink(0).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle)
			}
			if p.scope == gridProfileScopeLoaded {
				a.gridColumnRange(c, g, busy || p.matched.token != 0 || p.source.token != 0, send)
			}
			a.gridColumnProfileSummary(c, g)
			a.gridProfileWhole(c, g)
			switch {
			case p.loading:
				note(i18n.Shared(lang, "desktop.science.grid.profileScope.loading"))
				return
			case p.unavailable:
				note(i18n.Shared(lang, "desktop.science.grid.profileScope.unavailable"))
				return
			case p.failed:
				note(i18n.Shared(lang, "desktop.science.grid.profileScope.failed"))
				return
			case p.remote != nil && p.remote.truncated:
				note(i18n.SharedFormat(lang, "desktop.science.grid.analysis.stopped", map[string]string{"rows": strconv.Itoa(p.remote.rows)}))
				return
			case p.remote != nil && !p.remote.hasCounts && !p.remote.nested:
				note(i18n.Shared(lang, "desktop.science.grid.analysis.unavailable"))
				return
			case p.scope == gridProfileScopeMatches:
				note(i18n.SharedFormat(lang, "desktop.science.grid.profileScope.matchesNote", map[string]string{"rows": strconv.Itoa(p.rows)}))
			case p.scope == gridProfileScopeSource:
				note(i18n.SharedFormat(lang, "desktop.science.grid.profileScope.sourceNote", map[string]string{"rows": strconv.Itoa(p.rows)}))
			case g.continuous:
				if p.rows == 0 {
					note(i18n.Shared(lang, "desktop.science.grid.scroll.empty"))
					return
				}
				note(i18n.SharedFormat(lang, "desktop.science.grid.scroll.scope", map[string]string{
					"first": strconv.Itoa(g.page.Offset + 1), "last": strconv.Itoa(g.page.Offset + p.rows),
				}))
			default:
				note(i18n.SharedFormat(lang, "desktop.science.grid.profile.scope", map[string]string{"rows": strconv.Itoa(p.rows)}))
			}
			switch {
			case p.rows == 0 && p.scope != gridProfileScopeLoaded:
				note(i18n.Shared(lang, "desktop.science.grid.analysis.empty"))
				return
			case p.rows == 0:
				note(i18n.Shared(lang, "desktop.science.grid.profile.empty"))
				return
			case p.nested:
				note(i18n.Shared(lang, "desktop.science.grid.profile.nested"))
				return
			case p.incomplete:
				note(i18n.Shared(lang, "desktop.science.grid.profile.incomplete"))
				return
			}
			count := func(k ui.C, label, value string) {
				if c.Bounds().Width < 245 {
					ui.Column(k).FillWidth().Shrink(0).Gap(2).Children(func() {
						ui.Text(c, label).FillWidth().Shrink(0).Color(a.colors.Subtle).FontSize(a.theme.Metrics.FontSizeS).Ellipsis().EllipsisTooltip(true)
						ui.Text(c, value).FillWidth().Shrink(0).Mono().Ellipsis().EllipsisTooltip(true)
					})
					return
				}
				ui.Row(k).FillWidth().Shrink(0).Items(ui.Center).Gap(6).Children(func() {
					ui.Text(c, label).Grow(1).MinWidth(0).Shrink(1).Ellipsis().EllipsisTooltip(true)
					ui.Text(c, value).Mono().Shrink(0)
				})
			}
			valid := i18n.Shared(lang, "desktop.science.grid.profile.valid")
			if p.mode == gridProfileCounts {
				valid = i18n.Shared(lang, "desktop.science.grid.profile.present")
			}
			count(c.Part("valid"), valid, strconv.Itoa(p.valid))
			count(c.Part("missing"), i18n.Shared(lang, "desktop.science.grid.profile.missing"), profileShare(p.missing, p.rows))
			if p.excluded > 0 {
				if p.field.Type == "integer64" {
					note(i18n.SharedFormat(lang, "desktop.science.grid.profile.integer64Excluded", map[string]string{"count": strconv.Itoa(p.excluded)}))
				} else {
					note(i18n.SharedFormat(lang, "desktop.science.grid.profile.excluded", map[string]string{"count": strconv.Itoa(p.excluded)}))
				}
			}
			switch {
			case p.missing == p.rows && p.scope != gridProfileScopeLoaded:
				note(i18n.Shared(lang, "desktop.science.grid.analysis.missing"))
			case p.missing == p.rows && g.continuous:
				note(i18n.Shared(lang, "desktop.science.grid.scroll.none"))
			case p.missing == p.rows:
				note(i18n.Shared(lang, "desktop.science.grid.profile.none"))
			case p.mode == gridProfileCounts:
				note(i18n.Shared(lang, "desktop.science.grid.profile.countsOnly"))
			case p.valid > 0:
				if hint := p.scopeConstantHint(lang); hint != "" {
					note(hint)
				}
				if p.mode == gridProfileNumbers {
					if p.remote == nil || p.remote.hasMean && p.remote.hasRange {
						a.gridProfileMetrics(c, p, lang)
						if p.remote != nil && p.remote == g.sessionProfile(gridProfileScopeSource) {
							a.gridScaleButton(c, g)
						}
					} else if p.remote.hasMean {
						count(c.Part("mean"), i18n.Shared(lang, "desktop.science.grid.profile.mean"), columnProfileMeanText(p.mean))
					}
					if p.fences {
						note(i18n.SharedFormat(lang, "desktop.science.grid.profile.fences", map[string]string{
							"q1": profileNumberText(p.q1), "q3": profileNumberText(p.q3),
							"lower": profileNumberText(p.lowerFence), "upper": profileNumberText(p.upperFence),
						}))
						if p.remote != nil {
							a.gridProfileOutliers(c, g)
						} else if len(p.outside) == 0 {
							note(i18n.Shared(lang, "desktop.science.grid.profile.inside"))
						} else {
							note(i18n.SharedFormat(lang, "desktop.science.grid.profile.outside", map[string]string{
								"count": strconv.Itoa(len(p.outside)), "values": p.outsidePreview,
							}))
							selectOutliers = a.gridSelectOutliers(c, g, busy)
						}
					}
				}
				if len(p.bins) > 0 {
					a.gridProfileDistribution(c, p, lang)
					if p.span == nil {
						a.gridDistributionFilter(c, g, busy)
					}
				}
				if p.shortened {
					note(i18n.Shared(lang, "desktop.science.grid.profile.shortened"))
				}
			}
		})
		if selectOutliers && g.selectLoadedOutliers() {
			g.focusLoadedRow(c.Canvas(), g.currentRow())
			return
		}
		if p.span != nil {
			a.gridProfileRangeBar(c.Part("range"), g, busy)
		}
		if expand && a.gridOverviewAction(c.Part("more-values"), i18n.Shared(lang, "desktop.science.grid.frequency.open"), icons.ListOrdered, icons.ChevronRight, g.stale || g.scrollPending()) {
			p.openFrequencyList(lang)
			c.Canvas().RequestFrame()
			return
		}
		a.gridProfileCategoryPreview(c, g)
		a.gridProfileSelectLoaded(c.Part("select-loaded"), g, busy)
	})
}

func profileShare(n, total int) string {
	return strconv.Itoa(n) + " / " + strconv.Itoa(total) + "  (" + gridProfilePercent(n, total) + ")"
}

func (a *App) gridProfileMetrics(c ui.C, p *gridProfileView, lang i18n.Language) {
	ui.Row(c.Part("summary")).FillWidth().Height(48).Shrink(0).Gap(4).Children(func() {
		metric := func(k ui.C, label string, value float64) {
			ui.Column(k).Grow(1).Basis(0).MinWidth(0).FillHeight().Center().PadX(2).Gap(3).
				Radius(a.theme.Metrics.RadiusItem()).Background(a.colors.Hover).Children(func() {
				ui.Text(c, label).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).FillWidth().TextCenter().Ellipsis()
				short, full := strconv.FormatFloat(value, 'g', 6, 64), profileNumberText(value)
				text := ui.Text(c, short).FillWidth().TextCenter().Mono().Ellipsis().EllipsisTooltip(true)
				if short != full {
					text.OverflowTooltip(full)
				}
			})
		}
		metric(c.Part("min"), i18n.Shared(lang, "desktop.science.grid.profile.minimum"), p.minimum)
		metric(c.Part("mean"), i18n.Shared(lang, "desktop.science.grid.profile.mean"), p.mean)
		metric(c.Part("max"), i18n.Shared(lang, "desktop.science.grid.profile.maximum"), p.maximum)
	})
}

func (p *gridProfileView) distributionChart(lang i18n.Language) *gridAggregateChart {
	// Installing a new scope resets the list, including its label callback.
	if p.chart == nil || p.chartLang != lang || p.bars.Label == nil {
		p.chart, p.chartLang = &gridAggregateChart{}, lang
		p.chart.setBars(p.gridColumnProfile, lang)
		p.bars.Label = p.chart.list.Label
	}
	return p.chart
}

func (a *App) gridProfileDistribution(c ui.C, p *gridProfileView, lang i18n.Language) {
	chart := p.distributionChart(lang)
	ui.Divider(c)
	ui.Paragraph(c, chart.title, 2).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).FillWidth().Shrink(0)
	rowHeight := float32(27)
	compact := c.Bounds().Width < 245
	if compact {
		rowHeight = gridCompactBarHeight
	} else if p.span != nil {
		rowHeight = 24
	}
	ui.List(c.Part("distribution"), &p.bars, len(chart.items), func(row ui.ListRow) {
		bar := chart.items[row.Index]
		selected := row.Selected()
		if p.span != nil {
			selected = row.Index >= p.span.first && row.Index < p.span.end
		}
		if compact {
			a.gridCompactBar(row, bar, selected)
			return
		}
		box := row.Element.FillWidth().Height(rowHeight).Items(ui.Center).PadX(5).Gap(5).Radius(a.theme.Metrics.RadiusItem()).Tooltip(bar.description)
		if selected {
			box = box.Background(a.colors.Selection)
		} else {
			box = box.Hover(ui.Look{}.Background(a.colors.Hover))
		}
		box.Children(func() {
			ui.Text(row.C, bar.name).WidthPercent(39).MinWidth(0).Shrink(1).Ellipsis()
			ui.Progress(row.C, bar.fraction).Grow(1).Basis(0).MinWidth(0).Height(5)
			ui.Text(row.C, bar.count).Mono().Width(float32(max(27, len(strconv.Itoa(p.valid))*9))).Shrink(0).TextEnd()
			ui.Text(row.C, bar.percent).Mono().Width(54).Shrink(0).TextEnd()
		})
	}).FillWidth().Height(rowHeight * float32(len(chart.items))).Shrink(0).Label(chart.title).Scrollbars()
	// Viva clamps Select to the declared list length. A neighboring
	// column may keep focus on its arrow but still needs an initial bin.
	if p.focus || p.span == nil && p.bars.Selected() < 0 {
		p.bars.Select(0)
	}
	if p.focus {
		c.Canvas().RequestFocusOnce(p.bars.RowID(0))
		p.focus = false
	}
	// A click or key chooses a row before this paint reads it. The initial
	// focus does not, so opening the chart does not preview a condition.
	if p.bars.Changed() {
		if i := p.bars.Selected(); i >= 0 {
			p.chooseProfileBin(i, lang)
		}
	}
	if row, ok := p.bars.Submitted(); ok {
		p.chooseProfileBin(row, lang)
	}
	if i := p.bars.Selected(); p.span == nil && i >= 0 && i < len(p.bins) {
		// Keyboard users get the same bounds, denominator and percentage as
		// the hover tooltip even when a narrow row elides its label.
		ui.Paragraph(c, p.bars.Label(i), 0).FillWidth().Shrink(0).FontSize(a.theme.Metrics.FontSizeS)
	}
}

func gridProfileWholeHeading(lang i18n.Language) string {
	if text := i18n.Shared(lang, "desktop.science.grid.profileWhole.heading"); text != "" {
		return text
	}
	return gridProfileScopeLabel(lang, gridProfileScopeSource)
}

func gridProfileWholeLine(lang i18n.Language, scope gridProfileScope, rows, valid, missing int) string {
	if text := i18n.SharedFormat(lang, "desktop.science.grid.profileWhole.source", map[string]string{
		"rows": strconv.Itoa(rows), "valid": strconv.Itoa(valid), "missing": strconv.Itoa(missing),
	}); text != "" && scope == gridProfileScopeSource {
		return text
	}
	return i18n.SharedFormat(lang, "desktop.science.grid.profileScope.sourceNote", map[string]string{"rows": strconv.Itoa(rows)})
}

// The source-table counts sit above the current page and name their own scope.
// They do not replace the page summary.
func (a *App) gridProfileWhole(c ui.C, g *scienceGrid) {
	p := g.overview.profile
	if p == nil || p.scope != gridProfileScopeLoaded || !p.wholePending() {
		return
	}
	lang := g.language
	ui.Column(c.Part("whole-table")).FillWidth().Gap(4).Children(func() {
		ui.Text(c, gridProfileWholeHeading(lang)).Bold().FillWidth().Shrink(0)
		switch {
		case p.wholeLoading:
			ui.Paragraph(c, i18n.Shared(lang, "desktop.science.grid.profileScope.loading"), 0).FillWidth().Shrink(0).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle)
		case p.wholeFailed:
			ui.Paragraph(c, i18n.Shared(lang, "desktop.science.grid.profileScope.failed"), 0).FillWidth().Shrink(0).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle)
		case p.whole == nil:
			ui.Paragraph(c, i18n.Shared(lang, "desktop.science.grid.profileScope.unavailable"), 0).FillWidth().Shrink(0).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle)
		default:
			ui.Paragraph(c, gridProfileWholeLine(lang, p.wholeScope, p.whole.rows, p.whole.valid, p.whole.missing), 0).FillWidth().Shrink(0).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle)
			count := func(k ui.C, label, value string) {
				ui.Row(k).FillWidth().Shrink(0).Items(ui.Center).Gap(6).Children(func() {
					ui.Text(c, label).Grow(1).MinWidth(0).Shrink(1).Ellipsis().EllipsisTooltip(true)
					ui.Text(c, value).Mono().Shrink(0)
				})
			}
			count(c.Part("valid"), i18n.Shared(lang, "desktop.science.grid.profile.valid"), strconv.Itoa(p.whole.valid))
			count(c.Part("missing"), i18n.Shared(lang, "desktop.science.grid.profile.missing"), profileShare(p.whole.missing, p.whole.rows))
		}
	})
	ui.Divider(c)
}

func gridProfileScopeLabel(lang i18n.Language, scope gridProfileScope) string {
	switch scope {
	case gridProfileScopeMatches:
		if text := i18n.Shared(lang, "desktop.science.grid.profileScope.matches"); text != "" {
			return text
		}
		return i18n.Shared(lang, "desktop.science.grid.exportPreview.matching")
	case gridProfileScopeSource:
		if text := i18n.Shared(lang, "desktop.science.grid.profileScope.source"); text != "" {
			return text
		}
		return i18n.Shared(lang, "desktop.sasTasks.source")
	default:
		if text := i18n.Shared(lang, "desktop.science.grid.profileScope.loaded"); text != "" {
			return text
		}
		return i18n.Shared(lang, "desktop.science.grid.exportPreview.loaded")
	}
}

func (a *App) gridProfileScopes(c ui.C, g *scienceGrid, busy bool, send func(datasession.Request)) {
	p := g.overview.profile
	if p == nil {
		return
	}
	scopes := []gridProfileScope{gridProfileScopeLoaded, gridProfileScopeMatches, gridProfileScopeSource}
	choose := func(scope gridProfileScope) {
		if scope == p.scope {
			return
		}
		a.performed("science.grid.profile.scope", surfaceButton)
		if scope != gridProfileScopeLoaded && a.columnRangeReady(g) && !g.page.Columns[p.local].Nested {
			p.scope = scope
			p.displaySessionProfile(g.sessionProfile(scope))
		} else if _, _, local := g.localProfileColumn(scope); local || !busy {
			if req, remote := g.chooseProfileScope(scope, a.gridUsingSAS()); remote && send != nil {
				send(req)
			}
		}
	}
	if c.Bounds().Width < 245 || g.language == i18n.English && c.Bounds().Width < 360 {
		// Viva attaches the open menu to the address of its bound value.
		// Keep it separate from the accepted scope until the change is valid.
		p.picker = p.scope
		if ui.Select(c.Part("scope-picker"), &p.picker, scopes, func(s gridProfileScope) string {
			return gridProfileScopeLabel(g.language, s)
		}).Label(i18n.Shared(g.language, "desktop.science.grid.profile.scopePicker")).FillWidth().MinWidth(0).Changed() {
			choose(p.picker)
		}
		return
	}
	ui.Row(c.Part("profile-scopes")).FillWidth().Gap(4).Children(func() {
		for i, scope := range scopes {
			button := ui.Button(c.Part("profile-scope-"+strconv.Itoa(i)), gridProfileScopeLabel(g.language, scope)).Small().Grow(1)
			if scope == p.scope {
				button = button.Ghost().Background(a.colors.Selection).Color(a.colors.Text)
			} else {
				button = button.Ghost()
			}
			if button.Clicked() {
				choose(scope)
			}
		}
	})
}

func (a *App) gridProfileCategoryPreview(c ui.C, g *scienceGrid) {
	p := g.overview.profile
	rule, ok := p.categoryRule()
	if !ok {
		return
	}
	column := ""
	if p.local >= 0 && p.local+1 < len(g.titles) {
		column = g.titles[p.local+1]
	}
	ui.Paragraph(c, i18n.SharedFormat(g.language, "desktop.science.grid.profileScope.preview", map[string]string{
		"column": column, "value": strconv.Quote(rule.Values[0]),
	}), 3).FillWidth().Shrink(0).FontSize(a.theme.Metrics.FontSizeS)
	if ui.Button(c.Part("cancel-category"), i18n.Shared(g.language, "ui.cancel")).Small().Outline().Clicked() {
		p.cancelCategoryPreview()
	}
}

func (a *App) gridProfileOutliers(c ui.C, g *scienceGrid) {
	p, lang := g.overview.profile, g.language
	ui.Row(c.Part("outliers")).FillWidth().Shrink(0).Gap(6).Items(ui.Center).Children(func() {
		color := a.colors.Subtle
		if p.remote.outside > 0 {
			color = a.colors.Text
		}
		ui.Text(c, i18n.SharedFormat(lang, "desktop.science.grid.analysis.outliers", map[string]string{"count": strconv.Itoa(p.remote.outside)})).
			MinWidth(0).Shrink(1).Ellipsis().EllipsisTooltip(true).Color(color)
		if len(p.remote.outsideRows) > 0 {
			ui.Spacer(c)
			if ui.Button(c.Part("show"), i18n.Shared(lang, "desktop.science.grid.analysis.showOutlier")).Small().Ghost().Icon(icons.ChevronRight).Clicked() {
				a.performed("science.grid.profile.outliers", surfaceButton)
				p.outliers = newGridSourceRecords(g.page, p.remote.outsideRows, p.absolute)
			}
		}
	})
}

func (a *App) gridDistributionFilter(c ui.C, g *scienceGrid, busy bool) {
	p := g.overview.profile
	// A click opens an editable draft. It never executes a condition on the
	// active page or changes the existing query without an explicit Apply.
	lang := g.language
	var rules []datasession.Filter
	if p.span != nil {
		rules = g.profileRangeRules(p.span.first, p.span.end)
	} else {
		_, i := p.choiceBins()
		rules = g.profileBinRules(i)
	}
	if len(rules) == 0 {
		return
	}
	disabled := busy || g.stale || g.page.Stale || g.open
	hint := i18n.Shared(lang, "desktop.science.grid.analysis.filterHelp")
	if len(gridSavedFilters(g.request))+len(rules) > queryMaxFilters {
		disabled = true
		hint = i18n.Shared(lang, "desktop.science.grid.context.limit")
	}
	if ui.Button(c.Part("review"), i18n.Shared(lang, "desktop.science.grid.analysis.filter")).Small().Outline().Icon(icons.ListFilter).
		Tooltip(hint).Disabled(disabled).Clicked() {
		a.performed("science.grid.profile.filter", surfaceButton)
		if g.openGridIntersection(rules...) {
			g.overview.open = false
		} else {
			a.operationRejected("science_grid_profile_filter", "filter_limit")
			a.notify(i18n.Shared(lang, "desktop.science.grid.context.limit"))
		}
	}
}
