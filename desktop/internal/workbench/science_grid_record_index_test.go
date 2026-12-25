package workbench

import (
	"slices"
	"strconv"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func wideRecordFixture() *analysisGrid {
	const shown = 30
	cols := wideOverviewColumns()
	cols[len(cols)-1].Label = "末次追踪"
	page := &datasession.Table{Name: "wide", Total: 2, Columns: slices.Clone(cols[:shown]), TotalColumns: len(cols), Rows: make([][]*string, 2)}
	for row := range page.Rows {
		page.Rows[row] = make([]*string, shown)
		for i := range page.Rows[row] {
			value := strconv.Itoa((i+1)*1000 + row + 1)
			page.Rows[row][i] = &value
		}
	}
	f := newAnalysisGrid(page, datasession.Request{Op: "table", Name: page.Name, Limit: 100, ColumnLimit: shown}, i18n.English, false)
	g := &f.tab.grid
	g.catalog.columns = cols
	g.startCells(1, 2, false)
	return f
}

func TestScienceGridRecordIndexedSearch(t *testing.T) {
	f := wideRecordFixture()
	g := &f.tab.grid
	if g.detail.index.matches != nil {
		t.Fatal("ordinary grid navigation initialized a closed inspector")
	}
	g.showDetail()
	d := f.driver(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		analysisPaint(t, d)
	}
	click := func(key string) {
		t.Helper()
		analysisClick(t, d, i18n.Shared(g.language, key))
	}
	const search = "desktop.science.grid.record.search"
	click(search)
	must(d.Type("study"))
	index := &g.detail.index
	if len(index.matches) != gridCatalogLimit || g.recordField(index.matches[1]).Value != "2002" {
		t.Fatal("record search did not use the full catalog")
	}
	first := &index.matches[0]
	click("desktop.science.grid.record.previous")
	if g.currentRow() != 0 || &index.matches[0] != first || g.recordField(index.matches[1]).Value != "2001" {
		t.Fatal("moving one record rebuilt the index or retained the previous value")
	}
	click(search)
	must(d.SelectText(0, 5))
	must(d.Compose("zhuizong"))
	if len(index.matches) != gridCatalogLimit || index.query != "study" {
		t.Fatal("the field list changed during IME composition")
	}
	must(d.Type("追踪"))
	if len(index.matches) != 1 || index.matches[0].number != gridCatalogLimit || g.recordField(index.matches[0]).Loaded {
		t.Fatal("committed label search loaded an off-window value")
	}
	replacement := slices.Clone(g.catalog.columns)
	replacement[len(replacement)-1].Label, replacement[55].Label = "", "追踪"
	g.catalog.columns = replacement
	analysisPaint(t, d)
	if len(index.matches) != 1 || index.matches[0].number != 56 || len(f.sent) != 0 {
		t.Fatal("a new dictionary retained the old match or triggered a read")
	}
	click("desktop.scienceGrid.close")
	if g.inspecting || g.currentRow() != 1 || g.active != 2 || g.detail.index.matches != nil || g.detail.index.schema != nil ||
		g.detail.lines != nil || g.detail.read != nil || g.detail.fields.Label != nil || g.detail.search.Text() != "" {
		t.Fatal("closing the record retained its text, list, or search")
	}
}

func BenchmarkScienceGridRecordWide(b *testing.B) {
	for _, mode := range []string{"closed", "visible", "focus"} {
		b.Run(mode, func(b *testing.B) {
			f := wideRecordFixture()
			g := &f.tab.grid
			if mode != "closed" {
				g.showDetail()
				g.detail.search.SetText("study")
				if len(g.recordMatches()) != gridCatalogLimit {
					b.Fatal("partial dictionary")
				}
			}
			total := 0
			b.ReportAllocs()
			for b.Loop() {
				if mode == "visible" {
					for _, m := range g.recordMatches()[:8] {
						field := g.recordField(m)
						total += field.Number + len(field.Value)
					}
				} else {
					g.focusColumn(26-g.active, true)
				}
			}
			if mode == "visible" && total == 0 || mode == "closed" && g.detail.index.matches != nil {
				b.Fatal("lost fields or built a list while closed")
			}
		})
	}
}

// Route arrow keys through the actual list. Its visible window is only a
// few fields even when every column in the source dictionary matches.
func BenchmarkScienceGridRecordUI(b *testing.B) {
	f := wideRecordFixture()
	g := &f.tab.grid
	g.showDetail()
	g.detail.search.SetText("study")
	d, err := app.NewDriver(ui.Configure(f.page, app.Config{Width: 1120, Height: 660}), nil)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(d.Close)
	if err := d.Pump(); err != nil {
		b.Fatal(err)
	}
	for _, hit := range d.Snapshot().Hits {
		if !hit.IsLabel && hit.ID == g.detail.fields.RowID(0) {
			at := center(hit.Bounds)
			if err := d.Click(at.X, at.Y); err != nil {
				b.Fatal(err)
			}
			break
		}
	}
	key := func(k gfx.Key, want int) {
		if err := d.Key(k, 0); err != nil {
			b.Fatal(err)
		}
		if err := d.Pump(); err != nil {
			b.Fatal(err)
		}
		if g.active != want {
			b.Fatalf("keyboard chose field %d, want %d", g.active, want)
		}
	}
	b.ReportAllocs()
	for b.Loop() {
		key(gfx.KeyDown, 2)
		key(gfx.KeyUp, 1)
	}
	if !g.inspecting || len(f.sent) != 0 || g.currentRow() != 1 {
		b.Fatal("keyboard navigation left the current record")
	}
}
