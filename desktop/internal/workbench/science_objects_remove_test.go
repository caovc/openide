package workbench

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/vivaui/viva/gfx"
)

func TestScienceObjectsRemoveScope(t *testing.T) {
	obj := func(name string) *datasession.Object { return &datasession.Object{Name: name} }
	v := scienceObjectCatalog{applied: "hit", rows: []scienceObjectRow{
		{root: "parent", item: obj("parent")},
		{root: "parent", item: obj("hit"), path: []int{1}},
		{root: "hitA", item: obj("hitA")},
		{root: "hitB", item: obj("hitB")},
		{root: "hitBuilt", item: &datasession.Object{Name: "hitBuilt", Builtin: true}},
		{root: "hitPkg", environment: "package:stats", item: obj("hitPkg")},
	}, indices: []int{0, 1, 2, 3, 4, 5}}
	if got := v.matchingGlobalNames(); !slices.Equal(got, []string{"hitA", "hitB"}) {
		t.Fatal(got)
	}
	v.environment = "package:stats"
	if len(v.matchingGlobalNames()) != 0 {
		t.Fatal("package removal offered")
	}
	v.environment = ""
	v.findKey = 42
	if len(v.matchingGlobalNames()) != 0 {
		t.Fatal("branch search offered global removal")
	}
	items := []datasession.Object{{Name: "item"}, {Name: "builtin", Builtin: true}}
	for _, names := range [][]string{nil, {"item", "item"}, {"absent"}, {"builtin"}} {
		if removalTargetsPresent(items, names) {
			t.Fatalf("unexpected removal targets %v", names)
		}
	}
	named := func(name string) *scienceTableTab { return &scienceTableTab{page: &datasession.Table{Name: name}} }
	a, b, c, d := named("hitA"), named("hitA"), named("hitB"), named("parent")
	b.page.PreviewID = "42"
	pkg := named("hitB")
	pkg.request.Environment = "package:stats"
	vv := scienceTables{open: map[string]*scienceTableTab{"a": a, "b": b, "d": d, "pkg": pkg}, recent: c}
	vv.markRemovedObjects([]string{"hitA", "hitB"})
	if !a.grid.stale || !c.grid.stale || b.grid.stale || d.grid.stale || pkg.grid.stale {
		t.Fatal("removed objects invalidated unrelated grids or missed a named one")
	}
}

func TestScienceObjectsRemoveSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 runs an actual R session")
	}
	h, s := scienceConsoleHarness(t)
	prepareScienceObjectsClear(t, h)
	a, p := h.app, h.app.project
	v := &s.panels.objects
	client, history := s.client, slices.Clone(s.panels.history)
	remove := func() {
		t.Helper()
		h.rightClickAt(h.hit(v.tree.RowID(0)))
		h.click(center(h.popupHit(h.shared("desktop.science.objects.removeOne"))))
		if len(a.prompts.queue) != 1 || !strings.Contains(a.prompts.queue[0].text, "iris_sample") {
			t.Fatal("confirmation omitted selected global")
		}
	}
	remove()
	h.key(gfx.KeyEnter)
	h.settleChain()
	if len(s.objects) != 4 || len(a.prompts.queue) != 0 {
		t.Fatal("Return should cancel removal")
	}
	remove()
	h.clickLabeled(h.shared("desktop.science.objects.removeConfirm"))
	h.settleChain()
	if len(s.objects) != 3 || len(v.indices) != 0 {
		t.Fatalf("single removal failed: %v, %s", s.objects, s.console)
	}
	v.query.SetText("weight (kg)")
	v.setTablesOnly(&s.panels.tablesOnly, false)
	h.redraw()
	h.settleChain()
	open := func() {
		t.Helper()
		h.clickLabeled(h.shared("desktop.science.objects.filter.button"))
		h.clickNamed(h.format("desktop.science.objects.removeMatches", map[string]string{"count": "1"}))
		if len(a.prompts.queue) != 1 || !strings.Contains(a.prompts.queue[0].text, "weight (kg)") {
			t.Fatal("confirmation missing filter targets")
		}
	}
	open()
	v.query.SetText("secret")
	h.redraw()
	h.settleChain()
	h.clickLabeled(h.shared("desktop.science.objects.removeConfirm"))
	h.settleChain()
	if len(s.objects) != 3 {
		t.Fatal("filter changed before confirmation")
	}
	v.query.SetText("weight (kg)")
	h.redraw()
	h.settleChain()
	open()
	h.clickLabeled(h.shared("desktop.science.objects.removeConfirm"))
	h.settleChain()
	if len(s.objects) != 2 || s.client != client || !slices.Equal(s.panels.history, history) || s.panels.prompt.Text() != "draft <- 42" {
		t.Fatalf("removal changed unrelated state: %v, %s", s.objects, s.console)
	}
	a.sendScience(p, datasession.Request{Op: "execute", Code: "stopifnot(!exists('weight (kg)', inherits=FALSE), !exists('iris_sample',inherits=FALSE), .secret); print(score)"})
	h.settleChain()
	if !strings.Contains(s.console, "[1] 42") {
		t.Fatal("wrong global subset removed", s.console)
	}
}
