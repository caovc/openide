package workbench

import (
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func enterRecordSearch(t *testing.T, d *app.Driver, g *scienceGrid, query string) {
	t.Helper()
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.record.search"))
	if old := g.detail.search.Text(); old != "" {
		if err := d.SelectText(0, len([]rune(old))); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.Type(query); err != nil {
		t.Fatal(err)
	}
	analysisPaint(t, d)
}

func recordSearchKey(t *testing.T, d *app.Driver, key gfx.Key) {
	t.Helper()
	if err := d.Key(key, 0); err != nil {
		t.Fatal(err)
	}
	analysisPaint(t, d)
}

func TestScienceGridRecordSearchCatalog(t *testing.T) {
	for _, tc := range []struct {
		name  string
		lang  i18n.Language
		sas   bool
		width int
	}{
		{"R", i18n.English, false, 920},
		{"SAS", i18n.Chinese, true, 300},
		{"split", i18n.English, false, 160},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := recordReadFixture(tc.lang, tc.sas, tc.sas)
			g := &f.tab.grid
			origin, query, columns := g.page, gridQuerySnapshot(g.request), g.catalog.columns
			g.catalog.columns = nil
			d, err := app.NewDriver(ui.Configure(f.page, app.Config{Width: tc.width, Height: 620}), nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(d.Close)
			analysisPaint(t, d)
			enterRecordSearch(t, d, g, "#65")
			recordSearchKey(t, d, gfx.KeyEnter)
			if len(f.sent) != 0 || len(g.detail.index.matches) != 0 || g.detail.fields.Selected() != -1 || g.detail.outside {
				t.Fatal("an empty match set claimed a previous selection or triggered a read")
			}
			load := i18n.SharedFormat(tc.lang, "desktop.science.grid.catalog.load", map[string]string{"total": "65"})
			analysisClick(t, d, load)
			if len(f.sent) != 1 || f.sent[0].Op != "schema" || !f.sent[0].Silent || !f.sent[0].StableOnly || f.sent[0].CatalogToken == 0 {
				t.Fatal("missing metadata-only lookup")
			}
			f.tab.receiveCatalog(f.sent[0], datasession.Response{Interrupted: true})
			analysisPaint(t, d)
			if !g.catalog.failed || g.detail.search.Text() != "#65" {
				t.Fatal("failed metadata lookup lost the query")
			}
			analysisClick(t, d, load)
			if len(f.sent) != 2 || f.sent[1].CatalogToken == f.sent[0].CatalogToken {
				t.Fatal("retry reused a request")
			}
			f.tab.receiveCatalog(f.sent[1], datasession.Response{OK: true, Schema: columns})
			analysisPaint(t, d)
			if g.catalog.failed || len(g.detail.index.matches) != 1 || g.detail.index.matches[0].number != 65 || g.detail.outside || g.detail.read != nil {
				t.Fatal("metadata did not resolve the original search or read a value eagerly")
			}
			analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.record.search"))
			recordSearchKey(t, d, gfx.KeyEnter)
			if !g.detail.fields.HasFocus() || !g.detail.outside || g.detail.outsideNumber != 65 || len(f.sent) != 2 {
				t.Fatal("the first Enter must select and focus the off-window result without reading it")
			}
			loadValue := gridScrollHit(t, d, i18n.Shared(tc.lang, "desktop.science.grid.recordRead.load"))
			if loadValue.Bounds.X < 0 || loadValue.Bounds.Right() > float32(tc.width) {
				t.Fatalf("read button clipped: %v", loadValue.Bounds)
			}
			recordSearchKey(t, d, gfx.KeyEnter)
			if len(f.sent) != 3 || f.sent[2].Op != "table" || f.sent[2].Offset != 7 || f.sent[2].Limit != 1 ||
				tc.sas && (len(f.sent[2].PinColumns) != 1 || f.sent[2].PinColumns[0].Column != 65) || !tc.sas && f.sent[2].ColumnOffset != 64 {
				t.Fatalf("unexpected read: %+v", f.sent)
			}
			f.tab.receiveCatalog(f.sent[2], recordReadReply(g, f.sent[2], new("confirmed")))
			analysisPaint(t, d)
			if r := g.detail.read; r == nil || !r.verified || r.value == nil || *r.value != "confirmed" || g.page != origin || g.currentRow() != 7 || g.active != 2 || !sameGridQuery(g.request, query) {
				t.Fatal("off-window search changed the active record")
			}
			enterRecordSearch(t, d, g, "#99")
			if g.detail.outside || g.detail.read != nil || g.detail.fields.Selected() != -1 || g.detail.fields.Label != nil || len(f.sent) != 3 {
				t.Fatal("an empty search retained the previous field")
			}
			analysisClick(t, d, i18n.Shared(g.language, "ui.clear"))
			if g.detail.search.Text() != "" || g.detail.fields.Selected() != 1 || len(g.detail.index.matches) != len(origin.Columns) || len(f.sent) != 3 {
				t.Fatal("clearing did not restore the loaded column list")
			}
		})
	}
}

func TestScienceGridRecordSearchKeyboard(t *testing.T) {
	f := recordReadFixture(i18n.English, false, false)
	g := &f.tab.grid
	d := f.driver(t)
	enterRecordSearch(t, d, g, "score")
	if g.detail.fields.Selected() != 0 || !strings.Contains(g.detail.fields.Label(0), "#2") || !strings.Contains(g.detail.fields.Label(1), "#65") {
		t.Fatal("duplicate names lost their absolute column numbers")
	}
	recordSearchKey(t, d, gfx.KeyEnter)
	recordSearchKey(t, d, gfx.KeyDown)
	if !g.detail.outside || g.detail.outsideNumber != 65 || len(f.sent) != 0 {
		t.Fatal("keyboard selection read beyond the current window")
	}
	recordSearchKey(t, d, gfx.KeyUp)
	if g.detail.outside || g.active != 2 || len(f.sent) != 0 {
		t.Fatal("keyboard return did not reuse the loaded field")
	}
	// The previous search selected index 0. A new field at the same list
	// index must remain selectable by a single pointer click.
	selectRecordField(t, d, g, 65)
	if !g.detail.outside || g.detail.outsideNumber != 65 || len(f.sent) != 0 {
		t.Fatal("same-index click kept the previous record field")
	}
	enterRecordSearch(t, d, g, "#3")
	recordSearchKey(t, d, gfx.KeyEnter)
	if g.active != 3 || g.detail.outside || len(f.sent) != 0 || g.currentRow() != 7 {
		t.Fatal("Enter did not focus a loaded match")
	}
}

func TestScienceGridRecordSearchProjected(t *testing.T) {
	f := projectedPinGrid(i18n.English, false)
	g := &f.tab.grid
	g.startCells(0, 1, false)
	g.showDetail()
	d := f.driver(t)
	enterRecordSearch(t, d, g, "#34")
	recordSearchKey(t, d, gfx.KeyEnter)
	if g.active != 3 || g.detail.outside || g.detail.fields.Selected() != 0 || len(f.sent) != 0 {
		t.Fatal("a loaded reference was treated as an off-window value")
	}
	if value, ok := g.currentCell(); !ok || value != "confirmed" {
		t.Fatal("selected a stale projected value")
	}
	analysisClick(t, d, i18n.Shared(g.language, "ui.clear"))
	if g.detail.fields.Selected() != 2 || g.detail.index.position(34) != 2 || g.detail.index.position(32) != 3 {
		t.Fatal("pinned record fields were reordered by absolute number")
	}
}
