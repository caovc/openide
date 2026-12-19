//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVisualScienceROutline(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR to capture the document outline")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []struct{ theme, lang, ext string }{{"light", "en", ".qmd"}, {"dark", "zh-Hans", ".Rmd"}} {
		t.Run(mode.theme, func(t *testing.T) {
			h, window := scienceHarness(t, mode.theme, mode.lang)
			p, d := openSyncDocumentText(t, h, h.app.project.root, "iris"+mode.ext, scienceROutlineReport)
			at := strings.Index(scienceROutlineReport, "hist(measure)")
			d.view.SetSelection(at, at)
			showStructure(t, h, d)
			h.settleChain()
			if s := &h.app.editor.outline; s.selected != 4 || s.total != 9 || p.science.client != nil || d.dirty() {
				t.Fatalf("the report outline did not follow the plot: %q", outlineNames(s))
			}
			if err := window.Screenshot(filepath.Join(dir, "science-r-outline-"+mode.theme+"-"+mode.lang+".png")); err != nil {
				t.Fatal(err)
			}
		})
	}
}
