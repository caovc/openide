package workbench

import (
	"strconv"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/uistyle"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

type scienceGridScrollFrame struct {
	grid scienceGrid
	page *ui.Page
	busy bool
	sent []datasession.Request
}

func scienceGridScrollPage(lang i18n.Language, dark bool, count int) *scienceGridScrollFrame {
	a := &App{systemLanguage: lang}
	if dark {
		a.theme, a.colors = darkLook()
	} else {
		a.theme, a.colors = lightLook()
	}
	f := &scienceGridScrollFrame{}
	table := scienceGridMenuPage()
	rows := table.Rows
	table.Total, table.TotalColumns = 10000, 32
	table.Rows = make([][]*string, count)
	table.RowNames = nil
	for i := range table.Rows {
		table.Rows[i] = rows[i%len(rows)]
	}
	f.grid.accept(table, datasession.Request{Limit: 100, ColumnLimit: 5, SortColumn: 1}, lang)
	f.grid.setContinuous(false)
	f.page = ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
		a.scienceGridPage(c, &f.grid, f.busy, func(req datasession.Request) { f.sent = append(f.sent, req) })
	}})
	return f
}

func gridScrollHit(t *testing.T, d *app.Driver, label string) gfx.Hit {
	t.Helper()
	for _, h := range d.Snapshot().Hits {
		if !h.IsLabel && h.Label == label {
			return h
		}
	}
	t.Fatalf("grid control %q is missing", label)
	return gfx.Hit{}
}

func TestScienceGridScrollControls(t *testing.T) {
	const lang = i18n.English
	for _, width := range []int{260, 420, 840} {
		t.Run(strconv.Itoa(width), func(t *testing.T) {
			f := scienceGridScrollPage(lang, false, 200)
			g := &f.grid
			d, err := app.NewDriver(ui.Configure(f.page, app.Config{Width: width, Height: 375}), nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(d.Close)
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			hit := func(label string) gfx.Hit { t.Helper(); return gridScrollHit(t, d, label) }
			click := func(label string) {
				t.Helper()
				p := center(hit(label).Bounds)
				must(d.Click(p.X, p.Y))
				must(d.Pump())
			}
			must(d.Pump())
			toggle := i18n.Shared(lang, "desktop.science.grid.scroll.toggle")
			before := g.rowJump.label
			click(toggle)
			if !g.continuous || !hit(toggle).Checked || len(f.sent) != 0 || before == g.rowJump.label {
				t.Fatal("enabling continuous mode should keep the visible page and relabel its range")
			}
			rows := i18n.SharedFormat(lang, "desktop.science.grid.scroll.loaded", map[string]string{"first": "1", "last": "200", "total": "10000"})
			rowHit, colHit := hit(rows), hit(g.columnJump.label)
			if rowHit.Bounds.Width < 32 || colHit.Bounds.Width < 32 || rowHit.Bounds.Right() > float32(width) || colHit.Bounds.Right() > float32(width) ||
				rowHit.Bounds.Y == colHit.Bounds.Y && rowHit.Bounds.Right() > colHit.Bounds.X {
				t.Fatalf("inaccessible jumps in %d px: %+v and %+v", width, rowHit.Bounds, colHit.Bounds)
			}
			click(rows)
			must(d.Type("345"))
			must(d.Key(gfx.KeyEnter, 0))
			must(d.Pump())
			if len(f.sent) != 1 || f.sent[0].Offset != 344 || f.sent[0].SortColumn != 1 || f.sent[0].ScrollRows {
				t.Fatalf("jump did not request a manual page: %+v", f.sent)
			}
			// Page changes are accepted separately, so the original window
			// remains scrollable while the fixture has not supplied a reply.
			g.state.Scroll.ScrollTo(67 * g.rowHeight())
			must(d.Resize(width, 380))
			must(d.Pump())
			click(toggle)
			if g.continuous || hit(toggle).Checked || len(f.sent) != 2 || f.sent[1].Offset != 67 || f.sent[1].Limit != 100 || g.rowJump.label != before {
				t.Fatalf("return to manual pages: mode %v, label %q, requests %+v", g.continuous, g.rowJump.label, f.sent)
			}
		})
	}
}

func TestScienceGridScrollRetry(t *testing.T) {
	// This short window keeps its lower edge visible through the retry.
	f := scienceGridScrollPage(i18n.Chinese, true, 5)
	g := &f.grid
	g.setContinuous(true)
	g.scrollError = "Connection failed\r\n" + strings.Repeat("错误", 90)
	f.busy = true
	d, err := app.NewDriver(ui.Configure(f.page, app.Config{Width: 310, Height: 360}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(d.Pump())
	retry := i18n.Shared(i18n.Chinese, "desktop.science.grid.scroll.retry")
	toggle := i18n.Shared(i18n.Chinese, "desktop.science.grid.scroll.toggle")
	if !gridScrollHit(t, d, retry).Disabled || !gridScrollHit(t, d, toggle).Disabled {
		t.Fatal("a pending operation must lock the retry and mode controls")
	}
	f.busy = false
	must(d.Resize(320, 360))
	must(d.Pump())
	target := gridScrollHit(t, d, retry)
	if target.Disabled || target.Bounds.Right() > 320 || target.Bounds.Width < 32 || len(f.sent) != 0 {
		t.Fatalf("inaccessible retry: %+v", target)
	}
	at := center(target.Bounds)
	must(d.Click(at.X, at.Y))
	must(d.Pump())
	if g.scrollError != "" || !g.continuous || len(f.sent) != 1 || !f.sent[0].ScrollRows || f.sent[0].Offset != 5 || !g.scrollMatches(f.sent[0]) {
		t.Fatalf("retry did not resume the failed fetch exactly once: %+v", f.sent)
	}
}

func TestScienceGridScrollAllRowsJump(t *testing.T) {
	const lang = i18n.English
	f := scienceGridScrollPage(lang, false, 200)
	g := &f.grid
	complete := *g.page
	complete.Total = len(complete.Rows)
	g.accept(&complete, g.request, lang)
	g.setContinuous(true)
	d, err := app.NewDriver(ui.Configure(f.page, app.Config{Width: 620, Height: 385}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	click := func(label string) {
		t.Helper()
		at := center(gridScrollHit(t, d, label).Bounds)
		must(d.Click(at.X, at.Y))
		must(d.Pump())
	}
	must(d.Pump())
	click(g.rowJump.label)
	must(d.Type("90"))
	must(d.Key(gfx.KeyEnter, 0))
	must(d.Pump())
	if g.scrollTopRow() != 89 || len(f.sent) != 0 {
		t.Fatalf("jump in loaded table reached row %d with %d requests", g.scrollTopRow()+1, len(f.sent))
	}
	click(i18n.Shared(lang, "desktop.scienceGrid.nextColumns"))
	if len(f.sent) != 1 || f.sent[0].Offset != 89 || f.sent[0].ColumnOffset != 5 || f.sent[0].SortColumn != 1 || f.sent[0].ScrollRows {
		t.Fatalf("column paging lost the visible records: %+v", f.sent)
	}
}
