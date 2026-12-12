//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
	"github.com/caovc/openide/integrations/sasflow"
)

func TestVisualSASFlow(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, variant := range []struct{ theme, lang string }{{"dark", "en"}, {"light", "zh-Hans"}} {
		t.Run(variant.theme+"-"+variant.lang, func(t *testing.T) {
			h, w := scienceHarness(t, variant.theme, variant.lang)
			a, p := h.app, h.app.project
			p.science.provider = &integrations.SAS
			titles := []string{"Load sample data", "Sort by age", "Summarize height", "Plot the distribution"}
			if variant.lang == "zh-Hans" {
				titles = []string{"读取样本数据", "按年龄排序", "汇总身高", "绘制分布图"}
			}
			programs := []string{
				"data work.students;\n   set sashelp.class;\nrun;",
				"proc sort data=work.students;\n   by age;\nrun;",
				"proc means data=work.students;\n   class age;\n   var height;\nrun;",
				"proc sgplot data=work.students;\n   histogram height;\nrun;",
			}
			openAgentContextFile(t, h, "students.sas", strings.Join(programs, "\n\n"))
			for i, code := range programs {
				a.addSASFlowStep(p, titles[i], code)
			}
			v := &p.science.sasFlowView
			v.name, v.dirty = "students.flow.json", false
			v.run.Begin(len(programs), 0, 2, "one")
			v.run.Finish("one", true, "two")
			v.run.Finish("two", true, "")
			v.selectStep(2)
			a.invalidator.Invalidate()
			h.settleChain()
			if v.run.Status(0) != sasflow.Completed || p.science.client != nil {
				t.Fatal("unexpected flow session")
			}
			capture := func(name string) {
				t.Helper()
				h.frames()
				if err := w.Screenshot(filepath.Join(dir, "sas-flow-"+name+"-"+variant.theme+"-"+variant.lang+".png")); err != nil {
					t.Fatal(err)
				}
			}
			capture("diagram")
			h.clickNamed(h.shared("desktop.sasFlow.list"))
			h.settleChain()
			capture("steps")
			h.clickNamed(h.shared("desktop.sasFlow.diagram"))
			v.run.Begin(len(programs), 2, 4, "third")
			v.client, v.trustRevision = &datasession.Client{}, p.trust.revision
			p.science.client = v.client
			a.receiveScience(p, datasession.Request{Op: "execute", FlowStep: "third", Code: programs[2]},
				datasession.Response{Log: "ERROR: The variable HEIGHT was not found."}, nil)
			p.science.client = nil
			a.invalidator.Invalidate()
			h.settleChain()
			capture("failure")
			p.scienceLayout.expanded = itemScienceHelp
			a.invalidator.Invalidate()
			h.settleChain()
			if !v.wide || v.preview.source != programs[2] || v.run.Status(3) != sasflow.Skipped {
				t.Fatal("the expanded flow did not show the failed program and its skipped successor")
			}
			capture("expanded")
			h.clickLabeled(h.shared("desktop.sasFlow.edit"))
			h.settleChain()
			if v.editor == nil || v.editor.name != titles[2] {
				t.Fatal("selected step editor did not open")
			}
			capture("edit")
		})
	}
}
