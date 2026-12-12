//go:build vivahead && lithevisual

package workbench

import (
	"image"
	"os"
	"path/filepath"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
)

// Assert the rendered glyphs, including their enabled and hover states.
// A generic icon button can otherwise silently override the intended tint.
func TestVisualScienceActionColors(t *testing.T) {
	for _, theme := range []string{"light", "dark"} {
		t.Run(theme, func(t *testing.T) {
			h, window := scienceHarness(t, theme, "zh-Hans")
			a, p := h.app, h.app.project
			s := &p.science
			s.provider = &integrations.R
			s.client = datasession.New(p.ctx, s.provider, p.root)
			s.panels.prompt.SetText("mean(iris$Sepal.Length)")
			a.openToolWindow(itemScience)
			h.redraw()
			restart, stop := h.shared("desktop.science.restart"), h.shared("desktop.science.stop")
			run, interrupt := h.shared("workbench.run"), h.shared("desktop.science.interrupt")
			check := func(label string, disabled bool, color string) {
				t.Helper()
				hit := h.pageHit(label)
				if hit.Disabled != disabled {
					t.Fatalf("%s disabled=%v", label, hit.Disabled)
				}
				frame, err := window.Image()
				if err != nil {
					t.Fatal(err)
				}
				tints := actionIconColors(frame, hit.Bounds)
				if disabled && len(tints) > 0 || !disabled && tints[color] == 0 {
					t.Fatalf("%s expected %q, rendered %v", label, color, tints)
				}
			}
			check(stop, false, "red")
			check(restart, false, "blue")
			check(run, false, "green")
			pt := center(h.pageHit(stop).Bounds)
			if err := h.driver.Move(pt.X, pt.Y); err != nil {
				t.Fatal(err)
			}
			check(stop, false, "red")
			if out := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); out != "" {
				if err := os.MkdirAll(out, 0755); err != nil {
					t.Fatal(err)
				}
				if err := window.Screenshot(filepath.Join(out, "science-actions-"+theme+".png")); err != nil {
					t.Fatal(err)
				}
			}
			s.busy, s.interrupt = true, &datasession.Interrupt{}
			h.redraw()
			check(interrupt, false, "amber")
			check(stop, false, "red")
			check(restart, true, "")
			check(run, true, "")
			s.busy, s.interrupt = false, nil
			a.closeScience(p)
		})
	}
}

// Viva's headless session uses a 2x backing store. Permit antialiasing and
// theme variation, but reject a neutral glyph or a different action color.
func actionIconColors(frame *image.RGBA, box gfx.Rect) map[string]int {
	counts := make(map[string]int)
	for y := int(box.Y * 2); y < int((box.Y+box.Height)*2); y++ {
		for x := int(box.X * 2); x < int(box.Right()*2); x++ {
			c := frame.RGBAAt(x, y)
			r, g, b := int(c.R), int(c.G), int(c.B)
			switch {
			case r > g+32 && g > b+36:
				counts["amber"]++
			case r > max(g, b)+36:
				counts["red"]++
			case g > max(r, b)+36:
				counts["green"]++
			case b > max(r, g)+36:
				counts["blue"]++
			}
		}
	}
	return counts
}
