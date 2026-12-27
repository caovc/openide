package workbench

import (
	"context"
	"crypto/sha256"
	"slices"
	"sync/atomic"

	"github.com/caovc/openide/desktop/internal/bgra"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/vivaui/viva/gfx"
)

// sciencePlotPreviewID is the texture id of the export dialog's preview.
// It stays distinct from the plot pane so a later chart cannot replace it.
const sciencePlotPreviewID uint64 = 0x5072657600000001

// Paths belong to the session. Dropping a plot here leaves the file available
// to any editor tab that is still displaying it.
type scienceViewers struct {
	plotPaths                     []string
	plotSources                   []*datasession.PlotSource
	plotLookup                    *datasession.PlotSource
	plotIndex                     int
	plotSelection                 uint32
	gallery                       sciencePlotGallery
	plotCanvas, plotLoading       *imageCanvas
	plotDigest                    [sha256.Size]byte
	plotPNG                       []byte
	plotHistoryOpen, plotMoreOpen bool
	plotExportOpen                bool
	plotExport                    *sciencePlotExport
	plotDialog                    *sciencePlotDialog
	vectorPlots                   map[string][]string
	vectorPlotReasons             map[string]string
	wholePointPDFs                []string
	widgetPaths                   []string
	widgetHistoryVersion          uint32
	widgetIndex                   int
	widgetHistoryOpen             bool
	widgetPreview                 *scienceWidgetPreview
	widgetBrowsers                map[string]*scienceBrowserSite
	render                        *scienceRRender
	renderPaths                   []string
	reportPaths                   []string
}

const (
	sciencePlotLimit   = 25
	scienceWidgetLimit = datasession.WidgetHistoryLimit
)

type sciencePlotExport struct {
	cancel context.CancelFunc
}

// Each plotting reply carries the current R display-list cache. Other
// replies leave it alone. An empty cache expires earlier vector entries.
func (v *scienceViewers) updatePlotVectors(r *datasession.Response) {
	if r.VectorPlots != nil || r.VectorPlotReasons != nil {
		v.vectorPlots, v.vectorPlotReasons = r.VectorPlots, r.VectorPlotReasons
		v.wholePointPDFs = r.WholePointPDFs
	}
}

func (v *scienceViewers) close() {
	v.render.stop()
	if v.plotExport != nil {
		v.plotExport.cancel()
	}
	v.replaceWidget("")
	v.closeWidgetBrowsers()
	*v = scienceViewers{}
}

func (v *scienceViewers) selectPlot(index int) {
	// The index and even the path can be reused when new output arrives
	// or the user switches sessions. A held toolbar button must then expire.
	v.plotSelection = sciencePlotVersion.Add(1)
	v.gallery.retain(v.plotPaths)
	v.plotLookup = nil
	v.plotIndex, v.plotCanvas = index, nil
	v.plotDigest = [sha256.Size]byte{}
	v.plotPNG = nil
	// An open export dialog keeps the plot it pinned. Switching history,
	// including a plot that arrives while the dialog is up, must not retarget it.
	v.plotHistoryOpen, v.plotMoreOpen, v.plotExportOpen = false, false, false
}

func (v *scienceViewers) removePlot() {
	v.plotPaths = slices.Delete(v.plotPaths, v.plotIndex, v.plotIndex+1)
	v.plotSources = slices.Delete(v.plotSources, v.plotIndex, v.plotIndex+1)
	v.selectPlot(max(0, min(v.plotIndex, len(v.plotPaths)-1)))
}

func (v *scienceViewers) clearPlots() {
	v.plotPaths = nil
	v.plotSources = nil
	v.selectPlot(0)
}

func (a *App) addSciencePlots(p *project, paths []string) {
	p.science.addPlots(paths, nil)
}

func (v *scienceViewers) addPlots(paths []string, source *datasession.PlotSource) {
	if len(paths) == 0 {
		return
	}
	paths = paths[max(0, len(paths)-sciencePlotLimit):]
	if drop := len(v.plotPaths) + len(paths) - sciencePlotLimit; drop > 0 {
		v.plotPaths = slices.Delete(v.plotPaths, 0, drop)
		v.plotSources = slices.Delete(v.plotSources, 0, drop)
	}
	v.plotPaths = append(v.plotPaths, paths...)
	for range paths {
		v.plotSources = append(v.plotSources, source)
	}
	v.selectPlot(len(v.plotPaths) - 1)
}

// Allocate plot selections and texture revisions across session restarts.
var sciencePlotVersion atomic.Uint32
var scienceWidgetVersion atomic.Uint32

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
		decoded, raw, digest, err := decodeSciencePlot(path, viewerImageBytes, viewerImagePixels)
		var bitmap gfx.Bitmap
		if err == nil {
			bitmap = bgra.Bitmap(decoded, 0x506c6f7400000000)
		}
		return func(a *App) {
			if v.plotLoading != canvas {
				return
			}
			v.plotLoading = nil
			if v.plotCanvas != canvas {
				return
			}
			// A file that was missing or replaced may now have different
			// pixels. Rebuild only this thumbnail when history next opens.
			delete(v.gallery.thumbs, path)
			if err != nil {
				canvas.state = canvasFailed
				a.operationFailed("science_plot_decode", documentLogError(err))
				return
			}
			bitmap.Version = sciencePlotVersion.Add(1)
			v.plotDigest = digest
			v.plotPNG = raw
			canvas.bitmap, canvas.state = bitmap, canvasReady
		}
	})
	return canvas
}

func cloneSciencePlotBitmap(b gfx.Bitmap) gfx.Bitmap {
	pix := make([]byte, len(b.Pix))
	copy(pix, b.Pix)
	b.Pix = pix
	b.ID = sciencePlotPreviewID
	if b.Version == 0 {
		b.Version = 1
	}
	return b
}
