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
	lang := a.language()
	plot := v.showPlot && len(v.plots) > 0
	ui.Row(c.Part("output-actions")).Height(28).FillWidth().Items(ui.Center).Gap(3).PadX(5).Children(func() {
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
		if stale {
			title, color = i18n.Shared(lang, "desktop.science.cell.stale"), a.colors.Warning
		}
		ui.Text(c, title).Color(color).FontSize(a.theme.Metrics.FontSizeS).Grow(1).MinWidth(0).Ellipsis().EllipsisTooltip(true)
		if len(v.plots) == 0 || v.folded {
			return
		}
		mode, icon := i18n.Shared(lang, "desktop.science.cell.plots"), icons.Image
		if plot {
			mode, icon = i18n.Shared(lang, "desktop.science.cell.text"), icons.FileText
		}
		button("display", mode, mode, icon, c.AtLeast(ui.Width(520)), true, func() {
			v.showPlot = !v.showPlot
			if !v.showPlot {
				v.releaseThumbnail()
			}
		})
		if !plot {
			return
		}
		if len(v.plots) > 1 {
			prev := i18n.Shared(lang, "desktop.science.cell.previous")
			next := i18n.Shared(lang, "desktop.science.cell.next")
			button("prevPlot", prev, prev, icons.ChevronLeft, false, v.index > 0, func() { v.selectPlot(v.index - 1) })
			if c.AtLeast(ui.Width(360)) {
				position := i18n.SharedFormat(lang, "desktop.science.plotPosition", map[string]string{"current": strconv.Itoa(v.index + 1), "total": strconv.Itoa(len(v.plots))})
				ui.Text(c, position).Color(a.colors.Subtle).FontSize(a.theme.Metrics.FontSizeS).Shrink(0)
			}
			button("nextPlot", next, next, icons.ChevronRight, false, v.index+1 < len(v.plots), func() { v.selectPlot(v.index + 1) })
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
	height := float32(106)
	if plot {
		height = 182
	}
	ui.Column(c.Part("result")).FillWidth().Height(height).Shrink(0).Clip().Background(a.colors.Panel).Children(func() {
		if !plot {
			a.scienceOutput(c, p, &v.output, v.result, "", label, "")
			return
		}
		canvas := a.scienceCellCanvas(p, v)
		switch {
		case canvas == nil || canvas.state == canvasDecoding:
			ui.Row(c).Fill().Center().Children(func() { ui.Spinner(c) })
		case canvas.state == canvasFailed:
			a.panelMessage(c, i18n.Shared(lang, "desktop.viewer.imageFailed"), a.colors.Subtle)
		default:
			a.imageCanvasView(c, i18n.Shared(lang, "desktop.science.cell.plots"), canvas)
		}
	})
}
