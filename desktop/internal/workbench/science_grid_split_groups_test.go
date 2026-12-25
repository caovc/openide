package workbench

import (
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
)

// Both editors expose the same labels. Use the hit in the intended pane,
// never the last global match from the other visible grid.
func clickGridPane(t *testing.T, h *harness, g *scienceGrid, key string) {
	t.Helper()
	label := h.shared(key)
	for _, hit := range h.driver.Snapshot().Hits {
		at := center(hit.Bounds)
		if hit.IsLabel || hit.Disabled || hit.Label != label || at.X < g.body.X || at.X > g.body.Right() || at.Y >= g.body.Y {
			continue
		}
		h.sendClick(at)
		h.frames()
		return
	}
	t.Fatalf("no visible %q in %s at %v", label, g.page.Name, g.body)
}

func openGridSplit(t *testing.T, h *harness, sas bool) (*scienceGrid, *scienceGrid) {
	t.Helper()
	a, p := h.app, h.app.project
	s := &p.science
	t.Cleanup(func() { a.closeScience(p) })
	s.provider = &integrations.R
	if sas {
		s.provider = &integrations.SAS
	}
	show := func(name string) *scienceTableTab {
		t.Helper()
		table := gridFindData(8)
		table.Name, table.QueryVersion, table.SourceTotal = name, 1, new(8)
		req := datasession.Request{Op: "table", Name: name, SortColumn: 1, ColumnLimit: 30, Limit: 100}
		if !a.showScienceTable(p, nil, table, req) {
			t.Fatal("could not display", name)
		}
		return s.tables.recent
	}
	left := show("west")
	right := show("east")
	group := p.docs.group
	a.dropTab(right.member, dropTarget{kind: dropSplit, group: group, edge: edgeRight})
	h.redraw()
	h.frames()
	l, r := &left.grid, &right.grid
	if editorGroups(p) != 2 || p.selectedScienceTable(group) != left || p.selectedScienceTable(p.docs.group) != right ||
		l.body.Width <= 0 || r.body.Width <= 0 || l.body.Right() > r.body.X || s.client != nil {
		t.Fatalf("missing independent split: left=%v right=%v", l.body, r.body)
	}
	clickGridPane(t, h, l, gridSummaryCollapse)
	find := func(g *scienceGrid, pinyin, city string) {
		t.Helper()
		clickGridPane(t, h, g, "desktop.science.grid.find.toggle")
		if err := h.driver.Compose(pinyin); err != nil {
			t.Fatal(err)
		}
		h.frames()
		if !g.find.open || !g.find.field.GetEditor().CompositionActive() || g.find.key.query != "" {
			t.Fatalf("composition skipped or searched in %s", g.page.Name)
		}
		if err := h.driver.Type(city); err != nil {
			t.Fatal(err)
		}
		awaitGridFind(t, h.driver, g)
	}
	find(l, "shang", "上海")
	find(r, "bei", "北京")
	return l, r
}

func checkSplitFindVisible(t *testing.T, g *scienceGrid) {
	t.Helper()
	r, ok := g.cellRect(g.currentRow(), g.active)
	left := g.body.X + g.pinnedWidth()
	if !ok || r.X < left-1 || r.X+min(r.Width, g.body.Right()-left) > g.body.Right()+1 ||
		r.Y < g.body.Y+g.headerHeight()-1 || r.Bottom() > g.body.Bottom()+1 {
		t.Fatalf("current match in %s was clipped after resize: cell %v, body %v, left %v", g.page.Name, r, g.body, left)
	}
}

func TestScienceGridSplitGroups(t *testing.T) {
	for _, name := range []string{"R", "SAS"} {
		t.Run(name, func(t *testing.T) {
			sas := name == "SAS"
			h := newHarness(t, &testKernel{Client: core.NewClient()})
			h.open(t.TempDir())
			l, r := openGridSplit(t, h, sas)
			for _, width := range []int{1440, minWindowWidth, 1280} {
				if err := h.driver.Resize(width, 690); err != nil {
					t.Fatal(err)
				}
				h.redraw()
				h.frames()
				checkSplitFindVisible(t, l)
				checkSplitFindVisible(t, r)
				if !l.summaryCollapsed || r.summaryCollapsed || !l.find.open || !r.find.open || l.find.total != 2 || r.find.total != 1 ||
					l.currentRow() != 4 || r.currentRow() != 2 || l.active != 2 || r.active != 2 || l.body.Right() > r.body.X || h.app.project.science.client != nil {
					t.Fatalf("grid commands crossed a split at %d: left %v, right %v", width, l.body, r.body)
				}
			}
			if err := h.driver.Key(gfx.KeyEscape, 0); err != nil {
				t.Fatal(err)
			}
			h.frames()
			if r.find.open || !l.find.open || l.currentRow() != 4 || !l.summaryCollapsed {
				t.Fatal("Escape affected the wrong editor")
			}
			clickGridPane(t, h, l, gridSummaryExpand)
			if l.summaryCollapsed || r.summaryCollapsed || r.find.open || !l.find.open || h.app.project.science.client != nil {
				t.Fatal("expanding one summary affected the other editor or started a session")
			}
		})
	}
}
