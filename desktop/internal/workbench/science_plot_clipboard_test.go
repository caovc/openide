package workbench

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/vivaui/viva/gfx"
)

func TestSciencePlotClipboard(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	dir := t.TempDir()
	first, last := filepath.Join(dir, "a.png"), filepath.Join(dir, "b.png")
	writePNG(t, first, 180, 200)
	writePNG(t, last, 850, 490)
	expected, err := os.ReadFile(last)
	if err != nil {
		t.Fatal(err)
	}
	a.addSciencePlots(p, []string{first, last})
	a.openToolWindow(itemSciencePlots)
	h.settleChain()
	v := &p.science.scienceViewers
	if v.plotCanvas == nil || v.plotCanvas.state != canvasReady {
		t.Fatal("missing displayed plot")
	}
	v.plotCanvas.zoomTo(zoomRequest{to: 0.25})
	// A local file can be replaced after drawing. Copy the picture the
	// user saw, including its original pixel dimensions.
	writePNG(t, last, 24, 24)
	copyPlot := h.shared("desktop.science.viewer.copyPlot")
	h.clickLabeled(copyPlot)
	if !bytes.Equal(h.driver.ClipboardImage(), expected) {
		t.Fatal("clipboard did not receive the original displayed PNG")
	}
	// Do not let a new history item take over an old press.
	switchWhileHolding := func(label string, index, width int) {
		t.Helper()
		at := center(h.hitLabeled(label))
		if err := h.driver.Press(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
			t.Fatal(err)
		}
		v.selectPlot(index)
		a.invalidator.Invalidate()
		h.settleChain()
		if v.plotCanvas == nil || v.plotCanvas.state != canvasReady || v.plotCanvas.bitmap.Width != width {
			t.Fatal("history did not switch to the preceding plot")
		}
		if err := h.driver.Release(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
			t.Fatal(err)
		}
		h.settleChain()
		if v.plotIndex != index || len(v.plotPaths) != 2 || v.plotExportOpen {
			t.Fatalf("stale %q acted on the next plot", label)
		}
	}
	switchWhileHolding(copyPlot, 0, 180)
	if !bytes.Equal(h.driver.ClipboardImage(), expected) {
		t.Fatal("a press from another plot overwrote the clipboard")
	}
	h.clickLabeled(copyPlot)
	if !bytes.Equal(h.driver.ClipboardImage(), v.plotPNG) || len(v.plotPNG) == 0 {
		t.Fatal("copy was not restored on the next click")
	}
	// The platform refuses malformed data without touching the clipboard.
	good := v.plotPNG
	v.plotPNG = []byte("invalid PNG")
	h.clickLabeled(copyPlot)
	if !bytes.Equal(h.driver.ClipboardImage(), good) || len(a.notifications.list) == 0 ||
		a.notifications.list[0].text != h.shared("desktop.science.viewer.copyPlotFailed") {
		t.Fatal("image error must explain the failed plot copy and leave the clipboard intact")
	}
	v.plotPNG = good
	p.scienceLayout.expanded = itemSciencePlots
	a.invalidator.Invalidate()
	h.settleChain()
	switchWhileHolding(h.shared("desktop.science.viewer.savePlot"), 1, 24)
	switchWhileHolding(h.shared("desktop.science.viewer.removePlot"), 0, 180)
}
