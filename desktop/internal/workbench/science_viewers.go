package workbench

import (
	"context"
	"slices"
	"strconv"
	"sync/atomic"

	"github.com/1lck/Lithe-IDEA/desktop/internal/i18n"
	"github.com/1lck/Lithe-IDEA/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

// Paths belong to the session. Dropping a plot here leaves the file available
// to any editor tab that is still displaying it.
type scienceViewers struct {
	plotPaths               []string
	plotIndex               int
	plotCanvas, plotLoading *imageCanvas
	widgetPreview           *scienceWidgetPreview
}

const sciencePlotLimit = 25

func (a *App) addSciencePlots(p *project, paths []string) {
	if len(paths) == 0 {
		return
	}
	v := &p.science.scienceViewers
	paths = paths[max(0, len(paths)-sciencePlotLimit):]
	if drop := len(v.plotPaths) + len(paths) - sciencePlotLimit; drop > 0 {
		v.plotPaths = slices.Delete(v.plotPaths, 0, drop)
	}
	v.plotPaths = append(v.plotPaths, paths...)
	v.plotIndex = len(v.plotPaths) - 1
	v.plotCanvas = nil
}

// decodeViewerImage reserves its low IDs for editor tabs. Give the plot
// canvas a separate texture and advance its version even across restarts.
var sciencePlotVersion atomic.Uint32

func (a *App) sciencePlotCanvas(p *project, path string) *imageCanvas {
	v := &p.science.scienceViewers
	// Rapid navigation while decoding coalesces into the last selection.
	if v.plotCanvas != nil || v.plotLoading != nil {
		return v.plotCanvas
	}
	canvas := &imageCanvas{state: canvasDecoding}
	a.makeImageCanvas(canvas)
	v.plotCanvas, v.plotLoading = canvas, canvas
	a.background(p, 0, func(ctx context.Context) func(*App) {
		bitmap, err := decodeViewerImage(path, 1<<31)
		return func(a *App) {
			if v.plotLoading != canvas {
				return
			}
			v.plotLoading = nil
			if v.plotCanvas != canvas {
				return
			}
			if err != nil {
				canvas.state = canvasFailed
				a.operationFailed("science_plot_decode", documentLogError(err))
				return
			}
			bitmap.Version = sciencePlotVersion.Add(1)
			canvas.bitmap, canvas.state = bitmap, canvasReady
		}
	})
	return canvas
}

func (a *App) drawSciencePlots(c ui.C, p *project) {
	v, lang := &p.science.scienceViewers, a.language()
	ui.Column(c.Key("science-plots")).Fill().Clip().Background(a.colors.Editor).Children(func() {
		if len(v.plotPaths) == 0 {
			a.panelMessage(c, i18n.Shared(lang, "desktop.science.noPlots"), a.colors.Subtle)
			return
		}
		path := v.plotPaths[v.plotIndex]
		canvas := a.sciencePlotCanvas(p, path)
		ui.Row(c.Part("toolbar")).Height(34).FillWidth().Shrink(0).Items(ui.Center).PadX(8).Gap(4).Background(a.colors.Panel).Children(func() {
			if a.viewerIconButtonDisabled(c.Part("previous"), i18n.Shared(lang, "desktop.science.previous"), icons.ChevronLeft, v.plotIndex == 0) {
				c.After(func() { v.plotIndex--; v.plotCanvas = nil })
			}
			if a.viewerIconButtonDisabled(c.Part("next"), i18n.Shared(lang, "desktop.science.next"), icons.ChevronRight, v.plotIndex+1 == len(v.plotPaths)) {
				c.After(func() { v.plotIndex++; v.plotCanvas = nil })
			}
			position := i18n.SharedFormat(lang, "desktop.science.plotPosition", map[string]string{
				"current": strconv.Itoa(v.plotIndex + 1), "total": strconv.Itoa(len(v.plotPaths)),
			})
			ui.Text(c, position).Grow(1).Shrink(1).MinWidth(0).Ellipsis().Color(a.colors.Subtle)
			if canvas != nil && canvas.state == canvasReady {
				a.viewerZoom(c, canvas.zoom(), canvas.zoomTo)
			}
			if a.viewerIconButton(c.Part("editor"), i18n.Shared(lang, "desktop.science.openPlot"), icons.ExternalLink) {
				c.After(func() { a.openViewer(p, path, viewerImage) })
			}
			if a.viewerIconButton(c.Part("clear"), i18n.Shared(lang, "desktop.science.discard"), icons.Eraser) {
				c.After(func() { v.plotPaths, v.plotIndex, v.plotCanvas = nil, 0, nil })
			}
		})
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
}
