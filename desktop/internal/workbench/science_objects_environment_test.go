package workbench

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/vivaui/viva/ui"
)

const scienceDatasets = "package:datasets"

func TestScienceObjectsEnvironmentStale(t *testing.T) {
	v := &scienceObjectCatalog{}
	v.environments = []string{scienceDatasets, "package:stats"}
	bindings := []datasession.Object{{Name: "iris", Type: "lazy", Binding: "lazy", Builtin: true}}
	v.switchEnvironment(scienceDatasets, bindings)
	v.sync(bindings, false)
	old := v.rows[0]
	bindings = slices.Clone(bindings)
	v.switchEnvironment(scienceDatasets, bindings)
	v.sync(bindings, false)
	current := v.rows[0]
	resolved := &datasession.Object{Name: "iris", Type: "data.frame", Table: true, Builtin: true}
	reply := datasession.Response{OK: true, Environment: scienceDatasets, ResolvedObject: resolved}
	v.receive(old.request("resolveObject"), reply, nil)
	if !current.packagePromise() || v.currentRow(old) {
		t.Fatal("an old response modified the replacement binding")
	}
	reply.Environment = "package:stats"
	v.receive(current.request("resolveObject"), reply, nil)
	if !current.packagePromise() {
		t.Fatal("a response for a different package changed the current row")
	}
	v.pending = current.key
	v.receive(old.request("children"), datasession.Response{OK: true, Children: bindings}, nil)
	if v.pending != current.key || len(v.rows) != 1 {
		t.Fatal("a late child page replaced the current request")
	}
	v.switchEnvironment("", nil)
	global := []datasession.Object{{Name: "iris", Type: "integer"}}
	v.sync(global, false)
	req := datasession.Request{Op: "environment", Environment: scienceDatasets, Silent: true}
	reply = datasession.Response{OK: true, Environment: scienceDatasets, EnvironmentObjects: bindings}
	v.receive(req, reply, nil)
	if v.environment != "" || len(v.rows) != 1 || v.rows[0].item != &global[0] {
		t.Fatal("a late automatic package refresh took over the global view")
	}
}

func prepareScienceObjectsEnvironment(t *testing.T, h *harness) *scienceTableTab {
	t.Helper()
	a, p := h.app, h.app.project
	s, v := &p.science, &p.science.panels.objects
	t.Cleanup(func() { a.closeScience(p) })
	a.sendScience(p, datasession.Request{Op: "start"})
	h.awaitWithin(20*time.Second, "R search path", func() bool { return !s.busy })
	h.settleChain()
	if s.client == nil || !slices.Contains(v.environments, scienceDatasets) {
		t.Fatalf("missing datasets in %v: %s %s", v.environments, s.console, s.log)
	}
	// Make accidental global lookups observable even if they happen to
	// return a valid table with the same number of rows.
	const setup = "hits <- 0L\nmakeActiveBinding('iris', function() {hits <<- hits+1L; data.frame(i=1:150)}, .GlobalEnv)\ndelayedAssign('later', {hits <<- hits+1L; data.frame(i=1)})"
	a.sendScience(p, datasession.Request{Op: "execute", Code: setup})
	h.settleChain()
	a.openToolWindow(itemScienceVariables)
	a.selectScienceEnvironment(p, scienceDatasets)
	h.settleChain()
	h.redraw()
	root := func() scienceObjectRow {
		t.Helper()
		i := slices.IndexFunc(v.indices, func(i int) bool { return v.rows[i].root == "iris" && len(v.rows[i].path) == 0 })
		if i < 0 || v.environment != scienceDatasets {
			t.Fatalf("missing package iris, environment=%q rows=%d console=%q", v.environment, len(v.rows), s.console)
		}
		v.tree.ScrollTo(i, ui.ListStart)
		h.redraw()
		return v.visible(i)
	}
	row := root()
	if !row.packagePromise() || a.canClearScienceObjects(p) {
		t.Fatalf("expected a read-only package promise: %+v", row.item)
	}
	a.resolveScienceObject(p, s.client, row)
	h.settleChain()
	row = root()
	if !row.item.Builtin || !row.item.Table || row.item.Rows != 150 || row.item.ChildCount != 5 {
		t.Fatalf("could not resolve the package dataset: %+v %s", row.item, s.console)
	}
	i := slices.IndexFunc(v.indices, func(i int) bool { return v.rows[i].key == row.key })
	h.click(center(h.hit(v.tree.DisclosureID(i))))
	h.settleChain()
	if v.visible(i).count != 5 || v.visible(i+1).item.Name != "Sepal.Length" || !v.visible(i+1).item.Builtin {
		t.Fatalf("expected the five package columns: %s %s", s.console, s.log)
	}
	a.openScienceObject(p, row, "table")
	h.settleChain()
	tab := s.tables.recent
	if tab == nil || tab.page == nil || tab.page.Name != "package:datasets::iris" || tab.page.Total != 150 ||
		tab.page.PreviewID == "" || tab.request.PreviewID != tab.page.PreviewID || tab.request.Environment != "" {
		t.Fatalf("the package table did not become an independent preview: %s %s", s.console, s.log)
	}
	return tab
}

func TestScienceObjectsEnvironmentSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 runs a local R session")
	}
	h, s := scienceConsoleHarness(t)
	tab := prepareScienceObjectsEnvironment(t, h)
	a, p, v := h.app, h.app.project, &s.panels.objects
	id := tab.page.PreviewID
	for _, name := range []string{"iris", "later"} {
		tool := scienceAgentTool{tool: "r_table", request: datasession.Request{Op: "table", Name: name}}
		if tool.prepare(s) == nil {
			t.Fatalf("agent accepted a deferred global binding %q while browsing a package", name)
		}
	}
	if len(s.objects) != 3 || !slices.ContainsFunc(s.objects, func(o datasession.Object) bool {
		return o.Name == "iris" && o.Binding == "active" && !o.Builtin
	}) {
		t.Fatal("the package list overwrote global user objects")
	}
	previous := v.rows[0]
	a.selectScienceEnvironment(p, "")
	h.redraw()
	if v.environment != "" || v.currentRow(previous) || len(v.rows) != 3 {
		t.Fatalf("returning to global retained package rows: %d", len(v.rows))
	}
	a.selectScienceEnvironment(p, scienceDatasets)
	h.settleChain()
	if v.environment != scienceDatasets {
		t.Fatal("could not return to the package environment")
	}
	a.sendScience(p, datasession.Request{Op: "execute", Code: "detach('package:datasets')\nprint(hits)"})
	h.settleChain()
	if v.environment != "" || slices.Contains(v.environments, scienceDatasets) || !strings.Contains(s.console, "[1] 0") {
		t.Fatalf("detached package remained visible or a global binding ran: %s", s.console)
	}
	req := tab.grid.refreshRequest()
	if req.PreviewID != id || req.Environment != "" || req.Name != tab.page.Name {
		t.Fatalf("refresh targeted a binding instead of the snapshot: %+v", req)
	}
	req.Offset, req.Limit = 100, 1
	a.sendScienceTo(p, req, tab)
	h.settleChain()
	page := tab.page
	if page.PreviewID != id || page.Offset != 100 || len(page.Rows) != 1 || len(page.Rows[0]) != 5 ||
		page.Rows[0][0] == nil || *page.Rows[0][0] != "6.3" {
		t.Fatalf("detaching the package invalidated or redirected the preview: %s", s.console)
	}
}
