//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
	"github.com/vivaui/viva/app"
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
			h.clickNamed(h.format("desktop.science.plotPosition", map[string]string{"current": "1", "total": "3"}))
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
