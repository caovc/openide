//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVisualScienceSASLibrary(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, theme := range []string{"dark", "light"} {
		for _, lang := range []string{"en", "zh-Hans"} {
			t.Run(theme+"-"+lang, func(t *testing.T) {
				h, window := scienceHarness(t, theme, lang)
				s := &h.app.project.science
				seedSASLibrary(s)
				v := &s.sasLibraryView
				v.expandedTable = "WORK.CLASS"
				v.selected = sasLibraryPath{library: "WORK", table: "WORK.CLASS", field: "Height"}
				h.app.openToolWindow(itemScienceVariables)
				h.app.invalidator.Invalidate()
				h.settleChain()
				if v.index < 0 || !h.shows("5.1") {
					t.Fatal("SAS field properties are not visible")
				}
				if err := window.Screenshot(filepath.Join(dir, "science-sas-library-"+theme+"-"+lang+".png")); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}
