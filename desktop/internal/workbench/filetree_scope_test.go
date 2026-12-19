package workbench

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/vivaui/viva/ui"
)

// Tree layout is synchronous on the window thread. Keep the actual requests
// so the tests check both the size of the walk and the rows returned by Core.
type treeScopeKernel struct {
	*testKernel
	queries      []core.ProjectTreeQuery
	rejectWithin bool
	rejectAll    bool
}

func (k *treeScopeKernel) ProjectTreeRows(ctx context.Context, query core.ProjectTreeQuery) (core.ProjectTreeRows, error) {
	k.queries = append(k.queries, query)
	if k.rejectAll || k.rejectWithin && query.Within != nil {
		return core.ProjectTreeRows{}, errors.New("branch layout unavailable")
	}
	return k.testKernel.ProjectTreeRows(ctx, query)
}

func treeScopeFixture(t *testing.T, paths ...string) (*harness, *treeScopeKernel, *project) {
	t.Helper()
	root := t.TempDir()
	writeTreeFiles(t, root, paths...)
	k := &treeScopeKernel{testKernel: &testKernel{Client: core.NewClient()}}
	h := newHarness(t, k)
	p := h.openTree(t, root)
	h.treeAtRest(p)
	k.queries = nil
	return h, k, p
}

func TestProjectTreeRelayoutKeepsMarksAndRowsOutsideFolder(t *testing.T) {
	h, k, p := treeScopeFixture(t, "src/a.R", "src/b.R", "src-copy.R")
	tree := &p.tree
	src := tree.find("src")
	h.app.toggleFolder(p, src)
	h.treeAtRest(p)
	if len(k.queries) == 0 {
		t.Fatal("opening the folder did not ask Core for rows")
	}
	for _, q := range k.queries {
		if q.Within == nil || q.Within.Level != 1 || len(q.Nodes) == 0 || len(q.Nodes) > 3 || q.Nodes[0].Path != "src" {
			t.Fatalf("opening src queried more than its branch: %+v", q)
		}
	}
	inside, outside := tree.find("src/a.R"), tree.find("src-copy.R")
	tree.selected, tree.anchor = inside, outside.path
	tree.marked = map[string]bool{inside.path: true, outside.path: true}
	h.app.toggleFolder(p, src)
	h.treeAtRest(p)
	if tree.selected != src || tree.anchor != outside.path || !tree.marked[inside.path] || !tree.marked[outside.path] {
		t.Fatalf("wrong selection on collapse: %+v", tree.selection())
	}
	if tree.rowOf(inside) != -1 || tree.rowOf(outside) != 2 {
		t.Fatalf("row positions after collapse: %v", treeRowPaths(p))
	}
	h.app.toggleFolder(p, src)
	h.treeAtRest(p)
	if tree.rowOf(inside) != 2 || tree.rowOf(outside) != 4 {
		t.Fatalf("row positions after reopen: %v", treeRowPaths(p))
	}

	// A new listing replaces the previously selected row with another file.
	tree.selected = inside
	p.replaceChildren(src, []core.WorkspaceNode{{Name: "c.R", Path: "src/c.R"}})
	if !h.app.refreshTreeRows(p, nil) || tree.selected != src || tree.rowOf(inside) != -1 {
		t.Fatalf("selection retained a removed node: %+v", tree.selection())
	}
	if tree.anchor != outside.path || !slices.Equal(tree.targets, []string{outside.path}) || tree.rowOf(outside) != 3 {
		t.Fatalf("outside selection or row lost: %+v, targets %q, row %d", tree.selection(), tree.targets, outside.row)
	}
	if got, want := treeRowPaths(p), []string{"", "src", "src/c.R", "src-copy.R"}; !slices.Equal(got, want) {
		t.Fatalf("rows = %q, want %q", got, want)
	}
}

