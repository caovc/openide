package workbench

import (
	"slices"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func profileHeaderMenu(t *testing.T, d *app.Driver, g *scienceGrid, column int) {
	t.Helper()
	r, ok := g.headerRect(column)
	if !ok {
		t.Fatalf("missing header %d", column)
	}
	if err := d.ClickButton(r.X+18, center(r).Y, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	analysisPaint(t, d)
	if m := g.cells.menu; m == nil || !m.open || m.row != -1 || m.column != column {
		t.Fatalf("wrong header menu: %+v", m)
	}
}

func TestScienceGridProfileHeader(t *testing.T) {
	for _, tc := range []struct {
		name    string
		sas     bool
		lang    i18n.Language
		missing int
	}{{"R", false, i18n.English, 1}, {"SAS", true, i18n.Chinese, 2}} {
		t.Run(tc.name, func(t *testing.T) {
			page := gridQualityPage([]datasession.Column{
				{Name: "arm", Type: "character"}, {Name: "score", Type: "character"}, {Name: "score", Type: "character"},
			}, [][]*string{{new("A"), new("x"), new(" ")}, {new("B"), new("y"), nil}, {new("C"), new("z"), new("ok")}})
			page.ColumnOffset, page.TotalColumns, page.QueryVersion, page.SourceTotal = 30, 33, 1, new(3)
			if tc.sas {
				page.Columns[2].Name = "status"
			}
			f := newAnalysisGrid(page, datasession.Request{ColumnOffset: 30}, tc.lang, tc.sas)
			if tc.sas {
				f.app.project.science.provider = &integrations.SAS
			}
			g := &f.tab.grid
			g.toggleFrozenColumn(3)
			g.startCells(1, 1, false)
			d := f.driver(t)
			profileHeaderMenu(t, d, g, 3)
			analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.analysis.summary"))
			p := g.overview.profile
			if p == nil || p.absolute != 33 || p.local != 2 || p.rows != 3 || p.valid != 3-tc.missing || p.missing != tc.missing || p.loadedSAS != tc.sas {
				t.Fatal("profile did not use the selected field and its provider")
			}
			if g.overview.search.Text() != "#33" || g.active != 1 || !slices.Equal(g.selectedFields().rows, []int{1}) || len(f.sent) != 0 {
				t.Fatal("opening statistics changed the selection or reread the table")
			}
			analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.profile.back"))
			if !slices.Equal(g.overview.matches, []int{2}) {
				t.Fatalf("back opened the wrong duplicate field: %v", g.overview.matches)
			}
			if err := d.Key(gfx.KeyEnter, 0); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
			analysisPaint(t, d)
			if g.overview.open || g.cells.menu != nil || g.active != 3 || g.selected.Len() != 3 || len(f.sent) != 0 || d.Snapshot().Focused != g.state.Rows().At(0) {
				t.Fatal("choosing the column restored the old selection or focus")
			}
		})
	}
}

func TestScienceGridProfileHeaderKeys(t *testing.T) {
	g, cfg := gridFindPage(t, i18n.English, false, 8, 860)
	g.toggleFrozenRow(5)
	cfg.Height = 620
	d, err := app.NewDriver(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	analysisPaint(t, d)
	r, ok := g.frozenCellRect(3)
	if !ok {
		t.Fatal("missing frozen cell")
	}
	if err := d.Click(center(r).X, center(r).Y); err != nil {
		t.Fatal(err)
	}
	analysisPaint(t, d)
	open := func() {
		t.Helper()
		if err := d.Key(gfx.KeyF10, ui.Ctrl|ui.Shift); err != nil {
			t.Fatal(err)
		}
		analysisPaint(t, d)
		analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.analysis.summary"))
		if p := g.overview.profile; p == nil || p.absolute != 3 || p.valid != 8 || p.field.Name != "region" {
			t.Fatal("wrong keyboard target")
		}
	}
	open()
	if err := d.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	analysisPaint(t, d)
	analysisPaint(t, d)
	if g.overview.open || g.cells.menu != nil || g.currentRow() != 5 || g.active != 3 || d.Snapshot().Focused != g.frozenCells.At(3) {
		t.Fatalf("original cell lost on dismissal: %v", d.Snapshot().Focused)
	}
	open()
	analysisClick(t, d, gridProfileSelectLabel(g.language, 4))
	analysisPaint(t, d)
	if g.overview.open || g.cells.menu != nil || g.active != 3 || !slices.Equal(g.selectedFields().rows, []int{0, 1, 4, 5}) || d.Snapshot().Focused != g.state.Rows().At(0) {
		t.Fatalf("selecting a category restored the previous focus: %v", d.Snapshot().Focused)
	}
}

func TestScienceGridProfileHeaderRead(t *testing.T) {
	f := scoreAnalysisGrid(i18n.English, false)
	g := &f.tab.grid
	d := f.driver(t)
	profileHeaderMenu(t, d, g, 2)
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.analysis.summary"))
	if len(f.sent) != 1 || f.sent[0].Op != "columnProfile" || f.sent[0].ProfileColumn != 2 || len(f.sent[0].Filters) != 1 {
		t.Fatalf("expected one matching read: %+v", f.sent)
	}
	f.reply(t, d, analysisScoreReply)
	if p := g.overview.profile; p == nil || p.rows != 3 || p.remote != nil {
		t.Fatal("background read replaced the loaded counts")
	}
	analysisClick(t, d, gridProfileScopeLabel(g.language, gridProfileScopeMatches))
	if p := g.overview.profile; p == nil || p.valid != 8 || len(f.sent) != 1 {
		t.Fatal("matching scope did not reuse the accepted response")
	}
}

func TestScienceGridProfileHeaderProjected(t *testing.T) {
	f := projectedPinGrid(i18n.English, false)
	g := &f.tab.grid
	d := f.driver(t)
	profileHeaderMenu(t, d, g, 3)
	gridScrollHit(t, d, g.referenceLabel(3))
	for _, h := range d.Snapshot().Hits {
		if h.Label == i18n.Shared(g.language, "desktop.science.grid.analysis.summary") {
			t.Fatal("off-window projection offered a local profile")
		}
	}
}
