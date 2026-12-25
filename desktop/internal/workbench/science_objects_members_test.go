package workbench

import (
	"os"
	"slices"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
)

func TestScienceObjectMemberReference(t *testing.T) {
	v := scienceObjectCatalog{}
	parent := v.newRow("x", nil, &datasession.Object{Kind: "s4", ChildCount: 2})
	one := v.childRow(parent, 2, &datasession.Object{Name: "truncated…", Member: "@quote\"\n净额"})
	two := v.childRow(one, 3, &datasession.Object{Kind: "s4"})
	three := v.childRow(two, 1, &datasession.Object{Member: "@x"})
	want := `methods::slot(methods::slot(x, "quote\"\u000a净额")[[3]], "x")`
	if got := three.reference(); got != want || !parent.contains(three) || !one.contains(three) || !two.contains(three) {
		t.Fatalf("mixed S4 reference = %q", got)
	}
	req := three.findRequest("net", 0)
	if !three.matchesPath(req) || !slices.Equal(req.ObjectPath, []int{2, 3, 1}) {
		t.Fatalf("wrong request target: %+v", req)
	}
	req.ObjectMembers[0] = "@other"
	if three.matchesPath(req) || three.reference() != want {
		t.Fatal("request reused a slot after replacement")
	}
	other := v.childRow(parent, 2, &datasession.Object{Member: "@other"})
	if other.contains(three) {
		t.Fatal("position alone matched a different S4 slot")
	}
	for _, keys := range [][]string{{"@x"}, {"@x", "", "@"}, {"@x", "", "@" + "\x00"}, {"@x", "()", "@z"}} {
		bad := three
		bad.members = keys
		if bad.reference() != "" {
			t.Fatalf("invalid slot reference accepted: %q", keys)
		}
	}
	packageRow := one
	packageRow.environment = "package:stats"
	if got := packageRow.reference(); got != `methods::slot(base::get("x", envir = base::as.environment("package:stats"), inherits = FALSE), "quote\"\u000a净额")` {
		t.Fatalf("package slot expression %q", got)
	}
}

func TestScienceObjectMemberChildrenAndSearch(t *testing.T) {
	v := scienceObjectCatalog{}
	v.sync([]datasession.Object{{Name: "box", Kind: "s4", ChildCount: 60, SearchDescendants: true}}, false)
	row := v.rows[0]
	v.pending = row.key
	reply := datasession.Response{OK: true, Children: []datasession.Object{{Name: "@label", Member: "@label", Type: "character"}}}
	req := row.request("children")
	v.receive(req, reply, nil)
	if len(v.rows) != 2 || v.rows[1].reference() != `methods::slot(box, "label")` {
		t.Fatal("lost slot on expansion")
	}
	v.pending = row.key
	reply.Children = []datasession.Object{{Name: "@label"}}
	v.receive(req, reply, nil)
	if len(v.rows) != 2 || v.rows[1].reference() != `methods::slot(box, "label")` {
		t.Fatal("missing exact slot replaced a valid branch")
	}
	v.query.SetText("net")
	v.selected = row.key
	v.sync(v.snapshot, false)
	req, ok := v.objectFindRequest(false)
	if !ok {
		t.Fatal("missing page search")
	}
	hits := &datasession.ObjectFind{ChildCount: 60, Matched: 1, Matches: []datasession.Object{{Name: "@net", Member: "@net", Position: 58}}}
	if !v.acceptObjectFind(req, datasession.Response{OK: true, ObjectFind: hits}) || len(v.rows) != 3 || v.rows[2].reference() != `methods::slot(box, "net")` {
		t.Fatal("temporary search row lost the exact slot")
	}
	hits.Recursive = true
	hits.Scanned = 60
	hits.Paths = []datasession.ObjectFindPath{{Path: []int{58}, Members: []string{"@net"}}}
	req.Recursive = true
	v.acceptDescendants(req, row, hits)
	if v.descendants.invalid || v.descendants.rows[0].expression != `methods::slot(box, "net")` {
		t.Fatal("valid recursive hit was rejected")
	}
	for _, keys := range [][]string{nil, {"@wrong"}, {"@net", ""}} {
		hits.Paths[0].Members = keys
		v.acceptDescendants(req, row, hits)
		if !v.descendants.invalid {
			t.Fatal("malformed slot trace was actionable")
		}
	}
}

