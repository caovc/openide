//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/caovc/openide/desktop/internal/pluginservice"
	"github.com/caovc/openide/integrations"
)

func TestVisualScienceDebugRResultTypes(t *testing.T) {
	for _, tc := range []struct{ theme, language string }{{"light", "en-US"}, {"dark", "zh-Hans"}} {
		t.Run(tc.language, func(t *testing.T) {
			h, window := scienceHarnessAtScale(t, tc.theme, tc.language, 1)
			a, p := h.app, h.app.project
			d := &p.debug
			s := &debugSession{id: "result-types", ctx: p.ctx, generation: d.generation, adapterID: integrations.R.DebugAdapterID}
			a.post(func(a *App) {
				d.loaded = true
				d.adapters = []debugAdapter{{Declaration: pluginservice.DebugAdapterDeclaration{AdapterID: s.adapterID, DisplayName: "R", Requests: []string{"launch"}}}}
				a.openToolWindow(itemDebug)
				d.addSession(s)
				debugLocalFixture(d)
				d.section = debugSectionThreads
				d.vars.scopes = d.vars.scopes[:1]
				scope := d.vars.scopes[0]
				scope.expanded = true
				scope.container.nodes = []*debugVarNode{
					{depth: 1, parentRef: 5, name: "patients", typeName: "<data.frame>", value: "<data.frame>", ref: 8},
					{depth: 1, parentRef: 5, name: "model", typeName: "<list>", value: "<list>", ref: 9},
					{depth: 1, parentRef: 5, name: "active", typeName: "<active binding>", value: "<active binding>"},
					{depth: 1, parentRef: 5, name: "centre", typeName: "<character>", value: `"Seattle"`},
					{depth: 1, parentRef: 5, name: "start", typeName: "<Date>", value: "<Date>"},
				}
				d.watch.entries = []*debugWatchEntry{{expression: "mean(age)", typeName: "<double>", value: "42.5"}}
				d.watch.evaluated = &debugWatchEntry{expression: "is.numeric(age)", typeName: "<logical>", value: "TRUE"}
			})
			t.Cleanup(func() { d.removeSession(s) })
			h.settleChain()
			h.pageHit("patients = <data.frame>")
			h.pageHit("mean(age)")
			h.pageHit("is.numeric(age)")
			names := map[string]float32{}
			for _, tx := range h.driver.Snapshot().Texts {
				switch tx.Value {
				case "patients", "model", "active", "centre", "start":
					names[tx.Value] = tx.Bounds.X
				}
			}
			if len(names) != len(d.vars.scopes[0].container.nodes) {
				t.Fatalf("missing locals: %v", names)
			}
			for _, left := range names {
				if left != names["patients"] {
					t.Fatalf("same-depth objects are not aligned: %v", names)
				}
			}
			if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
				if err := os.MkdirAll(dir, 0755); err != nil {
					t.Fatal(err)
				}
				if err := window.Screenshot(filepath.Join(dir, "openide-r-debug-types-"+tc.language+".png")); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
