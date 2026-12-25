//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVisualScienceNotebookWidget(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" || os.Getenv("OPENIDE_TEST_R") != "1" || os.Getenv("OPENIDE_TEST_ARK_ADAPTER") == "" {
		t.Skip("requires LITHE_VISUAL_OUTPUT_DIR, Ark, R and DT")
	}
	for _, tc := range []struct{ theme, lang string }{{"dark", "zh-Hans"}, {"light", "en"}} {
		t.Run(tc.theme, func(t *testing.T) {
			h, window := scienceHarness(t, tc.theme, tc.lang)
			runNotebookTables(t, h)
			if err := window.Screenshot(filepath.Join(dir, "science-notebook-widget-"+tc.lang+".png")); err != nil {
				t.Fatal(err)
			}
		})
	}
}
