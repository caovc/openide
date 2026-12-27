package workbench

import (
	"strconv"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func (a *App) drawScienceGrid(c ui.C, p *project, tab *scienceTableTab) {
	s := &p.science
	g := &tab.grid
	lang := a.language()
	g.acceptArrivedPage(tab, lang)
	a.scheduleGridRefresh(p, tab)
	if g.page == nil {
		label := i18n.Shared(lang, "desktop.scienceGrid.choose")
		if s.busy {
			label = i18n.Shared(lang, "native.loading")
		}
		a.panelMessage(c, label, a.colors.Subtle)
		return
	}
	a.scienceGridPage(c, g, s.busy, func(request datasession.Request) {
		if request.CatalogToken != 0 && (g.catalog.record != nil || g.catalog.step != nil) {
			a.sendGridRecord(p, tab, request)
			return
		}
		if request.Op == "columnProfile" || request.Op == "duplicateGroups" {
			a.postGridAnalysis(p, tab, request)
			return
		}
		if request.Op == "tableDrill" {
			a.postGridDrill(p, tab, request)
			return
		}
		if request.Op == "schema" && g.export.preview.open && g.export.preview.askedSchema {
			a.postExportSchema(p, tab, request)
			return
		}
		if request.ScrollRows {
			a.postScienceScroll(p, tab, request)
			return
		}
		if p.science.tables.open[tab.member] == tab && tab.page == g.page {
			if request.Refresh {
				g.auto.cancel()
			}
			a.sendScienceTo(p, request, tab)
		}
	})
}

func (a *App) scienceGridPage(c ui.C, g *scienceGrid, busy bool, dispatch func(datasession.Request)) {
	page := g.page
	detail := g.previewDetail
	send := func(request datasession.Request) {
		// A queued scope change may become ready on an idle paint. Viva
		// runs After for pointer/key events only. Use the same UI-thread
		// dispatcher as viewport reads for these one-shot requests.
		if request.Op == "columnProfile" || request.Op == "duplicateGroups" || request.Op == "tableDrill" {
			dispatch(request)
			return
		}
		c.After(func() {
			if g.page == page && (!g.stale || request.Op == "table" && request.Refresh) {
				dispatch(request)
			}
		})
	}
	ui.Column(c).Fill().Clip().Background(a.colors.Editor).Children(func() {
		if !g.stale {
			a.scienceGridToolbar(c, g, busy, send)
			a.scienceGridPinNotice(c.Part("pin-notice"), g, busy)
			a.scienceGridHiddenColumns(c.Part("hidden-columns"), g, busy)
			a.scienceGridFindBar(c.Part("find-bar"), g)
			a.scienceGridSliceBar(c.Part("slice-bar"), g)
			a.scienceGridCompare(c.Part("compare-values"), g)
			a.scienceGridQueryPreview(c.Part("query-preview"), g)
			a.scienceGridExportPreview(c.Part("export-preview"), g, busy, dispatch)
			a.scienceGridDrill(c.Part("nested-data"), g, busy, send)
			a.gridResultProgress(c, g)
			a.scienceGridSummary(c.Part("summary"), g, busy, send)
			a.gridWhitespaceLegend(c.Part("whitespace"), g)
			a.gridScaleLegend(c, g)
			if g.continuous && g.scrollError != "" {
				a.scienceGridScrollNotice(c.Part("scroll-error"), g, busy)
			}
		}
		if g.stale || g.rejected != "" {
			a.scienceGridNotice(c.Part("notice"), g, busy, send)
		}
		locked := busy || g.stale
		ui.Divider(c)
		if notice := g.sliceNotice(); notice != "" {
			ui.Row(c.Part("slice-notice")).FillWidth().MinWidth(0).Height(logToolbarHeight).Items(ui.Center).PadX(8).Shrink(0).Children(func() {
				ui.Text(c, notice).Grow(1).MinWidth(0).Color(a.colors.Subtle).Ellipsis().EllipsisTooltip(true)
			})
		}
		if notice := g.transposeNotice(); notice != "" {
			ui.Row(c.Part("transpose-notice")).FillWidth().MinWidth(0).Height(logToolbarHeight).Items(ui.Center).PadX(8).Shrink(0).Children(func() {
				ui.Text(c, notice).Grow(1).MinWidth(0).Color(a.colors.Subtle)
			})
		}
		frame := ui.Row(c.Part("table-frame")).FillWidth().MinWidth(0).Grow(1).Shrink(1).MinHeight(0).Clip().
			Draw(func(dc *ui.DrawContext) { g.viewport = dc.Rect.Width }).Children(func() {
			if g.slice.on && !g.stale {
				a.scienceGridSlice(c.Part("data"), g)
				return
			}
			if g.listDrill.on && !g.stale {
				a.scienceGridListDrill(c.Part("data"), g)
				return
			}
			if g.transpose.on {
				a.scienceGridTranspose(c.Part("data"), g)
				return
			}
			inspector := g.inspecting && g.Len() > 0 && len(g.page.Columns) > 0
			if !inspector || g.viewport >= gridDetailSplitWidth {
				a.scienceGridTable(c.Part("data"), g, locked, send, dispatch)
				if inspector {
					ui.Divider(c)
				}
			}
			if inspector {
				a.scienceGridDetail(c.Part("detail"), g, locked, send)
			}
		})
		if g.previewFocus {
			// An inspector can fill the split before the table has ever
			// been drawn. Viva assigns its row scope while painting it.
			frame.DrawOver(func(dc *ui.DrawContext) {
				g.previewFocus = false
				g.focusLoadedRow(dc.Canvas, g.currentRow())
			})
		}
		if g.Len() == 0 && !g.stale {
			a.scienceGridEmpty(c.Part("empty"), g, busy, send)
		}
		ui.Divider(c)
		a.scienceGridFooter(c.Part("pager"), g, locked, send)
		if detail != nil && g.previewDetail == detail {
			a.gridPreviewDialog(c.Part("preview-detail"), g, detail)
		}
	})
}

func (a *App) scienceGridNotice(c ui.C, g *scienceGrid, busy bool, send func(datasession.Request)) {
	lang := a.language()
	message := i18n.Shared(lang, "desktop.science.grid.stale")
	if g.refreshFailed {
		message = i18n.Shared(lang, "desktop.science.grid.unavailable")
	} else if !g.stale {
		message = i18n.SharedFormat(lang, "desktop.science.grid.rejected", map[string]string{"columns": g.rejected})
	}
	ui.Row(c).FillWidth().Height(logToolbarHeight).Items(ui.Center).PadX(8).Gap(6).Shrink(0).Background(a.colors.Panel).Children(func() {
		ui.Icon(c, icons.CircleAlert).Size(15, 15).Color(a.colors.Warning).Shrink(0)
		ui.Text(c, g.refreshNotice(message)).Grow(1).MinWidth(0).Ellipsis().EllipsisTooltip(true)
		if g.stale {
			if g.auto.enabled {
				if _, clicked := a.toolIconButton(c.Part("stop-auto-refresh"), i18n.Shared(lang, "desktop.science.grid.refresh.stop"), icons.Pause, false, false); clicked {
					g.auto.set(false)
				}
			}
			if a.gridInterruptButton(c.Part("interrupt-read"), g) {
				return
			}
			refresh := i18n.Shared(lang, "ui.refresh")
			button := ui.Button(c.Part("refresh"), refresh).Icon(icons.RefreshCw).Ghost().Disabled(busy).Shrink(0)
			if g.viewport >= 420 {
				button.Small()
			} else {
				button.IconOnly().Size(shellHideSize, shellHideSize).Tooltip(refresh)
			}
			if button.Clicked() {
				send(g.refreshRequest())
			}
		} else if _, clicked := a.toolIconButton(c.Part("dismiss"), i18n.Shared(lang, "desktop.science.grid.dismiss"), icons.X, false, false); clicked {
			g.rejected = ""
		}
	})
}

func (a *App) copyScienceSelection(g *scienceGrid) {
	if g.stale || g.selected.Len() == 0 {
		return
	}
	if g.transpose.on {
		// One selected cell would otherwise copy the original orientation.
		a.copyGridText(g.selectionTSV())
		return
	}
	if !g.includeRowNames() && g.selected.Len() == 1 && g.cells.anchorColumn > 0 && g.cells.anchorColumn == g.active {
		a.copyScienceCell(g)
		return
	}
	a.copyGridText(g.selectionTSV())
}

func (a *App) copyGridText(value string, err error) {
	if err != nil {
		a.operationFailed("clipboard_copy", err)
		a.notifyError(i18n.SharedFormat(a.language(), "desktop.files.copyFailed", map[string]string{"reason": treeErrorReason(err)}))
		return
	}
	a.copyMenuText(value)
}

// Keep Refresh (or Interrupt) and the actions menu reachable even in
// two editors side by side at the minimum supported window width.
const (
	gridViewMenuWidth   = 244
	gridDetailMenuWidth = 190
)

func (a *App) toggleGridList(g *scienceGrid, surface actionSurface) {
	a.performed("science.grid.listDrill", surface)
	if g.listDrill.on {
		g.closeLoadedList()
	} else if !g.openLoadedList() {
		a.operationRejected("science_grid_list_drill", "not_loaded")
	}
}

func (g *scienceGrid) toggleDetail() {
	if g.inspecting {
		g.closeDetail()
	} else {
		g.showDetail()
	}
}

func (a *App) gridToolbarOverflow(menu *ui.MenuItems, g *scienceGrid, width float32) {
	if width >= gridViewMenuWidth {
		return
	}
	lang := a.language()
	empty := g.Len() == 0 || len(g.page.Columns) == 0
	if menu.Item(i18n.Shared(lang, "desktop.science.grid.slice.open")).Icon(icons.LayoutGrid).Chosen(g.slice.open).Disabled(empty).Clicked() {
		a.performed("science.grid.slice.open", surfaceMenu)
		g.slice.open = !g.slice.open
	}
	if menu.Item(i18n.Shared(lang, "desktop.science.grid.listDrill.open")).Icon(icons.ListTree).Chosen(g.listDrill.on).Disabled(!g.loadedListReady()).Clicked() {
		a.toggleGridList(g, surfaceMenu)
	}
	if width < gridDetailMenuWidth && menu.Item(i18n.Shared(lang, "desktop.scienceGrid.details")).Icon(icons.PanelRight).Chosen(g.inspecting).Disabled(empty).Clicked() {
		g.toggleDetail()
	}
	menu.Separator()
}

func (a *App) scienceGridToolbar(c ui.C, g *scienceGrid, busy bool, send func(datasession.Request)) {
	lang := a.language()
	width := g.viewport
	if width == 0 {
		width = c.Bounds().Width
	}
	compact, narrow := width < 500, width < 360
	snapshot := g.page.PreviewID != ""
	toolbar := ui.Row(c).FillWidth().Height(logToolbarHeight).Items(ui.Center).PadX(8).Gap(4).Shrink(0)
	if width < gridViewMenuWidth {
		toolbar.PadX(2).Gap(1)
	} else if narrow {
		toolbar.PadX(4).Gap(2)
	}
	toolbar.Children(func() {
		// The trailing buttons can be clipped in a narrow editor split.
		interruptFirst := narrow && busy && a.gridInterruptButton(c.Part("interrupt-read"), g)
		a.scienceQueryButton(c.Part("query"), g, busy, send)
		if snapshot && !narrow {
			ui.Text(c, i18n.Shared(lang, "desktop.science.grid.snapshot")).FontSize(a.theme.Metrics.FontSizeS).
				Color(a.colors.Subtle).Shrink(0).PadX(4)
		}
		if !compact {
			ui.Text(c, g.page.Name).Bold().MaxWidthPercent(30).Shrink(1).MinWidth(0).PadX(4).Ellipsis().EllipsisTooltip(true)
			ui.Spacer(c)
		}
		a.scienceGridRowFilter(c.Part("row-filter"), g, width, narrow || snapshot && compact, busy, send)
		if narrow {
			ui.Spacer(c)
		} else {
			ui.Divider(c).Height(16)
		}
		a.scienceGridFindButton(c.Part("find-in-grid"), g)
		empty := g.Len() == 0 || len(g.page.Columns) == 0
		if width >= gridViewMenuWidth {
			if _, clicked := a.toolIconButton(c.Part("slice"), i18n.Shared(lang, "desktop.science.grid.slice.open"), icons.LayoutGrid, g.slice.open, empty); clicked {
				a.performed("science.grid.slice.open", surfaceButton)
				g.slice.open = !g.slice.open
			}
			if _, clicked := a.toolIconButton(c.Part("list-drill"), i18n.Shared(lang, "desktop.science.grid.listDrill.open"), icons.ListTree, g.listDrill.on, !g.loadedListReady()); clicked {
				a.toggleGridList(g, surfaceButton)
			}
		}
		a.scienceGridOverview(c.Part("overview"), g, busy, send)
		if width >= gridDetailMenuWidth {
			if _, clicked := a.toolIconButton(c.Part("inspect"), i18n.Shared(lang, "desktop.scienceGrid.details"), icons.PanelRight, g.inspecting, empty); clicked {
				g.toggleDetail()
			}
		}
		if busy || g.scrollPending() {
			if !interruptFirst && (narrow || !a.gridInterruptButton(c.Part("interrupt-read"), g)) {
				ui.Row(c).Size(shellHideSize, shellHideSize).Center().Children(func() {
					ui.Spinner(c).Size(14, 14)
				})
			}
		} else if a.gridRefreshButton(c.Part("refresh"), g) {
			send(g.refreshRequest())
		}
		a.scienceGridActions(c.Part("actions"), g, width, busy, send)
	})
	if snapshot && narrow {
		ui.Text(c, i18n.Shared(lang, "desktop.science.grid.snapshot")).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).Shrink(0).PadX(8)
	}
}

