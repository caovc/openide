package workbench

import (
	"testing"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/gfx"
)

func TestScienceGridClippedHeader(t *testing.T) {
	for _, lang := range []i18n.Language{i18n.English, i18n.Chinese} {
		f := gridCompactStatusFixture(lang, lang == i18n.English, lang == i18n.Chinese)
		g := &f.tab.grid
		// A find jump to the last column reveals its right edge. The first
		// header then has just 40 logical pixels beside the fixed row index.
		g.widths = []float32{0, 102, 120, 116}
		d := f.driver(t)
		if err := d.Resize(320, 480); err != nil {
			t.Fatal(err)
		}
		analysisPaint(t, d)
		analysisPaint(t, d)
		var title gfx.Rect
		check := func(remaining int, wantRank bool) {
			t.Helper()
			g.state.Scroll.ScrollToX(g.columns[1].Width - float32(remaining))
			analysisPaint(t, d)
			analysisPaint(t, d)
			rect := g.headings[1].rect
			left := g.body.X + g.pinnedWidth()
			found, rank := false, false
			for _, item := range d.Snapshot().Texts {
				b := item.Bounds
				if b.Y < rect.Y || b.Y >= rect.Y+rect.Height || b.X >= rect.Right() {
					continue
				}
				switch item.Value {
				case "id":
					if b.X < left || b.Right() > rect.Right()-26 || b.Width <= 0 {
						t.Fatalf("caption extends outside the visible sort target at %d: %+v, left %.1f header %+v", remaining, b, left, rect)
					}
					found = true
					title = b
				case "2":
					rank = true
					if b.X < left || b.Right() > rect.Right()-26 {
						t.Fatalf("clipped sort priority: %+v", b)
					}
				}
			}
			if !found || rank != wantRank || g.headings[1].rank != "2" || g.headings[1].direction != gfx.SortAscending {
				t.Fatalf("visible %dpx, first header %+v, left %.1f, id visible=%v rank visible=%v", remaining, rect, left, found, rank)
			}
			for _, hit := range d.Snapshot().Hits {
				if hit.Role == gfx.RoleColumnHeader && hit.Label == "id" && hit.Sort == gfx.SortAscending && hit.Description == g.headings[1].hint {
					return
				}
			}
			t.Fatal("compact caption lost its accessible sort direction")
		}
		check(102, true)
		check(75, true)
		check(40, false)
		// The compact drawing must not relocate the column itself, change
		// the meaning of a click, or send a request while scrolling.
		if len(f.sent) != 0 {
			t.Fatal("scrolling submitted a query")
		}
		at := center(title)
		if err := d.Click(at.X, at.Y); err != nil {
			t.Fatal(err)
		}
		analysisPaint(t, d)
		if len(f.sent) != 1 || f.sent[0].SortColumn != 1 || len(f.sent[0].SortKeys) != 0 {
			t.Fatal("caption did not sort the original field")
		}
		rect := g.headings[1].rect
		if err := d.Click(rect.Right()-15, rect.Y+15); err != nil {
			t.Fatal(err)
		}
		analysisPaint(t, d)
		if !g.open || len(g.filters) == 0 || g.filters[len(g.filters)-1].Column != 1 || len(f.sent) != 1 {
			t.Fatal("filter button did not target the first column")
		}
	}
}
