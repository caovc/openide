//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVisualScienceRprojIndent(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR for R project settings")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		theme, lang, width string
	}{{"light", "en", "2"}, {"dark", "zh-Hans", "0"}} {
		h, window := scienceHarness(t, tc.theme, tc.lang)
		a, p := h.app, h.app.project
		name := setRprojFixture(t, p.root, "Version: 1.0\nEncoding: UTF-8\nUseSpacesForTab: Yes\nNumSpacesForTab: "+tc.width+"\nRestoreWorkspace: No\n")
		d := openAgentContextFile(t, h, "summary.R", "describe <- function(values) {\n  summary(values)\n}\n")
		a.selectScienceTool(p, itemScienceVariables)
		a.refreshIndexingForChangedFiles(p, []string{name})
		h.settleChain()
		h.redraw()
		h.clickLabeled(h.shared("desktop.science.rproj.open"))
		h.await("R project details", func() bool {
			return p.rproj.open && p.rproj.ready && !p.rproj.loading && p.rproj.report.File == name
		})
		h.redraw()
		if n, spaces := d.view.IndentSettings(); !spaces || tc.width == "2" && n != 2 || tc.width == "0" && n != 4 {
			t.Fatalf("editor does not match its project summary: %d spaces %v", n, spaces)
		}
		if err := window.Screenshot(filepath.Join(dir, "science-rproj-"+tc.theme+"-"+tc.lang+".png")); err != nil {
			t.Fatal(err)
		}
	}
}
