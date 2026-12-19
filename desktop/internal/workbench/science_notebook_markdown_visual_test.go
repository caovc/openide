//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVisualScienceNotebookMarkdown(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, setting := range []struct {
		theme, lang string
		scale       float64
	}{{"light", "zh-Hans", 1.5}, {"dark", "en", 1}} {
		t.Run(setting.lang, func(t *testing.T) {
			h, w := scienceHarnessAtScale(t, setting.theme, setting.lang, setting.scale)
			a, p := h.app, h.app.project
			a.settings.DisableAutoSave = true
			source := "# Fuel economy\n\nCompare **32 cars** in `mtcars` by transmission.\n\n| Gearbox | MPG |\n|:---|---:|\n| Automatic | 17.1 |\n| Manual | 24.4 |\n\n```r\naggregate(mpg ~ am, mtcars, mean)\n```"
			_, d := openSyncDocumentText(t, h, p.root, "analysis.ipynb", markdownNotebook(t, source))
			h.settleChain()
			h.clickLabeled(h.shared("desktop.science.notebook.preview"))
			awaitMarkdownPage(t, h, d.rNotebook, "Fuel economy")
			for _, mode := range []string{"wide", "narrow"} {
				if mode == "narrow" {
					if err := w.Resize(900, 600); err != nil {
						t.Fatal(err)
					}
				}
				h.settleChain()
				if !h.controlNamed(h.shared("desktop.science.notebook.hidePreview")) {
					t.Fatal("preview toggle is inaccessible")
				}
				if err := w.Screenshot(filepath.Join(dir, "science-notebook-markdown-"+setting.lang+"-"+mode+".png")); err != nil {
					t.Fatal(err)
				}
			}
			h.clickLabeled(h.shared("desktop.science.notebook.hidePreview"))
			h.settleChain()
			if d.rNotebook.markdown.enabled || d.dirty() {
				t.Fatal("preview editing side effects")
			}
		})
	}
}
