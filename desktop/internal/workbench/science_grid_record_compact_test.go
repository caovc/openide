package workbench

import (
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func nestedRecordMatches(t *testing.T, f *analysisGrid, d *app.Driver) datasession.Request {
	t.Helper()
	g := &f.tab.grid
	for i := 59; i < 64; i++ {
		g.catalog.columns[i] = g.catalog.columns[64]
	}
	enterRecordSearch(t, d, g, "随访分数")
	recordSearchKey(t, d, gfx.KeyEnter)
	recordSearchKey(t, d, gfx.KeyEnd)
	if len(g.detail.index.matches) != 6 || !g.detail.outside || g.detail.outsideNumber != 65 || len(f.sent) != 0 {
		t.Fatal("the last of six matches was not selected")
	}
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.recordRead.loadSummary"))
	if len(f.sent) != 1 || f.sent[0].ColumnOffset != 64 {
		t.Fatal("nested field not read by absolute position")
	}
	return f.sent[0]
}

func checkNestedMatchVisible(t *testing.T, d *app.Driver, g *scienceGrid) {
	t.Helper()
	var list, row gfx.Rect
	selected := false
	for _, hit := range d.Snapshot().Hits {
		if hit.Role == gfx.RoleListBox && hit.Label == i18n.Shared(g.language, "desktop.scienceGrid.fields") {
			list = hit.Bounds
		}
		if hit.Role == gfx.RoleOption && hit.ID == g.detail.fields.RowID(5) {
			row, selected = hit.Bounds, hit.Selected
		}
	}
	if !selected || g.detail.fields.Selected() != 5 || row.Width <= 0 || row.Height < 23 || row.Y < list.Y-0.5 || row.Bottom() > list.Bottom()+0.5 || row.X >= list.Right() || row.Right() <= list.X {
		t.Fatalf("selected column #65 not visible, list %v, row %v, selected %v, index %d", list, row, selected, g.detail.fields.Selected())
	}
}

func TestScienceGridRecordCompact(t *testing.T) {
	for _, lang := range []i18n.Language{i18n.English, i18n.Chinese} {
		f := nestedRecordFixture(lang, lang == i18n.English)
		g := &f.tab.grid
		d, err := app.NewDriver(ui.Configure(f.page, app.Config{Width: 300, Height: 480}), nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(d.Close)
		analysisPaint(t, d)
		req := nestedRecordMatches(t, f, d)
		f.app.receiveScienceFor(f.app.project, req, nestedRecordReply(g, req), nil, f.tab)
		if err := d.Move(1, 1); err != nil {
			t.Fatal(err)
		}
		analysisPaint(t, d)
		r := g.detail.read
		if r == nil || !r.verified {
			t.Fatal("no verified record")
		}
		line, visible := r.view.RowRect(0)
		checkNestedMatchVisible(t, d, g)
		complete := false
		for _, hit := range d.Snapshot().Hits {
			if hit.Role == gfx.RoleGroup && hit.Label == r.field.Name && hit.Bounds.Y <= line.Y && hit.Bounds.Y+hit.Bounds.Height >= line.Y+line.Height {
				complete = true
			}
		}
		if !visible || !complete {
			t.Fatalf("nested preview clipped: first line %v, visible %v, complete %v", line, visible, complete)
		}
	}
}
