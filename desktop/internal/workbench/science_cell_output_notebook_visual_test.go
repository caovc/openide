//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Saved errors remain inspectable before starting any interpreter. Editing
// the source leaves that same traceback in place with a stale indicator.
func TestVisualScienceNotebookOutputError(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR to capture saved notebook errors")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	h, window := scienceHarness(t, "dark", "zh-Hans")
	a := h.app
	a.settings.DisableAutoSave = true
	p, d := openSyncDocumentText(t, h, a.project.root, "iris.ipynb", savedNotebookException(t))
	h.settleChain()
	v := d.rNotebook
	if v == nil || !v.selected() || v.output.showPlot || !strings.Contains(v.output.result, "1. summary(petal_width)") {
		t.Fatal("the saved exception did not open with its cell")
	}
	if err := window.Screenshot(filepath.Join(dir, "science-notebook-error-dark-zh-Hans.png")); err != nil {
		t.Fatal(err)
	}
	v.editor.SetText(notebookFixedSummary)
	if !a.flushNotebook(p, d, v) {
		t.Fatal("the source change was not accepted")
	}
	h.redraw()
	if p.science.client != nil || !h.showsWrapped(h.shared("desktop.science.cell.stale")) {
		t.Fatal("editing a cell ran code or failed to distinguish the old output")
	}
	if err := window.Screenshot(filepath.Join(dir, "science-notebook-stale-dark-zh-Hans.png")); err != nil {
		t.Fatal(err)
	}
}
