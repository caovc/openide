package workbench

import (
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
)

func TestProjectTreeRechecksWidthWhenTheWidestRowChanges(t *testing.T) {
	outside := strings.Repeat("m", 96) + ".R"
	wider := strings.Repeat("m", 160) + ".R"
	h, _, p := treeCostFixture(t, "src/x.R", "pkg/y.R", outside)
	tree := &p.tree
	initial := tree.view.RowWidth
	if tree.widest != tree.find(outside) || initial <= 0 {
		t.Fatal("the long file outside src was not the widest row")
	}
	change := func(dir, name string) {
		t.Helper()
		folder := tree.find(dir)
		folder.expanded, folder.listed = true, true
		p.replaceChildren(folder, []core.WorkspaceNode{{Name: name, Path: dir + "/" + name}})
		h.app.refreshTreeRows(p, nil)
	}
	paint := func() {
		t.Helper()
		if err := h.driver.Paint(); err != nil {
			t.Fatal(err)
		}
		if tree.measureOnly != nil {
			t.Fatal("the paint retained obsolete replacement rows")
		}
	}
	change("src", "x.R")
	if len(tree.measureOnly) != 2 || tree.measureOnly[0] != tree.find("src") {
		t.Fatal("an unchanged longest name required a full width scan")
	}
	paint()
	if tree.view.RowWidth != initial {
		t.Fatal("a short name changed the width")
	}
	// A second update before a paint must not lose a new widest row.
	change("src", wider)
	change("pkg", "y.R")
	paint()
	if tree.view.RowWidth <= initial || tree.widest != tree.find("src/"+wider) {
		t.Fatal("a wider name in the first of two changed branches was missed")
	}
	change("src", "short.R")
	if tree.measureOnly != nil {
		t.Fatal("the widest row was removed without a full width scan")
	}
	paint()
	if tree.view.RowWidth != initial || tree.widest != tree.find(outside) {
		t.Fatal("removing the widest name did not restore the previous width")
	}
}
