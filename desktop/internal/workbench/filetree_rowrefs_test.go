package workbench

import "testing"

func TestProjectTreeForgetsDragSourcesWhenTheirFolderCloses(t *testing.T) {
	h, _, p := treeCostFixture(t, "src/fit.R", "dest/readme.txt")
	src := p.tree.find("src")
	for range 2 {
		h.app.toggleFolder(p, src)
		h.treeAtRest(p)
		file, dest := h.treeRowHit("fit.R").ID, h.treeRowHit("dest").ID
		if !h.app.treeDragAccept(file, dest) {
			t.Fatal("cannot drag the visible file to a sibling folder")
		}
		h.app.toggleFolder(p, src)
		h.treeAtRest(p)
		if _, kept := p.tree.rowRefs[file]; kept || h.app.treeDragAccept(file, dest) {
			t.Fatal("the closed folder still exposes a drag source")
		}
		if ref, ok := p.tree.rowRefs[dest]; !ok || !ref.dir || ref.path != "dest" {
			t.Fatal("the visible destination was lost")
		}
	}
}
