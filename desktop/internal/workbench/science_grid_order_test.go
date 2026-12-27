package workbench

import (
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
)

func gridOrderFixture(lang i18n.Language, dark, sas bool) *analysisGrid {
	col := datasession.Column{Name: "at", Type: "POSIXct", Storage: "double", TimeZone: "America/New_York"}
	raw := "2024-11-03 01:30:00"
	if sas {
		col = datasession.Column{Name: "at", Type: "numeric", Length: 8, Format: "DATETIME20."}
		raw = "2046216600"
	}
	p := &datasession.Table{Name: "events", QueryVersion: 1, TotalColumns: 1, Total: 1, Columns: []datasession.Column{col}, Rows: [][]*string{{&raw}}}
	f := newAnalysisGrid(p, datasession.Request{Op: "table", Name: p.Name, Limit: 100, ColumnLimit: 1}, lang, dark)
	if sas {
		f.app.project.science.provider = &integrations.SAS
	}
	return f
}

func TestScienceGridOrder(t *testing.T) {
	for _, lang := range []i18n.Language{i18n.English, i18n.Chinese} {
		for _, sas := range []bool{false, true} {
			f := gridOrderFixture(lang, lang == i18n.Chinese, sas)
			d := f.driver(t)
			g := &f.tab.grid
			hit := focusGridHeader(t, d, g, 1)
			key, meta := "desktop.science.grid.order.instant", "America/New_York"
			if sas {
				key, meta = "desktop.science.grid.order.unformatted", "DATETIME20."
			}
			order := i18n.Shared(lang, key)
			if order == "" || !strings.Contains(hit.Description, order) || !strings.Contains(g.headings[1].keyboardTip.text, order) ||
				!strings.Contains(g.headings[1].metadata, meta) || len(f.sent) != 0 {
				t.Fatalf("lost ordering or raw metadata in %q (SAS=%v): %+v", lang, sas, g.headings[1])
			}
			if sas {
				if f.app.gridOrderHint(datasession.Column{Type: "character"}) != "" {
					t.Fatal("assumed R text order in SAS")
				}
			} else if f.app.gridOrderHint(datasession.Column{Type: "numeric", Format: "DATETIME20."}) != "" ||
				f.app.gridOrderHint(datasession.Column{Type: "haven_labelled", Storage: "double"}) != "" {
				t.Fatal("inferred a sort order from an R format attribute or custom class")
			}
		}
	}
}

func TestScienceGridOrderSnapshot(t *testing.T) {
	f := gridOrderFixture(i18n.English, false, false)
	g := &f.tab.grid
	g.page.Columns[0].TimeZone = "UTC"
	d := f.driver(t)
	heading := &g.headings[1]
	live := focusGridHeader(t, d, g, 1).Description
	g.prepareHeading(f.app, 1, true)
	if heading.hint != heading.metadata || !strings.Contains(heading.hint, "UTC") ||
		strings.Contains(heading.hint, i18n.Shared(g.language, "desktop.science.grid.order.instant")) || heading.keyboardTip.text != "" {
		t.Fatalf("snapshot promised unsupported actions or reused a live tooltip: %q", heading.hint)
	}
	g.prepareHeading(f.app, 1, false)
	if heading.hint != live {
		t.Fatal("ordinary header lost live actions")
	}
}

func TestScienceGridOrderRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises sorting across a clock change")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	send := func(req datasession.Request) {
		t.Helper()
		a.sendScience(p, req)
		h.settleChain()
	}
	send(datasession.Request{Op: "execute", Code: `
events <- data.frame(at = as.POSIXct(c("2024-11-03 06:30:00","2024-11-03 05:30:00","2024-11-03 06:15:00",NA),tz="UTC"),
  n = c(2,10,1,NA), txt = c("2","10","02",NA), tier = factor(c("Low","High","High",NA),levels=c("Low","High")))
attr(events$at,"tzone") <- "America/New_York"
events$local <- as.POSIXlt(events$at)
events$cells <- I(list(2,10,1,NULL))`})
	const repeated = "2024-11-03 01:30:00"
	check := func(column int, want []int, filters ...datasession.Filter) *scienceGrid {
		t.Helper()
		send(datasession.Request{Op: "table", Name: "events", ColumnLimit: 6, Limit: 100, SortColumn: column, Filters: filters})
		tab := p.science.tables.recent
		if tab == nil || tab.page == nil || tab.page != tab.grid.page || len(tab.page.Columns) != 6 || !slices.Equal(tab.page.SourceRows, want) ||
			tab.grid.request.SortColumn != column || !sameGridFilters(tab.grid.request.Filters, filters) {
			t.Fatalf("column %d did not return rows %v: %.500s", column, want, p.science.console)
		}
		return &tab.grid
	}
	g := check(1, []int{2, 3, 1, 4})
	if len(g.headings) != 7 {
		t.Fatal("missing accepted column headers")
	}
	for col, text := range map[int]string{
		1: h.shared("desktop.science.grid.order.instant"),
		3: h.shared("desktop.science.grid.order.text"),
		4: h.shared("desktop.science.grid.order.levels"),
		5: h.shared("desktop.science.grid.order.wall"),
		6: h.shared("desktop.science.grid.order.asText"),
	} {
		if text == "" || !strings.Contains(g.headings[col].metadata, text) {
			t.Fatalf("wrong ordering in column %d: %q", col, g.headings[col].metadata)
		}
	}
	check(2, []int{3, 1, 2, 4})
	check(3, []int{3, 2, 1, 4})
	check(4, []int{1, 2, 3, 4})
	check(5, []int{3, 1, 2, 4})
	check(6, []int{3, 2, 1, 4})
	check(1, []int{2, 1}, datasession.Filter{Column: 1, Op: "eq", Value: repeated})
	g = check(1, []int{2, 1}, datasession.Filter{Column: 1, Op: "in", Values: []string{repeated}})
	for row := 0; row < 2; row++ {
		g.startCells(row, 1, false)
		if got, ok, nested := g.copyableCell(); !ok || nested || got != repeated {
			t.Fatal("copy changed the repeated wall time")
		}
	}
	h.sendNamed(h.shared("desktop.scienceQuery.title"))
	h.settleChain()
	h.sendNamed(gridShortLabel(strconv.Quote(repeated), 15))
	h.settleChain()
	if g.values == nil || g.values.failed || g.values.more || len(g.values.matches) != 2 || !slices.Contains(g.values.matches, repeated) ||
		!slices.Contains(g.values.matches, "2024-11-03 01:15:00") {
		t.Fatal("candidate list must offer the repeated hour just once")
	}
}
