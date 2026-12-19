package workbench

import (
	"context"
	"errors"
	"image"
	"math"
	"slices"
	"sync/atomic"
	"time"

	"github.com/caovc/openide/desktop/internal/bgra"
	"github.com/vivaui/viva/gfx"
)

// Each cell or source document owns its output and navigation. Only the
// selected thumbnail is decoded. The session owns the original PNG files.
type scienceCellOutput struct {
	result           string
	output           scienceTranscript
	folded, showPlot bool
	plots            []string
	notebook         *scienceNotebookOutput
	index            int
	thumbnail        *imageCanvas
	loading          *imageCanvas
	cancel           context.CancelFunc
	texture          uint64
}

func (v *scienceCellOutput) clear() {
	v.output.clear(&v.result)
	v.releaseThumbnail()
	v.plots, v.index = nil, 0
	v.notebook = nil
	v.folded, v.showPlot = false, false
}

func (v *scienceCellOutput) addPlots(paths []string) {
	if len(paths) == 0 {
		return
	}
	v.releaseThumbnail()
	paths = paths[max(0, len(paths)-sciencePlotLimit):]
	if drop := len(v.plots) + len(paths) - sciencePlotLimit; drop > 0 {
		v.plots = slices.Delete(v.plots, 0, drop)
	}
	v.plots = append(v.plots, paths...)
	v.selectPlot(len(v.plots) - 1)
}

func (v *scienceCellOutput) selectPlot(index int) {
	if index < 0 || index >= v.plotCount() {
		return
	}
	if v.index != index {
		v.releaseThumbnail()
	}
	v.index, v.showPlot, v.folded = index, true, false
}

func (v *scienceCellOutput) releaseThumbnail() {
	if v.cancel != nil {
		v.cancel()
		v.cancel = nil
	}
	v.thumbnail = nil
}

// The small output area does not retain a full-resolution bitmap for
// every open editor. The Plots pane remains available for full size.
const (
	scienceCellPlotBytes  = 16 << 20
	scienceCellPlotPixels = 8 << 20
	scienceCellPlotWidth  = 560
	scienceCellPlotHeight = 350
)

var scienceCellTexture atomic.Uint32

func scienceCellBitmap(ctx context.Context, path string, texture uint64) (gfx.Bitmap, error) {
	src, _, _, err := decodeSciencePlot(path, scienceCellPlotBytes, scienceCellPlotPixels)
	if err != nil {
		return gfx.Bitmap{}, err
	}
	return scienceCellThumbnail(ctx, src, texture)
}

func scienceCellThumbnail(ctx context.Context, src image.Image, texture uint64) (gfx.Bitmap, error) {
	if err := ctx.Err(); err != nil {
		return gfx.Bitmap{}, err
	}
	w, h := float64(src.Bounds().Dx()), float64(src.Bounds().Dy())
	scale := min(scienceCellPlotWidth/w, scienceCellPlotHeight/h)
	if scale < 1 {
		var err error
		src, err = scaleSciencePlot(ctx, src, max(1, int(math.Round(w*scale))), max(1, int(math.Round(h*scale))))
		if err != nil {
			return gfx.Bitmap{}, err
		}
	}
	return bgra.Bitmap(src, texture), nil
}

func (a *App) scienceCellCanvas(p *project, v *scienceCellOutput) *imageCanvas {
	if v.thumbnail != nil || v.loading != nil {
		return v.thumbnail
	}
	if v.index < 0 || v.index >= v.plotCount() {
		return nil
	}
	if v.texture == 0 {
		v.texture = 0x43656c6c00000000 | uint64(scienceCellTexture.Add(1))
	}
	texture := v.texture
	// Copy the immutable input, never the editor's mutable selection.
	var load func(context.Context) (gfx.Bitmap, error)
	if v.notebook != nil {
		output := v.notebook.images[v.index]
		load = func(ctx context.Context) (gfx.Bitmap, error) { return scienceNotebookBitmap(ctx, output, texture) }
	} else {
		path := v.plots[v.index]
		load = func(ctx context.Context) (gfx.Bitmap, error) { return scienceCellBitmap(ctx, path, texture) }
	}
	canvas := &imageCanvas{state: canvasDecoding}
	a.makeImageCanvas(canvas)
	v.thumbnail, v.loading = canvas, canvas
	v.cancel = a.background(p, 15*time.Second, func(ctx context.Context) func(*App) {
		bitmap, err := load(ctx)
		return func(a *App) {
			if v.loading != canvas {
				return
			}
			v.loading, v.cancel = nil, nil
			if v.thumbnail != canvas {
				return
			}
			if err != nil {
				canvas.state = canvasFailed
				if !errors.Is(err, context.Canceled) {
					a.operationFailed("science_cell_plot", documentLogError(err))
				}
				return
			}
			bitmap.Version = sciencePlotVersion.Add(1)
			canvas.bitmap, canvas.state = bitmap, canvasReady
		}
	})
	return canvas
}
