package workbench

import (
	"reflect"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
)

func TestDebugRResultTypesReuseVariableIcons(t *testing.T) {
	for _, dark := range []bool{false, true} {
		a := &App{}
		if dark {
			a.theme, a.colors = darkLook()
		} else {
			a.theme, a.colors = lightLook()
		}
		for _, tc := range []struct {
			kind, value, label string
			object             datasession.Object
		}{
			{"<list>", "<list>", "", datasession.Object{Type: "list"}},
			{"<data.frame>", "<data.frame>", "", datasession.Object{Table: true, Type: "data.frame"}},
			{"<double>", "34", "<double>", datasession.Object{Type: "double"}},
			{"<integer>", "1L, 2L, 3L, 4L", "<integer>", datasession.Object{Type: "integer"}},
			{"<character>", `"abc"`, "<character>", datasession.Object{Type: "character"}},
			{"<logical>", "TRUE", "<logical>", datasession.Object{Type: "logical"}},
			{"<function>", "<function>", "", datasession.Object{Type: "function"}},
			{"<Date>", "<Date>", "", datasession.Object{Type: "Date"}},
			{"<NULL>", "NULL", "", datasession.Object{Type: "NULL"}},
			{"<active binding>", "<active binding>", "", datasession.Object{Binding: "active"}},
			{"promise", "", "promise", datasession.Object{Binding: "lazy"}},
			{"<call>", "fn()", "<call>", datasession.Object{Type: "call"}},
			{"<lm>", "<lm>", "", datasession.Object{Type: "lm"}},
		} {
			icon, color := a.debugRTypeIcon(tc.kind)
			want, tint := a.scienceObjectIcon(&tc.object)
			if !reflect.DeepEqual(icon, want) || color != tint {
				t.Fatalf("wrong type icon for %s in dark=%t", tc.kind, dark)
			}
			if got := debugTypeCaption(tc.kind, tc.value, true); got != tc.label {
				t.Fatalf("caption %q %q: %q", tc.kind, tc.value, got)
			}
			if got := debugTypeCaption(tc.kind, tc.value, false); got != "{"+tc.kind+"}" {
				t.Fatalf("another adapter lost its type wrapper: %q", got)
			}
		}
	}
}

func TestDebugRResultTagsPaintOnce(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	d := &p.debug
	debugLocalFixture(d)
	d.section = debugSectionThreads
	d.vars.scopes = d.vars.scopes[:1]
	scope := d.vars.scopes[0]
	scope.expanded = true
	node := &debugVarNode{parentRef: 5, depth: 1, name: "samples", value: "<data.frame>", typeName: "<data.frame>"}
	scope.container.nodes = []*debugVarNode{node}
	w := &d.watch
	w.entries = []*debugWatchEntry{{expression: "summary", typeName: "<list>", value: "<list>"}}
	w.evaluated = &debugWatchEntry{expression: "score", typeName: "<double>", value: "42"}
	h.app.invalidator.Invalidate()
	h.settle()
	h.pageHit("samples = <data.frame>")
	for _, s := range []string{"<data.frame>", "<list>", "<double>", "42"} {
		n := 0
		for _, tx := range h.driver.Snapshot().Texts {
			if tx.Value == s {
				n++
			}
			if tx.Value == "{"+s+"}" {
				t.Fatalf("redundant type wrapper %s", tx.Value)
			}
		}
		if n != 1 {
			t.Fatalf("got %d visible copies of %q", n, s)
		}
	}
	if node.value != "<data.frame>" || w.entries[0].value != "<list>" || node.typeName != "<data.frame>" || len(k.inspections) != 0 {
		t.Fatal("rendering changed the DAP result or issued an inspection")
	}
}
