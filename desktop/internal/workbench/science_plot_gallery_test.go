package workbench

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/vivaui/viva/gfx"
)

func TestSciencePlotGallery(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	v := &p.science.scienceViewers
	dir := t.TempDir()
	first, broken, last := filepath.Join(dir, "one.png"), filepath.Join(dir, "missing.png"), filepath.Join(dir, "three.png")
	writePNG(t, first, 120, 600)
	writePNG(t, last, 1200, 480)
	a.addSciencePlots(p, []string{first, broken, last})
	a.openToolWindow(itemSciencePlots)
	h.settleChain()
	if v.plotCanvas == nil || v.plotCanvas.state != canvasReady {
		t.Fatal("missing current plot")
	}
	before := v.plotCanvas
	writePNG(t, last, 30, 30)
	open := func() {
		t.Helper()
		h.clickLabeled(h.shared("desktop.science.viewer.plotHistory"))
		h.clickNamed(h.shared("desktop.science.viewer.gallery"))
		h.settleChain()
		if !v.gallery.open || v.gallery.pending != nil || len(v.gallery.thumbs) != 3 {
			t.Fatalf("plot gallery open=%v pending=%v count=%d", v.gallery.open, v.gallery.pending != nil, len(v.gallery.thumbs))
		}
	}
	open()
	thumb := v.gallery.thumbs[last]
	portrait := v.gallery.thumbs[first]
	if thumb.Width != 360 || thumb.Height != 144 || portrait.Width != 45 || portrait.Height != 224 || len(v.gallery.thumbs[broken].Pix) != 0 {
		t.Fatalf("thumbnails %dx%d and %dx%d", thumb.Width, thumb.Height, portrait.Width, portrait.Height)
	}
	h.clickLabeled(h.shared("desktop.science.viewer.backToPlot"))
	if v.gallery.open || v.plotCanvas != before || v.plotIndex != 2 {
		t.Fatal("back replaced the original canvas")
	}
	open()
	if v.gallery.thumbs[first].Version != portrait.Version {
		t.Fatal("reopening re-read existing thumbnails")
	}
	// Replace an older picture after its thumbnail has been cached.
	writePNG(t, first, 420, 300)
	h.clickLabeled(h.format("desktop.science.plotPosition", map[string]string{"current": "1", "total": "3"}))
	h.settleChain()
	if v.plotIndex != 0 || v.gallery.open || v.plotCanvas == nil || v.plotCanvas.bitmap.Width != 420 {
		t.Fatal("wrong plot selected")
	}
	open()
	if b := v.gallery.thumbs[first]; b.Width != 314 || b.Height != 224 {
		t.Fatalf("previous thumbnail survived fresh decode: %dx%d", b.Width, b.Height)
	}
	v.removePlot()
	if _, ok := v.gallery.thumbs[first]; ok {
		t.Fatal("removed thumbnail was retained")
	}
	v.clearPlots()
	if len(v.gallery.thumbs) != 0 {
		t.Fatal("clearing history retained thumbnails")
	}
}

func TestSciencePlotThumbnailWaitsForCanvas(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	p := h.app.project
	v := &p.science.scienceViewers
	v.addPlots([]string{"current.png"}, nil)
	v.gallery.open = true
	v.plotCanvas = &imageCanvas{state: canvasDecoding}
	h.app.loadPlotThumbnail(p)
	if v.gallery.pending != nil {
		t.Fatal("started a second read before the canvas captured the current PNG")
	}
	v.plotLoading, v.plotCanvas = v.plotCanvas, nil
	h.app.loadPlotThumbnail(p)
	if v.gallery.pending != nil {
		t.Fatal("started reading while another canvas was pending")
	}
}

func TestSciencePlotGalleryLimits(t *testing.T) {
	var v scienceViewers
	var paths []string
	for i := range sciencePlotLimit {
		paths = append(paths, fmt.Sprintf("image-%d", i))
	}
	v.addPlots(paths, nil)
	v.gallery.thumbs = map[string]gfx.Bitmap{paths[0]: {Version: 1}, paths[1]: {Version: 2}}
	v.gallery.open = true
	v.addPlots([]string{"latest"}, nil)
	if v.gallery.open || len(v.gallery.thumbs) != 1 || v.gallery.thumbs[paths[1]].Version != 2 {
		t.Fatal("gallery did not release the evicted plot")
	}
	path := filepath.Join(t.TempDir(), "placeholder.png")
	writePNG(t, path, 20, 80)
	buf, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	bad := bytes.Clone(buf[:len(buf)/2])
	if b := sciencePlotThumbnail(path, bad); len(b.Pix) != 0 {
		t.Fatal("a corrupt snapshot was replaced by an unrelated picture")
	}
	if w, h := plotAspectFit(1, 100000, 360, 224); w != 1 || h != 224 {
		t.Fatalf("extreme aspect: %dx%d", w, h)
	}
}
