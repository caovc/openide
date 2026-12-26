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
		f.tab.receiveCatalog(req, nestedRecordReply(g, req))
		analysisPaint(t, d)
		r := g.detail.read
		if r == nil || !r.verified {
			t.Fatal("no verified record")
		}
		line, visible := r.view.RowRect(0)
		complete, selected := false, false
		for _, hit := range d.Snapshot().Hits {
			if hit.ID == g.detail.fields.RowID(5) && hit.Bounds.Height > 0 {
				selected = true
			}
			if hit.Role == gfx.RoleGroup && hit.Label == r.field.Name && hit.Bounds.Y <= line.Y && hit.Bounds.Y+hit.Bounds.Height >= line.Y+line.Height {
				complete = true
			}
		}
		if !visible || !complete || !selected {
			t.Fatalf("nested preview clipped: first line %v, visible %v, complete %v, selection %v", line, visible, complete, selected)
		}
	}
}
