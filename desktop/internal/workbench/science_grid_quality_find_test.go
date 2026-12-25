package workbench

import (
	"slices"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
)

func TestScienceGridQualityFind(t *testing.T) {
	for _, tc := range []struct {
		name   string
		width  int
		kept   []int
		column int
		rows   []int
	}{
		{"same hidden field", 320, []int{1, 2}, 3, []int{2, 5}},
		{"other hidden field", 860, []int{1, 2}, 5, []int{2, 5}},
		{"visible field", 320, []int{1, 2, 5}, 5, []int{2}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g, cfg := gridFindPage(t, i18n.English, false, 8, tc.width)
			g.page.Rows[2][tc.column-1], g.page.Rows[5][tc.column-1] = nil, nil
			g.hideOtherColumns(tc.kept)
			g.toggleFrozenRow(2)
			g.startCells(1, 2, false)
			d, err := app.NewDriver(cfg, nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(d.Close)
			analysisPaint(t, d)
			find := i18n.Shared(g.language, "desktop.science.grid.find.toggle")
			analysisClick(t, d, find)
			if err := d.Type("East"); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
			if !g.find.open || g.find.reveal != 3 || g.active != 3 {
				t.Fatal("expected Find to temporarily reveal region")
			}
			anchor := g.find.gridFindSession
			analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.overview"))
			quality := i18n.Shared(g.language, "desktop.science.grid.quality.open")
			analysisClick(t, d, quality)
			analysisClick(t, d, i18n.Shared(g.language, qualitySelectAll))
			if g.jumpQualityMissing(0) {
				t.Fatal("unexpected missing station")
			}
			analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.profile.back"))
			if !g.find.open || g.find.gridFindSession != anchor || !g.columnShown(3) || g.currentRow() != 0 || g.active != 3 {
				t.Fatal("leaving without choosing a cell lost the active search")
			}
			analysisClick(t, d, quality)
			if len(tc.rows) > 1 {
				analysisClick(t, d, i18n.Shared(g.language, qualitySelectAll))
			}
			analysisClick(t, d, "2/8")
			check := func() {
				t.Helper()
				if g.find.open || g.find.gridFindSession != nil || g.active != tc.column || g.currentRow() != 2 ||
					!g.columnShown(tc.column) || g.columnShown(3) != (tc.column == 3) || g.columnShown(4) ||
					d.Snapshot().Focused != g.frozenCells.At(tc.column) {
					t.Fatalf("retained wrong target after jump: %d/%d, layout %v, focus %v", g.currentRow(), g.active, g.display, d.Snapshot().Focused)
				}
				rect, ok := g.headerRect(tc.column)
				if !ok || rect.X >= g.body.Right() || rect.Right() <= g.body.X+g.pinnedWidth() {
					t.Fatalf("destination outside viewport: header %v, viewport %v", rect, g.body)
				}
				fields := g.selectedFields()
				fields.markMissing = true
				data, err := fields.encode(t.Context(), ',', true, false)
				want := g.page.Columns[tc.column-1].Name + "\n" + strings.Repeat("<NA>\n", len(tc.rows))
				if err != nil || data != want || !slices.Equal(fields.rows, tc.rows) {
					t.Fatalf("selected rows %v exported %q: %v", fields.rows, data, err)
				}
			}
			check()
			analysisClick(t, d, find)
			if err := d.Key(gfx.KeyEscape, 0); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
			check()
		})
	}
}

func TestScienceGridOverviewEndsFind(t *testing.T) {
	g, cfg := gridFindPage(t, i18n.Chinese, true, 8, 760)
	g.hideOtherColumns([]int{1, 2})
	d, err := app.NewDriver(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	analysisPaint(t, d)
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.find.toggle"))
	if err := d.Type("East"); err != nil {
		t.Fatal(err)
	}
	analysisPaint(t, d)
	if !g.find.open || g.find.reveal != 3 {
		t.Fatal("expected a temporarily visible region")
	}
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.overview"))
	if err := d.Type("status"); err != nil {
		t.Fatal(err)
	}
	analysisPaint(t, d)
	analysisClick(t, d, g.selectColumnLabel())
	if g.find.open || g.find.gridFindSession != nil || g.active != 5 || !g.columnShown(5) || g.columnShown(3) || g.columnShown(4) {
		t.Fatalf("schema selection kept a temporary reveal: %v", g.display)
	}
	if text, err := g.selectionTSV(); err != nil || text != strings.Repeat("Verified\n", 7)+"Pending" {
		t.Fatalf("wrong column selection %q: %v", text, err)
	}
}
