//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
)

func TestVisualScienceConsole(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []struct{ theme, lang string }{{"light", "en"}, {"dark", "zh-Hans"}, {"light", "zh-Hans"}} {
		t.Run(mode.theme+"-"+mode.lang, func(t *testing.T) {
			h, window := scienceHarness(t, mode.theme, mode.lang)
			s := &h.app.project.science
			h.app.echoScienceCode(h.app.project, "flowers <- iris", "")
			h.app.echoScienceCode(h.app.project, "mean(flowers$Sepal.Length)", "")
			scienceAppend(&s.console, "[1] 5.843333", "")
			h.app.echoScienceCode(h.app.project, "nrow(flowers)", "")
			scienceAppend(&s.console, "[1] 150", "")
			for _, command := range []string{"flowers <- iris", "summary(flowers)", "mean(flowers$Sepal.Length)", "nrow(flowers)"} {
				s.panels.remember(command)
			}
			s.objects = []datasession.Object{{Name: "flowers", Type: "data.frame", Summary: "150 × 5", Table: true, Rows: 150, Columns: 5}}
			s.tables.recent = &scienceTableTab{page: &datasession.Table{Name: "flowers", Columns: []datasession.Column{
				{Name: "Sepal.Length", Type: "numeric"}, {Name: "Sepal.Width", Type: "numeric"}, {Name: "Petal.Length", Type: "numeric"}, {Name: "Petal.Width", Type: "numeric"}, {Name: "Species", Type: "factor"},
			}}}
			h.app.openToolWindow(itemScience)
			h.settleChain()
			h.clickLabeled(h.shared("desktop.science.panels.input"))
			shot := func(name string) {
				h.settleChain()
				if err := window.Screenshot(filepath.Join(dir, "science-console-"+name+"-"+mode.theme+"-"+mode.lang+".png")); err != nil {
					t.Fatal(err)
				}
			}
			shot("prompt")
			h.typeText("mean(c(1,")
			h.key(gfx.KeyEnter)
			h.typeText("2,")
			h.key(gfx.KeyEnter)
			if s.client != nil || s.panels.prompt.Text() != "mean(c(1,\n  2,\n  " {
				t.Fatalf("expected a continued draft, got %q", s.panels.prompt.Text())
			}
			shot("continuation")
			s.panels.prompt.SetText("")
			h.redraw()
			h.typeText(`if (nrow(flowers) > 0) {
  subset(flowers, Species == "setosa" & Sepal.Length > 5.2)
}`)
			shot("input")
			s.panels.prompt.SetText("")
			h.redraw()
			s.consoleIndex.Packages = []integrations.ConsolePackage{{
				Name: "stats", Attached: true, Exports: []string{"predict", "predict.glm", "predict.lm", "printCoefmat", "profile", "proj", "promax"},
			}}
			h.typeText("stats::pr")
			h.popupHit("predict.lm")
			shot("namespace")
			h.key(gfx.KeyEscape)
			s.panels.prompt.SetText("")
			h.redraw()
			h.typeText("mean(flowers$")
			h.key(gfx.KeyDown)
			h.popupHit("Sepal.Width")
			shot("columns")
			h.key(gfx.KeyEscape)
			scienceConsoleChord(t, h, gfx.ModifierControl, 'r')
			h.typeText("flowers")
			h.popupHit("summary(flowers)")
			shot("history")
			h.key(gfx.KeyEscape)
			s.panels.prompt.SetText("")
			const bad = "mean(c(1,\n  2)))"
			s.panels.remember(bad)
			h.app.echoScienceCode(h.app.project, bad, "")
			h.app.receiveScience(h.app.project, datasession.Request{Op: "execute", Code: bad}, datasession.Response{
				Error: "<text>:2:6: unexpected ')'\n1: mean(c(1,\n2:   2)))\n        ^",
			}, nil)
			h.redraw()
			h.hitLabeled(h.shared("desktop.science.console.recover"))
			shot("recover")
			h.clickLabeled(h.shared("desktop.science.console.recover"))
			shot("recovered")
		})
	}
}
