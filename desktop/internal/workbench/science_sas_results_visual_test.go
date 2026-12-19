//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
)

func TestVisualSASResults(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, v := range []struct{ theme, lang string }{{"dark", "zh-Hans"}, {"light", "en"}} {
		t.Run(v.theme, func(t *testing.T) {
			h, w := scienceHarness(t, v.theme, v.lang)
			a, p := h.app, h.app.project
			const program = "data work.class;\n    set sashelp.class;\nrun;\n\nproc means data=work.class;\n    var height weight;\nrun;"
			openAgentContextFile(t, h, "summary.sas", program)
			a.switchScienceProfile(p, &integrations.SAS)
			seedSASLibrary(&p.science)
			a.receiveScience(p, datasession.Request{Op: "execute", Code: program}, datasession.Response{
				OK: true, Log: "NOTE: There were 19 observations read from the data set SASHELP.CLASS.\nNOTE: The data set WORK.CLASS has 19 observations and 5 variables.\nNOTE: PROCEDURE MEANS used 0.01 seconds.\n",
				Output: "The MEANS Procedure\n\nVariable     N      Mean     Std Dev\n------------------------------------\nHeight      19    62.337       5.127\nWeight      19   100.026      22.774\n------------------------------------",
			}, nil)
			a.openToolWindow(itemScienceLog)
			a.invalidator.Invalidate()
			h.settleChain()
			h.frames()
			if p.science.sasResults.diagnostics.counts[3] != 3 {
				t.Fatal("missing SAS notes")
			}
			if err := w.Screenshot(filepath.Join(dir, "openide-sas-"+v.theme+".png")); err != nil {
				t.Fatal(err)
			}
			if err := h.driver.Resize(minWindowWidth, minWindowHeight); err != nil {
				t.Fatal(err)
			}
			h.settleChain()
			h.frames()
			if err := w.Screenshot(filepath.Join(dir, "openide-sas-narrow-"+v.theme+".png")); err != nil {
				t.Fatal(err)
			}
			// Truncation and a stale jump can be visible simultaneously.
			// Exercise both surfaces with dev identity validation enabled.
			p.science.sasResults.staleJump = true
			p.science.sasResults.logOmitted = true
			for _, item := range []string{itemScienceLog, itemScienceViewer} {
				a.openToolWindow(item)
				a.invalidator.Invalidate()
				h.settleChain()
				h.frames()
				if !p.science.sasResults.staleJump || !p.science.sasResults.logOmitted {
					t.Fatal("lost stale or truncation notice while switching SAS output views")
				}
				if err := w.Screenshot(filepath.Join(dir, "openide-sas-notices-"+item+"-"+v.theme+".png")); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
