package workbench

import (
	"path/filepath"
	"strconv"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

func (a *App) drawSciencePlots(c ui.C, p *project) {
	v, lang := &p.science.scienceViewers, a.language()
	ui.Container(c.Key("science-plots")).Fill().Clip().Background(a.colors.Editor).Children(func() {
		if len(v.plotPaths) == 0 {
			a.panelMessage(c, i18n.Shared(lang, "desktop.science.noPlots"), a.colors.Subtle)
			return
		}
		if v.gallery.open {
			a.drawSciencePlotGallery(c.Part("gallery").KeyInt(int(v.plotSelection)), p)
			return
		}
		path := v.plotPaths[v.plotIndex]
		canvas := a.sciencePlotCanvas(p, path)
		a.sciencePlotToolbar(c, p, path, canvas)
		ui.Divider(c)
		switch {
		case canvas == nil || canvas.state == canvasDecoding:
			ui.Row(c).Fill().Center().Children(func() { ui.Spinner(c) })
		case canvas.state == canvasFailed:
			a.imageFailure(c, path)
		default:
			a.imageCanvasView(c, i18n.Shared(lang, "desktop.science.plots"), canvas)
		}
	})
	a.drawSciencePlotExportDialog(c, p)
}

func (a *App) drawScienceWidget(c ui.C, p *project) {
	w, lang := p.science.widgetPreview, a.language()
	ui.Container(c.Key("science-widget")).Fill().Clip().Background(a.colors.Editor).Children(func() {
		managed := a.scienceShinyToolbar(c, p)
		if managed && a.drawShinyPage(c, p, w != nil) {
			return
		}
		if w == nil {
			message := i18n.Shared(lang, "desktop.science.noWidget")
			if managed {
				message = i18n.Shared(lang, "desktop.science.shiny.hint")
				if p.science.live != nil && p.science.live.shiny != nil {
					message = i18n.Shared(lang, "desktop.science.shiny.running")
				}
			}
			a.panelMessage(c, message, a.colors.Subtle)
			return
		}
		entry := a.scienceWidgetPage(p, w)
		a.scienceWidgetToolbar(c, p, w, entry)
		ui.Divider(c)
		switch {
		case w.loading:
			ui.Row(c).Fill().Center().Children(func() { ui.Spinner(c) })
		case w.tooLarge:
			a.panelMessage(c, i18n.Shared(lang, "desktop.htmlPreview.tooLarge"), a.colors.Subtle)
		case w.failed:
			a.panelMessage(c, i18n.Shared(lang, "desktop.htmlPreview.failed"), a.colors.Subtle)
		case entry == nil:
			a.panelMessage(c, i18n.Shared(lang, "desktop.science.external"), a.colors.Subtle)
		default:
			a.showSiteBody(c, entry, func() {
				if p.science.widgetPreview == w && w.entry == entry {
					entry.close()
					a.invalidator.Invalidate()
				}
			})
		}
	})
}

// The picker only builds a list while open. Identical file names are common
// (each widget has its own index.html), so identify entries by position.
func (a *App) scienceViewerHistory(c ui.C, p *project, widgets, showPosition, showArrows bool) {
	v, lang := &p.science.scienceViewers, a.language()
	selected, count, open := v.plotIndex, len(v.plotPaths), &v.plotHistoryOpen
	version := v.widgetHistoryVersion
	previous, next := i18n.Shared(lang, "desktop.science.previous"), i18n.Shared(lang, "desktop.science.next")
	label := i18n.Shared(lang, "desktop.science.viewer.plotHistory")
	if widgets {
		selected, count, open = v.widgetIndex, len(v.widgetPaths), &v.widgetHistoryOpen
		previous, next = i18n.Shared(lang, "desktop.science.viewer.previousWidget"), i18n.Shared(lang, "desktop.science.viewer.nextWidget")
		label = i18n.Shared(lang, "desktop.science.viewer.widgetHistory")
	}
	position := func(index int) string {
		current, total := strconv.Itoa(index+1), strconv.Itoa(count)
		if widgets {
			return i18n.SharedFormat(lang, "desktop.science.viewer.widgetPosition", map[string]string{"current": current, "total": total})
		}
		return i18n.SharedFormat(lang, "desktop.science.plotPosition", map[string]string{"current": current, "total": total})
	}
	selectAt := func(index int, surface actionSurface) {
		if index == selected || index < 0 || index >= count {
			return
		}
		c.After(func() {
			if widgets {
				if a.project != p || v.widgetHistoryVersion != version || index >= len(v.widgetPaths) {
					return
				}
				a.performed("science.selectWidget", surface)
				v.selectWidget(index)
			} else {
				a.performed("science.selectPlot", surface)
				v.selectPlot(index)
			}
		})
	}
	if showArrows {
		if a.viewerIconButtonDisabled(c.Part("previous"), previous, icons.ChevronLeft, selected == 0) {
			selectAt(selected-1, surfaceButton)
		}
		if a.viewerIconButtonDisabled(c.Part("next"), next, icons.ChevronRight, selected+1 == count) {
			selectAt(selected+1, surfaceButton)
		}
	}
	title := position(selected)
	anchor := ui.Button(c.Part("history"), title).Label(label).Ghost().Shrink(0)
	if showPosition {
		anchor.Small().Icon(icons.ChevronDown).Tooltip(label)
	} else {
		anchor.Icon(icons.History).IconOnly().Size(shellHideSize, shellHideSize).Tooltip(title)
	}
	if anchor.Clicked() {
		*open = !*open
	}
	if !*open {
		return
	}
	ui.Menu(c.Part("history-menu"), anchor, open, func(menu *ui.MenuItems) {
		if !widgets && count > 1 {
			if menu.Item(i18n.Shared(lang, "desktop.science.viewer.gallery")).Icon(icons.LayoutGrid).Clicked() {
				c.After(func() { v.gallery.open = true })
			}
			menu.Separator()
		}
		for i := count - 1; i >= 0; i-- {
			if menu.Item(position(i)).Chosen(i == selected).Clicked() {
				selectAt(i, surfaceMenu)
			}
		}
		if widgets {
			menu.Separator()
			if menu.Item(i18n.Shared(lang, "desktop.science.viewer.clearWidgets")).Icon(icons.Eraser).Clicked() {
				c.After(func() {
					if a.project != p || v.widgetHistoryVersion != version {
						return
					}
					a.performed("science.clearWidgets", surfaceMenu)
					a.setScienceWidget(p, "")
				})
			}
		}
	})
}

func (a *App) sciencePlotToolbar(c ui.C, p *project, path string, canvas *imageCanvas) {
	v, lang := &p.science.scienceViewers, a.language()
	ready := canvas != nil && canvas.state == canvasReady
	ui.Row(c.Part("toolbar")).Height(34).FillWidth().Shrink(0).Items(ui.Center).PadX(6).Gap(2).Background(a.colors.Panel).Children(func() {
		source := v.selectedPlotSource(path)
		wide := c.AtLeast(ui.Width(380)) || source == nil && c.AtLeast(ui.Width(348))
		position := c.AtLeast(ui.Width(480)) || source == nil && c.AtLeast(ui.Width(448))
		gallery := len(v.plotPaths) > 1 && (!wide && c.AtLeast(ui.Width(210)) || c.AtLeast(ui.Width(510)))
		showPosition := position || !wide && (c.AtLeast(ui.Width(300)) || !gallery && c.AtLeast(ui.Width(274)))
		a.scienceViewerHistory(c, p, false, showPosition, c.AtLeast(ui.Width(174)))
		if gallery && a.viewerIconButton(c.Part("gallery"), i18n.Shared(lang, "desktop.science.viewer.gallery"), icons.LayoutGrid) {
			c.After(func() { v.gallery.open = true })
		}
		ui.Spacer(c)
		// Moving through history by keyboard keeps focus on the arrows.
		// Only the actions that target a specific plot change identity.
		ui.Row(c.Part("actions").KeyInt(int(v.plotSelection))).Shrink(0).Items(ui.Center).Gap(2).Children(func() {
			if wide && ready {
				a.viewerZoom(c, canvas.zoom(), canvas.zoomTo)
			}
			a.sciencePlotCopyButton(c.Part("copy"), p, canvas)
			a.sciencePlotExportMenu(c.Part("export"), p, path, ready)
			edit := i18n.Shared(lang, "desktop.science.openPlot")
			remove := i18n.Shared(lang, "desktop.science.viewer.removePlot")
			clear := i18n.Shared(lang, "desktop.science.discard")
			fit := i18n.Shared(lang, "desktop.science.viewer.fit")
			showSource := i18n.Shared(lang, "desktop.science.plotSource.open")
			sourceDisabled := v.plotLookup != nil || p.science.busy || p.science.client == nil || !p.trust.allowed()
			if wide {
				v.plotMoreOpen = false
				if a.viewerIconButtonDisabled(c.Part("fit"), fit, icons.Scan, !ready) {
					a.performed("science.fitPlot", surfaceButton)
					canvas.zoomTo(zoomRequest{})
				}
				if source != nil && a.viewerIconButtonDisabled(c.Part("source"), showSource, icons.FileCode, sourceDisabled) {
					a.performed("science.plotSource", surfaceButton)
					c.After(func() { a.openSciencePlotSource(p, path) })
				}
				if a.viewerIconButton(c.Part("editor"), edit, icons.PanelsTopLeft) {
					c.After(func() { a.openViewer(p, path, viewerImage) })
				}
				if a.viewerIconButton(c.Part("remove"), remove, icons.Trash2) {
					a.performed("science.removePlot", surfaceButton)
					c.After(v.removePlot)
				}
				if a.viewerIconButton(c.Part("clear"), clear, icons.Eraser) {
					a.performed("science.clearPlots", surfaceButton)
					c.After(v.clearPlots)
				}
				return
			}
			anchor, clicked := a.toolIconButton(c.Part("more"), i18n.Shared(lang, "desktop.science.viewer.more"), icons.Ellipsis, v.plotMoreOpen, false)
			if clicked {
				v.plotMoreOpen = !v.plotMoreOpen
			}
			if v.plotMoreOpen {
				ui.Menu(c.Part("more-menu"), anchor, &v.plotMoreOpen, func(menu *ui.MenuItems) {
					if menu.Item(i18n.Shared(lang, "desktop.viewer.zoomIn")).Icon(icons.ZoomIn).Disabled(!ready).Clicked() {
						a.performed("science.zoomIn", surfaceMenu)
						canvas.zoomTo(zoomRequest{by: imageZoomStep})
					}
					if menu.Item(i18n.Shared(lang, "desktop.viewer.zoomOut")).Icon(icons.ZoomOut).Disabled(!ready).Clicked() {
						a.performed("science.zoomOut", surfaceMenu)
						canvas.zoomTo(zoomRequest{by: -imageZoomStep})
					}
					if menu.Item(i18n.Shared(lang, "desktop.viewer.resetZoom")).Disabled(!ready).Clicked() {
						a.performed("science.actualSize", surfaceMenu)
						canvas.zoomTo(zoomRequest{to: 1})
					}
					if menu.Item(fit).Icon(icons.Scan).Disabled(!ready).Clicked() {
						a.performed("science.fitPlot", surfaceMenu)
						canvas.zoomTo(zoomRequest{})
					}
					menu.Separator()
					if source != nil && menu.Item(showSource).Icon(icons.FileCode).Disabled(sourceDisabled).Clicked() {
						a.performed("science.plotSource", surfaceMenu)
						c.After(func() { a.openSciencePlotSource(p, path) })
					}
					if menu.Item(edit).Icon(icons.PanelsTopLeft).Clicked() {
						c.After(func() { a.openViewer(p, path, viewerImage) })
					}
					if menu.Item(remove).Icon(icons.Trash2).Clicked() {
						a.performed("science.removePlot", surfaceMenu)
						c.After(v.removePlot)
					}
					if menu.Item(clear).Icon(icons.Eraser).Clicked() {
						a.performed("science.clearPlots", surfaceMenu)
						c.After(v.clearPlots)
					}
				})
			}
		})
	})
}

func (a *App) scienceWidgetToolbar(c ui.C, p *project, w *scienceWidgetPreview, entry *previewPage) {
	lang := a.language()
	ui.Row(c.KeyInt(int(p.science.widgetHistoryVersion))).Height(34).FillWidth().Shrink(0).Items(ui.Center).PadX(6).Gap(2).Background(a.colors.Panel).Children(func() {
		siteHistory := entry != nil && (entry.view.CanGoBack() || entry.view.CanGoForward())
		name := filepath.Base(w.path)
		title := siteBarInfo(entry, name)
		// Keep the widget trail separate from a site's own navigation.
		if len(p.science.widgetPaths) > 0 {
			a.scienceViewerHistory(c, p, true, c.AtLeast(ui.Width(320)), !siteHistory || c.AtLeast(ui.Width(224)))
		} else if title == "" {
			title = name
		}
		ui.Text(c, title).Grow(1).MinWidth(0).Shrink(1).Ellipsis().Color(a.colors.Subtle)
		// Keep keyboard focus on the history arrows during navigation, but
		// cancel held page actions when another artifact takes their place.
		ui.Row(c.KeyInt(int(w.version))).Shrink(0).Items(ui.Center).Gap(2).Children(func() {
			if siteHistory {
				a.siteNavActions(c, entry, false)
			} else if entry != nil || w.failed || w.tooLarge {
				if entry != nil && entry.view.IsLoading() {
					ui.Spinner(c).Size(12, 12).Shrink(0)
				}
				if a.viewerIconButton(c.Part("reload"), i18n.Shared(lang, "desktop.htmlPreview.reload"), icons.RefreshCw) {
					a.performed("science.reloadWidget", surfaceButton)
					if entry != nil {
						entry.view.Reload()
					} else {
						c.After(func() {
							if a.project == p && p.science.widgetPreview == w {
								p.science.replaceWidget(w.path)
							}
						})
					}
				}
			}
			label := i18n.Shared(lang, "desktop.science.browser")
			browser := ui.Button(c.Part("browser"), label).Ghost().Icon(icons.ExternalLink).Shrink(0)
			if c.AtLeast(ui.Width(448)) {
				browser.Small()
			} else {
				browser.IconOnly().Size(shellHideSize, shellHideSize).Tooltip(label)
			}
			if browser.Clicked() {
				c.After(func() {
					if a.project == p && p.science.widgetPreview == w {
						if p.science.active().Widgets {
							a.openWidgetBrowser(p, w)
						} else {
							a.browserOpen(w.path, surfaceButton)
						}
					}
				})
			}
		})
	})
}
