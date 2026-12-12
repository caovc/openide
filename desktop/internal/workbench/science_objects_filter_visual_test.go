//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVisualScienceObjectsFilter(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	h, window := scienceHarness(t, "light", "zh-Hans")
	s := &h.app.project.science
	s.objects = scienceFilterObjects()
	h.app.openToolWindow(itemScienceVariables)
	h.redraw()
	h.settleChain()
	for _, key := range []string{"desktop.science.objects.filter.button", "desktop.science.objects.filter.tables", "desktop.science.objects.filter.models"} {
		h.clickNamed(h.shared(key))
		h.settleChain()
	}
	if v := &s.panels.objects; !v.filterOpen || v.matches != 2 {
		t.Fatalf("expected two matching types with the menu open, got %d matches", v.matches)
	}
	if err := window.Screenshot(filepath.Join(dir, "science-objects-filter-light-zh-Hans.png")); err != nil {
		t.Fatal(err)
	}
}
