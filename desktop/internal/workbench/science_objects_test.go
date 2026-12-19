package workbench

import (
	"os"
	"slices"
	"strconv"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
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

func TestScienceObjectsLoadedSearch(t *testing.T) {
	v := &scienceObjectCatalog{}
	items := []datasession.Object{{Name: "nested", ChildCount: 2}, {Name: "unrelated", ChildCount: 1}}
	v.sync(items, false)
	v.pending = v.rows[0].key
	v.receive(v.rows[0].request("children"), datasession.Response{OK: true, Children: []datasession.Object{
		{Name: "a", ChildCount: 1}, {Name: "a", ChildCount: 120},
	}}, nil)
	parent := v.rows[2]
	page := parent.request("children")
	page.Offset = 100
	v.pending = parent.key
	v.receive(page, datasession.Response{OK: true, Children: []datasession.Object{
		{Name: "[[101]]", Summary: "skip"}, {Name: "[[102]]", Summary: "Needle"},
	}}, nil)
	v.sync(items, false)
	v.selected = v.rows[1].key
	v.query.SetText("NEEDLE")
	v.sync(items, false)
	if !slices.Equal(v.indices, []int{0, 2, 4}) || v.matches != 1 || !slices.Equal(v.visible(2).path, []int{2, 102}) {
		t.Fatalf("wrong search projection: %v, %d matches", v.indices, v.matches)
	}
	v.selected = v.visible(2).key
	v.query.SetText("absent")
	v.sync(items, false)
	if len(v.indices) != 0 || v.matches != 0 || len(v.rows) != 6 {
		t.Fatal("no-match query discarded a page")
	}
	v.query.SetText("")
	v.sync(items, false)
	if len(v.indices) != 6 || v.visible(2).key != parent.key || v.visible(2).offset != 100 || v.selected != v.rows[1].key {
		t.Fatal("clearing search failed to restore the branch and selection")
	}
}

func TestScienceObjectsCopyInsertAndEscape(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, v := h.app, &s.panels.objects
	s.panels.prompt.SetText("mean(, na.rm = TRUE)")
	s.panels.prompt.Select(5, 5)
	s.objects = []datasession.Object{{Name: "nested", Type: "list", ChildCount: 2}, {Name: "later", Binding: "lazy"}}
	v.sync(s.objects, false)
	v.pending = v.rows[0].key
	v.receive(v.rows[0].request("children"), datasession.Response{OK: true, Children: []datasession.Object{
		{Name: "a", Summary: "one"}, {Name: "a", Summary: "unique value"},
	}}, nil)
	a.openToolWindow(itemScienceVariables)
	// A direct layout change needs a paint before RowID names the target.
	h.redraw()
	h.click(center(h.hit(v.tree.RowID(1))))
	h.settleChain()
	if v.selected != v.rows[1].key {
		t.Fatal("the first duplicate child was not selected before searching")
	}
	h.clickLabeled(h.shared("desktop.science.panels.variables"))
	h.typeText("UNIQUE")
	h.settleChain()
	if len(v.indices) != 2 || v.matches != 1 || v.visible(1).path[0] != 2 {
		t.Fatalf("filtered duplicate: %v", v.indices)
	}
	h.key(gfx.KeyEscape)
	h.settleChain()
	if len(v.indices) != 4 || v.selected != v.rows[1].key {
		t.Fatalf("Esc lost the original branch or selection: %d rows, selection %d, want %d", len(v.indices), v.selected, v.rows[1].key)
	}
	original := treeCopyText
	t.Cleanup(func() { treeCopyText = original })
	var copied string
	treeCopyText = func(value string) error { copied = value; return nil }
	h.rightClickAt(h.hit(v.tree.RowID(2)))
	h.click(center(h.popupHit(h.shared("desktop.science.objects.copyExpression"))))
	h.settleChain()
	if copied != "nested[[2]]" || s.panels.prompt.Text() != "mean(, na.rm = TRUE)" {
		t.Fatalf("copy used another row or changed the draft: %q", copied)
	}
	h.click(center(h.hit(v.tree.RowID(2))))
	h.settleChain()
	h.clickShared("desktop.science.objects.insertExpression")
	h.settleChain()
	if s.panels.prompt.Text() != "mean(nested[[2]], na.rm = TRUE)" || !a.chrome.isOpen(catalogIndex[itemScience]) || s.client != nil || len(s.panels.history) != 0 {
		t.Fatalf("insert changed more than the draft: %q", s.panels.prompt.Text())
	}
	if !s.panels.prompt.GetEditor().Undo() || s.panels.prompt.Text() != "mean(, na.rm = TRUE)" {
		t.Fatal("insertion must undo as a single edit")
	}
	a.openToolWindow(itemScienceVariables)
	h.redraw()
	h.click(center(h.hit(v.tree.RowID(3))))
	h.settleChain()
	h.clickShared("desktop.science.objects.copyExpression")
	if copied != "later" || s.client != nil {
		t.Fatal("copying a lazy binding must not touch the interpreter")
	}
}

func TestScienceObjectsInsertPreservesDraftAndComposition(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p, v := h.app, h.app.project, &s.panels
	row := scienceObjectRow{root: "x"}
	v.remember("old()")
	for _, draft := range []string{"", "   ", "值 <- "} {
		v.prompt.SetText(draft)
		v.recall(1)
		if v.prompt.Text() != "old()" {
			t.Fatal("expected the recalled command before insertion")
		}
		a.useScienceObjectReference(p, row, true, surfaceButton)
		if v.prompt.Text() != draft+"x" || v.depth != 0 || !slices.Equal(v.history, []string{"old()"}) {
			t.Fatalf("insertion discarded draft %q during recall: %q", draft, v.prompt.Text())
		}
	}
	v.prompt.Select(0, 1)
	a.useScienceObjectReference(p, row, true, surfaceButton)
	if v.prompt.Text() != "值x <- x" {
		t.Fatal("insertion replaced selected text")
	}
	h.redraw()
	if err := h.driver.Compose("数"); err != nil {
		t.Fatal(err)
	}
	h.redraw()
	before := v.prompt.Text()
	a.useScienceObjectReference(p, row, true, surfaceButton)
	if !v.prompt.GetEditor().CompositionActive() || before != v.prompt.Text() || s.client != nil {
		t.Fatal("insertion disturbed marked text")
	}
	s.provider = &integrations.SAS
	a.useScienceObjectReference(p, row, true, surfaceButton)
	if v.prompt.Text() != before {
		t.Fatal("R expression leaked into SAS")
	}
}

func TestScienceObjectsNarrowReferenceBar(t *testing.T) {
	f := newScienceCatalogFrame(t, itemScienceVariables, shellPanelMin, i18n.Chinese)
	// The only table is a child row. Locate it by its accessible action
	// because the name itself is ellipsized at this width.
	view := f.buttons("desktop.science.panels.viewTable", 1)
	point := center(view)
	point.X = view.X / 2
	if err := f.driver.Click(point.X, point.Y); err != nil {
		t.Fatal(err)
	}
	if err := f.driver.Pump(); err != nil {
		t.Fatal(err)
	}
	f.snap = f.driver.Snapshot()
	copyButton := f.buttons("desktop.science.objects.copyExpression", 1)
	insert := f.buttons("desktop.science.objects.insertExpression", 1)
	if copyButton.Width != shellHideSize || insert.Width != shellHideSize || copyButton.Right() > insert.X || insert.Right() > shellPanelMin {
		t.Fatalf("clipped reference controls at minimum width: %+v, %+v", copyButton, insert)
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
	// A direct layout change has no mouse event to schedule the frame that
	// builds the tree. Do not depend on another background task waking it.
	h.redraw()
	if len(v.rows) != 1 || v.rows[0].item.ChildCount != 2 {
		t.Fatalf("initial catalog: %d objects, %d rows, %s %s", len(s.objects), len(v.rows), s.console, s.log)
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
