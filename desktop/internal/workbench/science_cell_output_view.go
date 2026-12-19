package workbench

import (
	"slices"
	"strconv"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// The host supplies buttons so the editor keeps its own focus and caret
// checks. Cell presentation does not run code or switch the active session.
type scienceCellButton func(part, label, hint string, icon gfx.Icon, showText, enabled bool, action func())

func (a *App) drawScienceCellOutput(c ui.C, p *project, v *scienceCellOutput, label string, stale bool, active func() bool, button scienceCellButton) {
	if v.notebook == nil {
		a.drawScienceCellBody(c, p, v, label, stale, active, button)
		return
	}
	// Leave at least three fifths of the cell pane for its source.
	height := float32(28)
	if !v.folded {
		height += v.contentHeight()
	}
	ui.Column(c.Part("embedded-output")).FillWidth().Height(height).MaxHeightPercent(40).Shrink(1).MinHeight(0).Clip().Children(func() {
		a.drawScienceCellBody(c, p, v, label, stale, active, button)
	})
}

func (v *scienceCellOutput) contentHeight() float32 {
	if v.showPlot && v.plotCount() > 0 {
		return 182
	}
	return 106
}

func (a *App) drawScienceCellBody(c ui.C, p *project, v *scienceCellOutput, label string, stale bool, active func() bool, button scienceCellButton) {
	lang := a.language()
	count := v.plotCount()
	plot := v.showPlot && count > 0
	ui.Row(c.Part("output-actions")).Height(28).Shrink(0).FillWidth().Items(ui.Center).Gap(3).PadX(5).Children(func() {
		fold, arrow := i18n.Shared(lang, "desktop.science.cell.collapse"), icons.ChevronDown
		if v.folded {
			fold, arrow = i18n.Shared(lang, "desktop.science.cell.expand"), icons.ChevronRight
		}
		button("fold", fold, fold, arrow, false, true, func() {
			v.folded = !v.folded
			if v.folded {
				v.releaseThumbnail()
			}
		})
		title, color := label, a.colors.Subtle
		if v.notebook != nil && v.notebook.failed {
			color = a.theme.Danger
		}
		if stale {
			title, color = i18n.Shared(lang, "desktop.science.cell.stale"), a.colors.Warning
		}
		ui.Text(c, title).Color(color).FontSize(a.theme.Metrics.FontSizeS).Grow(1).MinWidth(0).Ellipsis().EllipsisTooltip(true)
		if count == 0 || v.folded {
			return
		}
		mode, icon := i18n.Shared(lang, "desktop.science.cell.plots"), icons.Image
		if v.notebook != nil {
			mode = i18n.Shared(lang, "desktop.science.notebookOutput.images")
		}
		if plot {
			mode, icon = i18n.Shared(lang, "desktop.science.cell.text"), icons.FileText
		}
		if v.result != "" {
			button("display", mode, mode, icon, c.AtLeast(ui.Width(520)), true, func() {
				v.showPlot = !v.showPlot
				if !v.showPlot {
					v.releaseThumbnail()
				}
			})
		}
		if !plot {
			return
		}
		if count > 1 {
			prev := i18n.Shared(lang, "desktop.science.cell.previous")
			next := i18n.Shared(lang, "desktop.science.cell.next")
			if v.notebook != nil {
				prev = i18n.Shared(lang, "desktop.science.notebookOutput.previous")
				next = i18n.Shared(lang, "desktop.science.notebookOutput.next")
			}
			button("prevPlot", prev, prev, icons.ChevronLeft, false, v.index > 0, func() { v.selectPlot(v.index - 1) })
			if c.AtLeast(ui.Width(360)) {
				at, total := strconv.Itoa(v.index+1), strconv.Itoa(count)
				var position string
				if v.notebook != nil {
					position = i18n.SharedFormat(lang, "desktop.science.notebookOutput.position", map[string]string{"current": at, "total": total})
				} else {
					position = i18n.SharedFormat(lang, "desktop.science.plotPosition", map[string]string{"current": at, "total": total})
				}
				ui.Text(c, position).Color(a.colors.Subtle).FontSize(a.theme.Metrics.FontSizeS).Shrink(0)
			}
			button("nextPlot", next, next, icons.ChevronRight, false, v.index+1 < count, func() { v.selectPlot(v.index + 1) })
		}
		if v.notebook != nil {
			return
		}
		open := i18n.Shared(lang, "desktop.science.cell.open")
		path := v.plots[v.index]
		button("openPlot", open, open, icons.ArrowUpRight, false, active(), func() {
			if !active() {
				return
			}
			if index := slices.Index(p.science.plotPaths, path); index >= 0 {
				p.science.selectPlot(index)
			} else {
				a.addSciencePlots(p, []string{path})
			}
			a.selectScienceTool(p, itemSciencePlots)
		})
	})
	if v.folded {
		return
	}
	body := ui.Column(c.Part("result")).FillWidth().Height(v.contentHeight()).Shrink(0).Clip().Background(a.colors.Panel)
	if v.notebook != nil {
		body = body.Shrink(1).MinHeight(0)
	}
	body.Children(func() {
		if !plot {
			if v.notebook != nil {
				a.scienceNotebookText(c, v, label)
			} else {
				a.scienceOutput(c, p, &v.output, v.result, "", label, "")
			}
			return
		}
		canvas := a.scienceCellCanvas(p, v)
		switch {
		case canvas == nil || canvas.state == canvasDecoding:
			ui.Row(c).Fill().Center().Children(func() { ui.Spinner(c) })
		case canvas.state == canvasFailed:
			message := i18n.Shared(lang, "desktop.viewer.imageFailed")
			if v.notebook != nil {
				message = i18n.Shared(lang, "desktop.science.notebookOutput.badImage")
			}
			a.panelMessage(c, message, a.colors.Subtle)
		default:
			label := i18n.Shared(lang, "desktop.science.cell.plots")
			if v.notebook != nil {
				label = i18n.Shared(lang, "desktop.science.notebookOutput.images")
			}
			a.imageCanvasView(c, label, canvas)
		}
	})
}
