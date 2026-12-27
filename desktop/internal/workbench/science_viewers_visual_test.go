//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
)

func TestVisualScienceViewers(t *testing.T) {
	out := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if out == "" || os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR and OPENIDE_TEST_R=1")
	}
	if err := os.MkdirAll(out, 0755); err != nil {
		t.Fatal(err)
	}
	for _, v := range []struct{ theme, language string }{{"light", "en"}, {"dark", "zh-Hans"}} {
		t.Run(v.theme, func(t *testing.T) {
			h, window := scienceHarness(t, v.theme, v.language)
			a, p := h.app, h.app.project
			defer a.closeScience(p)
			shot := func(name string) {
				t.Helper()
				h.settleChain()
				if err := window.Screenshot(filepath.Join(out, "science-viewers-"+name+"-"+v.theme+".png")); err != nil {
					t.Fatal(err)
				}
			}
			const script = `data <- airquality
par(mar = c(4.2, 4, 1.2, 1), bty = "l", las = 1)
plot(data$Temp, data$Ozone, col = "#1678BE", pch = 19)
plot(data$Wind, data$Ozone, col = "#008D78", pch = 19)
with(data, plot(Temp, Wind, pch = 19, col = "#5869BD",
                xlab = "Temperature (°F)", ylab = "Wind speed (mph)"))
`
			d := openAgentContextFile(t, h, "analysis.R", script)
			a.runScience(p, d, true)
			h.settleChain()
			if len(p.science.plotPaths) < 3 || p.science.plotCanvas == nil || p.science.plotCanvas.state != canvasReady {
				t.Fatalf("plots missing %s", p.science.console)
			}
			shot("plot")
			h.clickLabeled(h.shared("desktop.science.viewer.savePlot"))
			shot("formats")
			if err := h.driver.QueueSaveFile("", app.ErrCanceled); err != nil {
				t.Fatal(err)
			}
			h.clickNamed(h.shared("desktop.science.viewer.jpeg"))
			h.settleChain()
			h.clickLabeled(h.shared("desktop.science.viewer.plotHistory"))
			shot("history")
			h.clickNamed(h.shared("desktop.science.viewer.gallery"))
			h.settleChain()
			gallery := &p.science.gallery
			if !gallery.open || len(gallery.thumbs) != 3 {
				t.Fatalf("gallery open = %v, thumbnails = %d", gallery.open, len(gallery.thumbs))
			}
			for _, b := range gallery.thumbs {
				if len(b.Pix) == 0 {
					t.Fatal("could not load R thumbnail")
				}
			}
			if err := h.driver.Move(600, 300); err != nil {
				t.Fatal(err)
			}
			shot("gallery")
			// The history occupies the right pane, not the whole window.
			// With three plots in a 420pt pane, the oldest goes below the
			// newest, not outside the horizontal clipping boundary.
			rect := func(n string) gfx.Rect {
				return h.hitLabeled(h.format("desktop.science.plotPosition", map[string]string{"current": n, "total": "3"}))
			}
			top, next, oldest := rect("3"), rect("2"), rect("1")
			if top.Width < 128 || next.Width != top.Width || oldest.Width != top.Width || next.X <= top.X || oldest.X != top.X || oldest.Y <= top.Y {
				t.Fatalf("clipped gallery: newest=%v middle=%v oldest=%v", top, next, oldest)
			}
			h.clickLabeled(h.format("desktop.science.plotPosition", map[string]string{"current": "1", "total": "3"}))
			h.settleChain()
			if gallery.open || p.science.plotIndex != 0 {
				t.Fatal("gallery did not reveal the first plot")
			}
			a.layout.right = shellPanelMin
			a.invalidator.Invalidate()
			h.settleChain()
			h.clickLabeled(h.shared("desktop.science.viewer.more"))
			shot("narrow")
			h.clickNamed(h.shared("desktop.science.viewer.fit"))
			a.layout.right = shellRightDefault
			for _, code := range []string{"DT::datatable(data)", "DT::datatable(head(data))"} {
				a.sendScience(p, datasession.Request{Op: "execute", Code: code})
				h.settleChain()
			}
			if len(p.science.widgetPaths) != 2 {
				t.Fatalf("widgets missing %s", p.science.console)
			}
			h.clickLabeled(h.shared("desktop.science.viewer.widgetHistory"))
			shot("widgets")
		})
	}
}
