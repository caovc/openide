//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
	"github.com/caovc/openide/integrations/sascode"
)

func TestVisualScienceSASTask(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, variant := range []struct{ theme, lang string }{{"light", "zh-Hans"}, {"dark", "en"}} {
		t.Run(variant.theme+"-"+variant.lang, func(t *testing.T) {
			h, w := scienceHarness(t, variant.theme, variant.lang)
			a, p := h.app, h.app.project
			seedSASTasks(&p.science)
			a.openToolWindow(itemSciencePackages)
			a.invalidator.Invalidate()
			h.settleChain()
			capture := func(name string) {
				t.Helper()
				h.frames()
				if err := w.Screenshot(filepath.Join(dir, "sas-tasks-"+name+"-"+variant.theme+"-"+variant.lang+".png")); err != nil {
					t.Fatal(err)
				}
			}
			capture("catalog")
			a.openSASTask(p, "WORK.SALES", "query")
			d := p.science.sasTaskView.task
			d.spec.Aggregate, d.spec.Measure, d.spec.Group, d.spec.Target = "sum", 2, 1, "WORK.REPORT"
			d.spec.Sort = []sascode.SortKey{{Column: 0, Descending: true}}
			d.spec.Filters = []sascode.Filter{{Column: 3, Op: "gt", Value: "10"}}
			a.invalidator.Invalidate()
			h.settleChain()
			if d.preview.source == "" || p.science.client != nil {
				t.Fatal("expected a preview with no SAS process")
			}
			capture("query")
			d.labels[0] = "store  ·  International retail store identifier (门店编号)"
			d.spec.Filters = append(d.spec.Filters, sascode.Filter{Column: 1, Op: "contains", Value: "European flagship stores"})
			if err := h.driver.Resize(minWindowWidth, minWindowHeight); err != nil {
				t.Fatal(err)
			}
			h.settleChain()
			capture("query-narrow")
			req, ok := d.beginValidation(d.preview.source)
			if !ok {
				t.Fatal("valid query should allow validation before output confirmation")
			}
			a.receiveScience(p, req, datasession.Response{
				Log: "ERROR: Column units could not be found in the table/view identified with the correlation name A.\nNOTE: PROC SQL set option NOEXEC.",
			}, nil)
			h.redraw()
			h.settleChain()
			if d.validation == nil || d.validation.tab != 1 || !d.validation.failed || d.confirmed || p.science.client != nil {
				t.Fatal("validation error did not preserve the unconfirmed query")
			}
			capture("validation")
		})
	}
}
