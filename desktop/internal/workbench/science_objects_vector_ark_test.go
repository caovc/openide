package workbench

import (
	"os"
	"slices"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
)

// The source value is a data-frame column, not an untyped snapshot. Search
// across a page boundary, then copy the position even with duplicate labels.
func TestScienceObjectFindTypedVectorArk(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" || os.Getenv("OPENIDE_TEST_R_PLUGIN") == "" && os.Getenv("OPENIDE_TEST_ARK_ADAPTER") == "" {
		t.Skip("requires a local R and Ark")
	}
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	a.sendScience(p, datasession.Request{Op: "execute", Code: `visits <- data.frame(group = factor(c(rep("一般", 119L), "待复查")), day = as.Date("2026-01-01") + 0:119)
attr(visits[[1L]], "names") <- rep("重复",120L)`})
	h.settleChain()
	a.openToolWindow(itemScienceVariables)
	h.redraw()
	v := &s.panels.objects
	find := func(path ...int) scienceObjectRow {
		t.Helper()
		for _, r := range v.rows {
			if r.root == "visits" && slices.Equal(r.path, path) {
				return r
			}
		}
		t.Fatalf("missing variables path %v", path)
		return scienceObjectRow{}
	}
	a.toggleScienceObject(p, find())
	h.settleChain()
	col, dates := find(1), find(2)
	if col.item.ChildCount != 120 || col.item.Type != "factor" || dates.item.ChildCount != 120 || dates.item.Type != "Date" {
		t.Fatalf("unsupported typed columns: %+v %+v", col.item, dates.item)
	}
	a.toggleScienceObject(p, col)
	h.settleChain()
	if got := find(1, 1).item; got.Summary != "一般" || got.Type != "factor" || got.ChildCount != 0 {
		t.Fatalf("lost factor label: %+v", got)
	}
	before := s.console
	h.clickLabeled(h.shared("desktop.science.panels.variables"))
	h.typeText("待复查")
	h.settleChain()
	hit := find(1, 120)
	if !hit.found || hit.item.Summary != "待复查" || hit.item.Type != "factor" || v.findMatched != 1 {
		t.Fatalf("wrong search result: %+v, %d matches", hit.item, v.findMatched)
	}
	index := slices.IndexFunc(v.indices, func(i int) bool { return v.rows[i].key == hit.key })
	if index < 0 {
		t.Fatal("matched entry is not visible")
	}
	h.click(center(h.hit(v.tree.RowID(index))))
	h.settleChain()
	old := treeCopyText
	t.Cleanup(func() { treeCopyText = old })
	var copied string
	treeCopyText = func(text string) error { copied = text; return nil }
	h.clickShared("desktop.science.objects.copyExpression")
	if copied != "visits[[1]][[120]]" || s.console != before {
		t.Fatalf("copy changed the console or used a display name: %q", copied)
	}
}
