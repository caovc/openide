package workbench

import (
	"strconv"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestScienceGridFrozenRowJump(t *testing.T) {
	const lang = i18n.English
	f := scienceGridScrollPage(lang, false, 200)
	g := &f.grid
	complete := *g.page
	complete.Total = len(complete.Rows)
	g.accept(&complete, g.request, lang)
	g.setContinuous(true)
	g.toggleFrozenRow(1)
	d, err := app.NewDriver(ui.Configure(f.page, app.Config{Width: 620, Height: 385}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	analysisPaint(t, d)
	jump := func(to, want int) {
		t.Helper()
		analysisClick(t, d, g.rowJump.label)
		if err := d.Type(strconv.Itoa(to)); err != nil {
			t.Fatal(err)
		}
		if err := d.Key(gfx.KeyEnter, 0); err != nil {
			t.Fatal(err)
		}
		analysisPaint(t, d)
		if g.frozenRow != 2 || g.scrollTopRow()+1 != want || len(f.sent) != 0 {
			t.Fatalf("jump to row %d with row 2 pinned reached row %d, pin %d, requests %d", to, g.scrollTopRow()+1, g.frozenRow, len(f.sent))
		}
	}
	jump(90, 90)
	jump(2, 90)
	jump(1, 1)
	jump(90, 90)
	analysisClick(t, d, i18n.Shared(lang, "desktop.scienceGrid.nextColumns"))
	if len(f.sent) != 1 || f.sent[0].Offset != 89 || f.sent[0].ColumnOffset != 5 || f.sent[0].SortColumn != 1 {
		t.Fatalf("column page lost the visible record: %+v", f.sent)
	}
}

func TestScienceGridFrozenRowCatalog(t *testing.T) {
	tab, cols := gridCatalogFixture(i18n.English)
	g := &tab.grid
	g.catalog.columns = cols
	g.setContinuous(false)
	g.toggleFrozenRow(1)
	offset := 3*g.rowHeight() + 7
	g.state.Scroll.Offset = offset
	req, ok := g.catalogJump(64)
	if !ok || req.Offset != 0 || req.ColumnOffset != 64 || g.scrollTopRow() != 4 {
		t.Fatalf("unexpected jump %+v", req)
	}
	next := *g.page
	next.ColumnOffset, next.Columns = 64, cols[64:]
	next.Rows = make([][]*string, next.Total)
	for i := range next.Rows {
		value := strconv.Itoa(65001 + i)
		next.Rows[i] = []*string{&value}
	}
	tab.receiveCatalog(req, datasession.Response{OK: true, Table: &next})
	g.acceptArrivedPage(tab, i18n.English)
	if g.page != &next || g.frozenRow != 2 || g.currentRow() != 4 || g.active != 1 || g.Cell(g.currentRow(), 1) != "65005" || g.state.Scroll.Offset != offset {
		t.Fatalf("column jump selected record %d, pin %d, scroll %v", g.currentRow()+1, g.frozenRow, g.state.Scroll.Offset)
	}
}

// The next horizontal window may evict the pin or keep it on either
// side of the first visible record. Preserve that record and sub-row offset.
func TestScienceGridFrozenRowScrollColumns(t *testing.T) {
	for _, pin := range []int{2, 12, 28} {
		t.Run(strconv.Itoa(pin), func(t *testing.T) {
			tab := newWideScrollTab()
			g := &tab.grid
			g.toggleFrozenRow(pin - 1)
			const extra = 7
			g.state.Scroll.Offset = float32(g.tableSlot(20))*g.rowHeight() + extra
			g.state.Scroll.OffsetX = g.state.Scroll.MaxX()
			req, ok := g.nextScrollRows()
			if !ok || req.Offset != 8 || req.ColumnOffset != 30 || wideID(g) != "case-21" {
				t.Fatalf("unexpected request %+v", req)
			}
			tab.receiveScrollRows(req, datasession.Response{OK: true, Table: wideScrollPart(req, 400, 65)})
			g.acceptArrivedPage(tab, i18n.English)
			wantPin := pin
			if pin <= req.Offset {
				wantPin = 0
			}
			want := float32(g.tableSlot(20-req.Offset))*g.rowHeight() + extra
			if g.page.ColumnOffset != 30 || g.frozenRow != wantPin || wideID(g) != "case-21" || g.state.Scroll.Offset != want || g.parkY != want {
				t.Fatalf("record %q after column scroll, pin %d, offset %v, parked %v, want %v", wideID(g), g.frozenRow, g.state.Scroll.Offset, g.parkY, want)
			}
		})
	}
}
