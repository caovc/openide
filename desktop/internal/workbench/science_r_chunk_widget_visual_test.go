//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVisualScienceRChunkWidget(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" || os.Getenv("OPENIDE_TEST_R") != "1" || os.Getenv("OPENIDE_TEST_ARK_ADAPTER") == "" {
		t.Skip("requires Ark, R, DT and LITHE_VISUAL_OUTPUT_DIR")
	}
	h, window := scienceHarness(t, "dark", "zh-Hans")
	exerciseChunkWidget(t, h, "results.Rmd", func() {
		if err := window.Screenshot(filepath.Join(dir, "science-chunk-widget-zh-Hans.png")); err != nil {
			t.Fatal(err)
		}
	})
}
