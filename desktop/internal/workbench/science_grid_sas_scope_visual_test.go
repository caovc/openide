//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func TestVisualScienceGridSASExportScope(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, variant := range []struct {
		theme, lang string
		scale       float64
	}{
		{"light", "zh-Hans", 1.5},
		{"dark", "en", 1},
	} {
		t.Run(variant.lang, func(t *testing.T) {
			h, w := scienceHarnessAtScale(t, variant.theme, variant.lang, variant.scale)
			g := gridSASSelectedAlfred(t, h)
			a, p := h.app, h.app.project
			a.openSASTask(p, gridSASDemo, "export")
			h.redraw()
			h.settleChain()
			chooseGridSASExportPath(t, h, "C:\\reports\\all-students.csv")
			for _, width := range []int{1280, minWindowWidth} {
				if err := h.driver.Resize(width, minWindowHeight); err != nil {
					t.Fatal(err)
				}
				h.settleChain()
				h.frames()
				if err := w.Screenshot(filepath.Join(dir, "science-grid-sas-export-"+variant.lang+"-"+strconv.Itoa(width)+".png")); err != nil {
					t.Fatal(err)
				}
				for _, id := range []string{"desktop.sasTasks.file", "desktop.sasTasks.browse", "desktop.sasTasks.confirm", "ui.cancel", "workbench.run"} {
					hit := h.pageHit(h.shared(id))
					if b := hit.Bounds; b.X < 0 || b.Y < 0 || b.Right() > float32(width) || b.Bottom() > minWindowHeight || b.Width < 12 || b.Height < 12 {
						t.Fatalf("unreachable %s at %d: %+v", id, width, b)
					}
				}
				if !h.showsWrapped(h.shared("desktop.sasTasks.exportScope")) || !g.selected.Has(0) || p.science.client != nil {
					t.Fatal("scope hidden or grid changed while resizing")
				}
			}
			h.sendNamed(h.shared("ui.cancel"))
			h.settleChain()
		})
	}
}