func TestScienceObjectMemberArk(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" || os.Getenv("OPENIDE_TEST_R_PLUGIN") == "" && os.Getenv("OPENIDE_TEST_ARK_ADAPTER") == "" {
		t.Skip("requires local R and Ark")
	}
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	a.sendScience(p, datasession.Request{Op: "execute", Code: `methods::setClass("NestedSample", slots=c(records="list", count="integer"))
 sampleBox <- methods::new("NestedSample", records=list(twins=1L, twins=data.frame(needle=42L)), count=2L)`})
	h.settleChain()
	a.openToolWindow(itemScienceVariables)
	h.redraw()
	v := &s.panels.objects
	i := slices.IndexFunc(v.indices, func(index int) bool { return v.rows[index].root == "sampleBox" })
	if i < 0 || !v.visible(i).canSearchDescendants() {
		t.Fatalf("missing stored slots: %s", s.console)
	}
	parent := v.visible(i)
	a.pageScienceObject(p, parent, 0)
	h.settleChain()
	slotIndex := slices.IndexFunc(v.rows, func(row scienceObjectRow) bool { return row.root == "sampleBox" && row.item.Member == "@records" })
	if slotIndex < 0 || v.rows[slotIndex].reference() != `methods::slot(sampleBox, "records")` {
		t.Fatal("cannot expand sampleBox")
	}
	a.pageScienceObject(p, v.rows[slotIndex], 0)
	h.settleChain()
	if len(v.rows) <= slotIndex+2 || !v.rows[slotIndex+2].item.Table || v.rows[slotIndex+2].reference() != `methods::slot(sampleBox, "records")[[2]]` {
		t.Fatal("duplicate list names lost their positions inside the slot")
	}
	v.selected = parent.key
	h.redraw()
	h.clickLabeled(h.shared("desktop.science.descendants.toggle"))
	h.clickLabeled(h.shared("desktop.science.panels.variables"))
	h.typeText("twins")
	h.settleChain()
	page := v.descendants
	if page == nil || page.invalid || len(page.rows) != 2 || page.rows[1].expression != `methods::slot(sampleBox, "records")[[2]]` {
		t.Fatalf("incorrect path through a stored slot: %+v", page)
	}
	h.clickShared("desktop.science.panels.viewTable")
	h.settleChain()
	tab := s.tables.recent
	if tab == nil || tab.page == nil || tab.page.Name != "sampleBox@records[[2]]" || tab.page.PreviewID == "" || len(tab.page.Rows) != 1 || len(tab.page.Rows[0]) != 1 || tab.page.Rows[0][0] == nil || *tab.page.Rows[0][0] != "42" {
		t.Fatalf("nested slot did not open the second table: %s", s.console)
	}
	if req := tab.grid.refreshRequest(); len(req.ObjectMembers) != 0 || len(req.ObjectPath) != 0 || req.PreviewID != tab.page.PreviewID {
		t.Fatal("pinned table retains live slot path")
	}
}

func TestScienceObjectMemberFreshAction(t *testing.T) {
	p := &project{}
	a := &App{project: p}
	s := &p.science
	s.objects = []datasession.Object{{Kind: "s4", Name: "x", ChildCount: 1}}
	v := &s.panels.objects
	v.sync(s.objects, false)
	parent := v.rows[0]
	v.pending = parent.key
	v.receive(parent.request("children"), datasession.Response{
		OK: true, Children: []datasession.Object{{Name: "@abbr…", Member: "@prefix_FieldTail"}},
	}, nil)
	if len(v.rows) != 2 || !(scienceObjectFilter{}).matches(v.rows[1].item, "fieldtail") {
		t.Fatal("full slot name unavailable after truncation")
	}
	child := v.rows[1]
	calls := 0
	enqueue := func() func() {
		return a.afterScienceObject(p, child, func() { calls++ })
	}
	enqueue()()
	if calls != 1 {
		t.Fatal("ignored valid slot action")
	}
	delayed := enqueue()
	s.rGeneration++
	delayed()
	delayed = enqueue()
	s.objects = slices.Clone(s.objects)
	delayed()
	s.objects = v.snapshot
	delayed = enqueue()
	v.collapse(0)
	delayed()
	if calls != 1 {
		t.Fatalf("ran %d stale slot actions", calls-1)
	}
}
