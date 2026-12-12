package workbench

import (
	"os"
	"slices"
	"strconv"
	"testing"

	"github.com/1lck/Lithe-IDEA/desktop/internal/core"
	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
	"github.com/vivaui/viva/gfx"
)

func TestScienceObjectsPageAndSnapshotIsolation(t *testing.T) {
	v := &scienceObjectCatalog{}
	items := []datasession.Object{{Name: "odd\n'[[", ChildCount: 55}, {Name: "other"}}
	v.sync(items, false)
	first, other := v.rows[0], v.rows[1]
	page := datasession.Response{OK: true, Children: []datasession.Object{{Name: "v", ChildCount: 1}, {Name: "v", ChildCount: 1}}}
	req := first.request("children")
	v.pending = first.key
	v.receive(req, page, nil)
	if len(v.rows) != 4 || v.rows[3].key != other.key || v.rows[1].key == v.rows[2].key || v.rows[2].root != first.root || !slices.Equal(v.rows[2].path, []int{2}) {
		t.Fatalf("lost row identity: %+v", v.rows)
	}
	child := v.rows[2].request("children")
	v.pending = child.ObjectKey
	v.receive(child, page, nil)
	if !slices.Equal(v.rows[4].path, []int{2, 2}) {
		t.Fatalf("wrong path: %+v", v.rows)
	}
	req.Offset = 50
	v.pending = first.key
	v.receive(req, datasession.Response{Error: "interrupted"}, nil)
	if len(v.rows) != 6 || v.pending != 0 {
		t.Fatal("failed page discarded visible children")
	}
	v.pending = first.key
	v.receive(req, page, nil)
	if len(v.rows) != 4 || !slices.Equal(v.rows[1].path, []int{51}) {
		t.Fatalf("stale branch: %+v", v.rows)
	}
	v.pending = first.key
	v.receive(datasession.Request{Op: "execute"}, datasession.Response{Objects: items}, nil)
	v.sync(items, false)
	v.receive(req, page, nil)
	if len(v.rows) != 2 || v.rows[0].count != 0 {
		t.Fatal("late page resurrected a branch after refresh")
	}
}

func TestScienceObjectsBranchBudget(t *testing.T) {
	v := &scienceObjectCatalog{}
	items := make([]datasession.Object, scienceOpenBranches+1)
	for i := range items {
		items[i] = datasession.Object{Name: strconv.Itoa(i), ChildCount: 1}
	}
	v.sync(items, false)
	roots := slices.Clone(v.rows)
	for _, row := range roots {
		v.pending = row.key
		v.receive(row.request("children"), datasession.Response{OK: true, Children: []datasession.Object{{Name: "x"}}}, nil)
	}
	if len(v.rows) != len(items)+scienceOpenBranches || v.rows[0].count != 0 || v.rows[len(v.rows)-1].item.Name != "x" {
		t.Fatal("open branch budget exceeded or last request lost")
	}
}

func TestScienceObjectsSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 runs a local R session")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	defer a.closeScience(p)
	s := &p.science
	v := &s.panels.objects
	a.sendScience(p, datasession.Request{Op: "execute", Code: "x <- structure(list(data.frame(id=1:120), as.list(1:52)),names=c('dup','dup'))"})
	h.settleChain()
	a.openToolWindow(itemScienceVariables)
	h.settleChain()
	if len(v.rows) != 1 || v.rows[0].item.ChildCount != 2 {
		t.Fatalf("initial catalog: %s %s", s.console, s.log)
	}
	toggle := func(i int) {
		t.Helper()
		h.click(center(h.hit(v.tree.DisclosureID(i))))
		h.settleChain()
	}
	toggle(0)
	if len(v.rows) != 3 || v.tree.RowID(1) == v.tree.RowID(2) {
		t.Fatalf("duplicate names not visible: %+v, %s", v.rows, s.console)
	}
	toggle(2)
	if len(v.rows) != 53 || v.rows[3].item.Summary != "1" {
		t.Fatalf("missing first page: %d %s", len(v.rows), s.console)
	}
	h.clickLabeled(h.shared("desktop.science.objects.next"))
	h.settleChain()
	if len(v.rows) != 5 || v.rows[4].item.Summary != "52" {
		t.Fatalf("missing final page: %d %s", len(v.rows), s.console)
	}
	toggle(2)
	if len(v.rows) != 3 {
		t.Fatal("collapse retained children")
	}
	h.click(center(h.hit(v.tree.RowID(1))))
	h.key(gfx.KeyRight)
	h.settleChain()
	if len(v.rows) != 4 || v.rows[2].item.Name != "id" {
		t.Fatalf("keyboard expansion failed: %+v", v.rows)
	}
	h.clickLabeled(h.shared("desktop.science.panels.viewTable"))
	h.settleChain()
	tab := s.tables.recent
	if tab == nil || tab.page.PreviewID == "" || tab.page.Total != 120 {
		t.Fatalf("nested table did not open: %s", s.console)
	}
	a.sendScience(p, datasession.Request{Op: "execute", Code: "x <- 9"})
	h.settleChain()
	if len(v.rows) != 1 || v.rows[0].item.Summary != "9" {
		t.Fatalf("old children visible: %+v", v.rows)
	}
}
