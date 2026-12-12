//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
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
				s.schema = append(s.schema,
					datasession.Column{Name: "Share", Type: "numeric", Length: 8, Format: "PERCENT8.2"},
					datasession.Column{Name: "Total", Type: "numeric", Length: 8, Format: "DOLLAR12.2"},
					datasession.Column{Name: "Enroll", Type: "numeric", Length: 8, Format: "DATE9."})
				s.objects[0].Columns = len(s.schema)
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
