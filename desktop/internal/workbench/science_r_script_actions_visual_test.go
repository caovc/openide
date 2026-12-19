//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVisualScienceRScriptNarrowEditor(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR to capture the script editor")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	h, window := scienceHarness(t, "dark", "zh-Hans")
	narrowRScriptMenu(t, h)
	if err := window.Screenshot(filepath.Join(dir, "science-script-narrow-dark-zh-Hans.png")); err != nil {
		t.Fatal(err)
	}
}