func TestProjectTreeRelayoutStopsBeforeACompactSibling(t *testing.T) {
	h, _, p := treeScopeFixture(t, "a/x.R", "b/c/d/y.R", "tail.R")
	h.app.toggleFolder(p, p.tree.find("b"))
	h.treeAtRest(p)
	want := []string{"/@0", "a@1", "b/c/d@1", "y.R@2", "tail.R@1"}
	if got := treeRows(p); !slices.Equal(got, want) {
		t.Fatalf("before opening a: %q, want %q", got, want)
	}
	h.app.toggleFolder(p, p.tree.find("a"))
	h.treeAtRest(p)
	if got, opened := treeRows(p), slices.Insert(slices.Clone(want), 2, "x.R@2"); !slices.Equal(got, opened) {
		t.Fatalf("after opening a: %q, want %q", got, opened)
	}
	h.app.toggleFolder(p, p.tree.find("a"))
	h.treeAtRest(p)
	if got := treeRows(p); !slices.Equal(got, want) {
		t.Fatalf("after closing a: %q, want %q", got, want)
	}
}

func TestProjectTreeRelayoutPreservesTheTopRow(t *testing.T) {
	paths := []string{"a/first.R"}
	for i := range 100 {
		paths = append(paths, fmt.Sprintf("z%03d.R", i))
	}
	h, k, p := treeScopeFixture(t, paths...)
	tree := &p.tree
	a := tree.find("a")
	h.app.toggleFolder(p, a)
	h.treeAtRest(p)
	tree.view.ScrollTo(tree.find("z050.R").row, ui.ListStart)
	if err := h.driver.Paint(); err != nil {
		t.Fatal(err)
	}
	top := treeTopPath(tree)
	if top == nil || *top != "z050.R" {
		t.Fatalf("could not scroll to the middle of the tree: %v", top)
	}
	p.replaceChildren(a, []core.WorkspaceNode{
		{Name: "first.R", Path: "a/first.R"},
		{Name: "second.R", Path: "a/second.R"},
		{Name: "third.R", Path: "a/third.R"},
	})
	k.queries = nil
	h.app.refreshTreeRows(p, top)
	if len(k.queries) != 1 || k.queries[0].Within == nil || len(k.queries[0].Nodes) != 4 {
		t.Fatalf("changing three files queried unrelated rows: %+v", k.queries)
	}
	if err := h.driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if got := treeTopPath(tree); got == nil || *got != *top {
		t.Fatalf("top row changed from %q to %v", *top, got)
	}
}

func TestProjectTreeRelayoutFallsBackToTheRoot(t *testing.T) {
	h, k, p := treeScopeFixture(t, "a/x", "b/y")
	tree := &p.tree
	a, b := tree.find("a"), tree.find("b")
	tree.markRowsDirty(a)
	tree.markRowsDirty(b)
	h.app.refreshTreeRows(p, nil)
	if len(k.queries) != 1 || k.queries[0].Within != nil {
		t.Fatalf("two branches were not laid out together: %+v", k.queries)
	}
	k.queries, k.rejectWithin = nil, true
	tree.markRowsDirty(a)
	h.app.refreshTreeRows(p, nil)
	if len(k.queries) != 2 || k.queries[0].Within == nil || k.queries[1].Within != nil {
		t.Fatalf("branch rejection did not retry the whole tree: %+v", k.queries)
	}
	if got := treeRowPaths(p); !slices.Equal(got, []string{"", "a", "b"}) || tree.rowsDirty {
		t.Fatalf("rows after retry = %q, dirty %v", got, tree.rowsDirty)
	}
	// If even a full layout failed, a change in b must also restore a.
	k.rejectAll = true
	a.expanded, a.listed = true, true
	p.replaceChildren(a, []core.WorkspaceNode{{Name: "x", Path: "a/x"}})
	h.app.refreshTreeRows(p, nil)
	k.queries, k.rejectAll, k.rejectWithin = nil, false, false
	tree.markRowsDirty(b)
	h.app.refreshTreeRows(p, nil)
	if len(k.queries) != 1 || k.queries[0].Within != nil || !slices.Equal(treeRowPaths(p), []string{"", "a", "a/x", "b"}) {
		t.Fatalf("incomplete recovery: rows %q, queries %+v", treeRowPaths(p), k.queries)
	}
}
