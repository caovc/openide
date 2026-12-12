//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/caovc/openide/integrations/sascode"
)

func TestVisualScienceSASTaskAdvancedQuery(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, v := range []struct{ theme, lang string }{{"light", "zh-Hans"}, {"dark", "en"}} {
		t.Run(v.theme+"-"+v.lang, func(t *testing.T) {
			h, w := scienceHarness(t, v.theme, v.lang)
			a, p := h.app, h.app.project
			s := &p.science
			seedSASTasks(s)
			a.openSASTask(p, "WORK.SALES", "query")
			d := s.sasTaskView.task
			seedSASQueryPartner(s, d)
			d.labels[0] = "store  ·  International retail store identifier (门店编号)"
			d.spec.Join.Additional = []sascode.JoinKey{{Left: 3, Right: 2}}
			d.spec.Columns = []int{1, 2, 6}
			d.spec.Aliases = []string{"store_id", "sales", "store_city"}
			d.spec.Sort = []sascode.SortKey{{Column: 2, Descending: true}}
			d.spec.Filters = []sascode.Filter{{Column: 2, Op: "gt", Value: "1000"}}
			d.spec.Target, d.spec.InputRows, d.spec.OutputRows = "WORK.REPORT", "5000", "100"
			h.redraw()
			capture := func(view string) {
				t.Helper()
				h.settleChain()
				h.frames()
				name := "sas-tasks-advanced-" + view + "-" + v.theme + "-" + v.lang + ".png"
				if err := w.Screenshot(filepath.Join(dir, name)); err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(d.preview.source, "inobs=5000 outobs=100") || !strings.Contains(d.preview.source, "and a.'units'n = b.'units'n") || d.confirmed || s.client != nil {
					t.Fatalf("unexpected query in %s: %s", name, d.preview.source)
				}
			}
			capture("join")
			if err := h.driver.Resize(680, 520); err != nil {
				t.Fatal(err)
			}
			capture("narrow")
			if !h.showsWrapped(h.shared("desktop.sasTasks.confirm")) {
				t.Fatal("write confirmation is clipped in the narrow dialog")
			}
			scrollSASQueryToLimits(h)
			capture("limits")
			operator := h.popupHit(h.shared("desktop.scienceQuery.operator"))
			operand := h.popupHit(h.shared("desktop.scienceQuery.value"))
			if operand.Y < operator.Bottom() || operand.Width < operator.Width {
				t.Fatalf("filter value did not move to its own row: %v %v", operator, operand)
			}
			left := h.hitLabeled(h.shared("desktop.sasQueryAdvanced.inputRows"))
			right := h.hitLabeled(h.shared("desktop.sasQueryAdvanced.outputRows"))
			if left.Width < 80 || right.Width < 80 || left.Right() >= right.X || right.Bottom() >= h.hitLabeled(h.shared("ui.cancel")).Y {
				t.Fatalf("row limits clipped or overlapping at 680 pixels: %v %v", left, right)
			}
		})
	}
}
