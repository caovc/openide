//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVisualScienceObjectsEnvironment(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" || os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR and OPENIDE_TEST_R=1")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	h, window := scienceHarness(t, "light", "zh-Hans")
	prepareScienceObjectsEnvironment(t, h)
	h.redraw()
	h.settleChain()
	if err := window.Screenshot(filepath.Join(dir, "science-objects-environment-zh-Hans.png")); err != nil {
		t.Fatal(err)
	}
}
