//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/editorview"
)

func TestVisualScienceCellOutputSession(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" || os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR and OPENIDE_TEST_R=1 for live document plots")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	h, window := scienceHarness(t, "light", "zh-Hans")
	h.app.settings.DisableAutoSave = true
	p, d := openSyncDocumentText(t, h, h.app.project.root, "petals.Rmd", scienceCellExample)
	t.Cleanup(func() { h.app.closeScience(p) })
	at := strings.Index(scienceCellExample, "print(")
	d.view.SetSelection(at, at)
	h.redraw()
	h.clickLabeled(h.shared("desktop.science.chunk.current"))
	h.settleChain()
	if v := d.rChunks; v == nil || v.thumbnail == nil || v.thumbnail.state != canvasReady {
		t.Fatalf("missing real R plot: %q", p.science.console)
	}
	if err := window.Screenshot(filepath.Join(dir, "science-cell-plots-light-zh-Hans.png")); err != nil {
		t.Fatal(err)
	}
	if got := h.driver.Snapshot().Focused; !d.view.Owns(got) {
		t.Errorf("editor lost focus after plotting: focused=%v editor=%v console=%v", got, d.hit, p.science.panels.fieldID)
	}
	h.clickLabeled(h.shared("desktop.science.cell.previous"))
	if err := d.view.ApplyEdits([]editorview.TextEdit{{Range: editorview.Range{Start: at, End: at}, Text: "# Review\n"}}); err != nil {
		t.Fatal(err)
	}
	h.redraw()
	if !h.showsWrapped(h.shared("desktop.science.cell.stale")) {
		t.Fatal("stale result was not labeled")
	}
	if err := window.Screenshot(filepath.Join(dir, "science-cell-stale-light-zh-Hans.png")); err != nil {
		t.Fatal(err)
	}
}
