//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVisualScienceRChunksNarrowEditor(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR to capture the minimum split editor width")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	h, window := scienceHarness(t, "dark", "zh-Hans")
	narrowRChunkEditor(t, h)
	if err := window.Screenshot(filepath.Join(dir, "science-chunks-narrow-dark-zh-Hans.png")); err != nil {
		t.Fatal(err)
	}
}

func TestVisualScienceRChunkHistory(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" || os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR and OPENIDE_TEST_R=1 for live chunk history")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	h, window := scienceHarness(t, "light", "en")
	const source = historyReport + "\n```{r later}\nlate <- 1\n```"
	p, d := openSyncDocumentText(t, h, h.app.project.root, "flowers.qmd", source)
	t.Cleanup(func() { h.app.closeScience(p) })
	d.view.SetSelection(0, 0)
	h.redraw()
	h.clickLabeled(h.shared("desktop.science.chunkAll.run"))
	h.settleChain()
	v := d.rChunks
	if v == nil || len(v.history.items) != 2 || v.errorLine != 8 {
		t.Fatalf("no completed batch to browse: %q", p.science.console)
	}
	for _, obj := range p.science.objects {
		if obj.Name == "late" {
			t.Fatal("a failed block did not stop Run All")
		}
	}
	h.clickLabeled(h.shared("desktop.science.chunkHistory.open"))
	first := scienceRChunkTitle(h.app.language(), 1, "petals")
	h.pageHit(first)
	if err := window.Screenshot(filepath.Join(dir, "science-chunk-history-light-en.png")); err != nil {
		t.Fatal(err)
	}
	h.clickNamed(first)
	h.settleChain()
	if v.thumbnail == nil || v.thumbnail.state != canvasReady || len(v.plots) != 1 {
		t.Fatal("the earlier plot did not reopen")
	}
	// The popup overlaps the environment pane. Leave the pointer on
	// the revealed source instead of the project notice behind the menu.
	caret, ok := d.view.CaretRect()
	if !ok {
		t.Fatal("the selected chunk's code is outside the viewport")
	}
	at := center(caret)
	if err := h.driver.Move(at.X, at.Y); err != nil {
		t.Fatal(err)
	}
	h.redraw()
	if err := window.Screenshot(filepath.Join(dir, "science-chunk-recall-light-en.png")); err != nil {
		t.Fatal(err)
	}
}
