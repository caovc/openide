//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/vivaui/viva/ui"
)

func TestVisualScienceNotebook(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, setting := range []struct {
		theme, language string
		scale           float64
	}{{"light", "zh-Hans", 1.5}, {"dark", "en", 1}} {
		t.Run(setting.language, func(t *testing.T) {
			h, w := scienceHarnessAtScale(t, setting.theme, setting.language, setting.scale)
			a, p := h.app, h.app.project
			a.settings.DisableAutoSave = true
			_, d := openSyncDocumentText(t, h, p.root, "experiment.ipynb", notebookExample)
			h.settleChain()
			v := d.rNotebook
			if v == nil || !v.selected() {
				t.Fatal("notebook not open")
			}
			h.clickLabeled("4 · " + h.shared("desktop.science.notebook.code"))
			h.settleChain()
			capture := func(mode string) {
				t.Helper()
				if err := w.Screenshot(filepath.Join(dir, "science-notebook-"+mode+"-"+setting.language+".png")); err != nil {
					t.Fatal(err)
				}
			}
			if v.index != 3 || v.colors == nil || len(v.colors.tokens) == 0 || d.dirty() {
				t.Fatalf("cell source is not highlighted or passive: index=%d, colors=%v, modified=%v", v.index, v.colors != nil, d.dirty())
			}
			capture("editor")
			h.clickLabeled(h.shared("desktop.science.notebook.actions"))
			h.popupHit(h.shared("desktop.science.notebook.source"))
			capture("menu")
			h.clickLabeled(h.shared("desktop.science.notebook.source"))
			h.settleChain()
			if !v.source || d.dirty() {
				t.Fatal("failed to switch to JSON")
			}
			h.clickLabeled(h.shared("desktop.science.notebook.open"))
			h.settleChain()
			if v.source || v.index != 3 {
				t.Fatal("did not return to selected cell")
			}
			if err := w.Resize(900, 600); err != nil {
				t.Fatal(err)
			}
			h.settleChain()
			for _, label := range []string{"desktop.science.notebook.actions", "desktop.science.notebook.addCode", "desktop.science.notebook.run"} {
				if !h.controlNamed(h.shared(label)) {
					t.Fatalf("missing action %s on small window", label)
				}
			}
			capture("compact")
			h.clickLabeled(h.shared("desktop.science.notebook.addCode"))
			h.settleChain()
			if v.index != 4 || len(v.book.Cells) != 5 {
				t.Fatal("toolbar insert did not select the new cell")
			}
			h.typeText("sample(iris)")
			h.settleChain()
			if v.editor.Text() != "sample(iris)" || v.book.Cells[4].Source != "sample(iris)" {
				t.Fatalf("keystrokes did not reach the cell: %q", v.editor.Text())
			}
			scienceConsoleChord(t, h, ui.Primary, 'z')
			if v.book.Cells[4].Source != "" {
				t.Fatalf("native undo did not clear the typed source, got %q", v.book.Cells[4].Source)
			}
		})
	}
}