// Each axis has its own page and can jump directly to a one-based position.
// A column change keeps the same records, filter and absolute sort key.
func (a *App) scienceGridPager(c ui.C, g *scienceGrid, columns, busy bool, send func(datasession.Request)) {
	lang := a.language()
	jump := &g.rowJump
	offset, count, total, step := g.page.Offset, g.Len(), g.page.Total, g.request.Limit
	previous, next := i18n.Shared(lang, "desktop.scienceGrid.previousRows"), i18n.Shared(lang, "desktop.scienceGrid.nextRows")
	prompt := i18n.Shared(lang, "desktop.scienceGrid.jumpRow")
	if columns {
		jump = &g.columnJump
		offset, count, total, step = g.page.ColumnOffset, len(g.page.Columns), g.page.TotalColumns, g.request.ColumnLimit
		previous, next = i18n.Shared(lang, "desktop.scienceGrid.previousColumns"), i18n.Shared(lang, "desktop.scienceGrid.nextColumns")
		prompt = i18n.Shared(lang, "desktop.scienceGrid.jumpColumn")
	}
	first, last := offset+1, offset+count
	if count == 0 {
		first, last = 0, 0
	}
	// These two labels only change on an accepted page or locale change.
	// Avoid formatting six numbers and building template replacers per frame.
	if jump.label == "" {
		if columns {
			jump.label = i18n.SharedFormat(lang, "desktop.scienceGrid.columns", map[string]string{"first": strconv.Itoa(first), "last": strconv.Itoa(last), "total": strconv.Itoa(total)})
			jump.compact = i18n.SharedFormat(lang, "desktop.science.grid.columnsCompact", map[string]string{"first": strconv.Itoa(first), "last": strconv.Itoa(last)})
		} else if g.continuous {
			jump.label = i18n.SharedFormat(lang, "desktop.science.grid.scroll.loaded", map[string]string{"first": strconv.Itoa(first), "last": strconv.Itoa(last), "total": strconv.Itoa(total)})
			jump.compact = i18n.SharedFormat(lang, "desktop.science.grid.scroll.compact", map[string]string{"first": strconv.Itoa(first), "last": strconv.Itoa(last)})
		} else {
			jump.label = i18n.SharedFormat(lang, "desktop.scienceGrid.rows", map[string]string{"first": strconv.Itoa(first), "last": strconv.Itoa(last), "total": strconv.Itoa(total)})
			jump.compact = i18n.SharedFormat(lang, "desktop.science.grid.rowsCompact", map[string]string{"first": strconv.Itoa(first), "last": strconv.Itoa(last)})
		}
	}
	label, display := jump.label, jump.label
	if !c.AtLeast(ui.Width(480)) || g.continuous && g.selectionDropped && !c.AtLeast(ui.Width(780)) {
		display = jump.compact
	}
	// With every row in memory a jump is still useful, but needs neither
	// a new query nor page arrows. Leave manual-page navigation unchanged.
	localJump := g.continuous && !columns && offset == 0 && count == total && count > 1
	change := func(start int) {
		// Jumping to the same first column is not a refresh. Keep the
		// active match and its anchor instead of replacing the page.
		if columns && start == offset && g.find.open {
			return
		}
		if localJump {
			// The frozen row is already visible above the scrolling body.
			if slot := g.tableSlot(start); slot >= 0 {
				g.state.Scroll.ScrollTo(float32(slot) * g.rowHeight())
			}
			return
		}
		request := g.pagingRequest()
		if columns {
			request.ColumnOffset = start
			if g.continuous {
				request.Offset = g.scrollTopRow()
			} else {
				request.ColumnPage = true
			}
			request.GridFindToken = g.findTurnToken(start, true)
		} else {
			request.Offset = start
			request.GridFindToken = g.findPageToken(start)
		}
		send(request)
	}
	ui.Row(c).Items(ui.Center).MinWidth(0).Shrink(1).Children(func() {
		if offset == 0 && total <= count && !localJump {
			ui.Text(c, display).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).PadX(4).Shrink(1).Ellipsis().EllipsisTooltip(true)
			return
		}
		if !localJump {
			if _, clicked := a.toolIconButton(c.Part("previous"), previous, icons.ChevronLeft, false, busy || offset == 0); clicked {
				change(max(0, offset-step))
			}
		}
		key := c.Part("range")
		anchor := ui.Row(key).Height(24).Shrink(1).MinWidth(0).PadX(4).Items(ui.Center).
			Radius(a.theme.Metrics.RadiusItem()).
			HitWith(ui.ID(key), label, gfx.HitOptions{
				Role: gfx.RoleButton, Cursor: gfx.PointerCursorHand,
				Expandable: true, Expanded: jump.open,
			}).Tooltip(prompt).Disabled(busy).Hover(ui.Look{}.Background(a.colors.Hover)).Pressed(ui.Look{}.Background(a.colors.Active))
		anchor.Children(func() {
			ui.Text(c, display).FontSize(a.theme.Metrics.FontSizeS).Shrink(1).Ellipsis().EllipsisTooltip(true)
		})
		if anchor.Clicked() {
			jump.open = !jump.open
			jump.input = ""
		}
		if !localJump {
			if _, clicked := a.toolIconButton(c.Part("next"), next, icons.ChevronRight, false, busy || count == 0 || last >= total); clicked {
				change(last)
			}
		}
		ui.Popover(c, anchor, &jump.open, ui.PopoverSpec{Width: 220, Align: ui.Start}, func() {
			ui.Column(c).FillWidth().Gap(6).Pad(8).Children(func() {
				ui.Text(c, prompt).Bold()
				ui.Row(c).FillWidth().Gap(4).Items(ui.Center).Children(func() {
					field := ui.TextField(c, &jump.input, prompt, strconv.Itoa(first)).Grow(1).MinWidth(0).AutoFocus()
					position, err := strconv.Atoi(jump.input)
					valid := err == nil && position >= 1 && position <= total && !busy
					_, clicked := a.toolIconButton(c.Part("go"), prompt, icons.ArrowRight, false, !valid)
					if valid && (clicked || field.Submitted()) {
						jump.open = false
						change(position - 1)
					}
				})
			})
		})
	})
}
