package workbench

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
)

func TestScienceGridTimeZone(t *testing.T) {
	for _, lang := range []i18n.Language{i18n.English, i18n.Chinese} {
		for _, col := range []datasession.Column{
			{Type: "Date"}, {Type: "hms"}, {Type: "numeric", Format: "DATETIME20.", Length: 8},
		} {
			if gridTimeZoneHint(lang, col) != "" {
				t.Fatalf("invented zone for %+v", col)
			}
		}
		for _, kind := range []string{"POSIXct", "POSIXlt"} {
			col := datasession.Column{Type: kind}
			if !strings.Contains(gridTimeZoneHint(lang, col), i18n.Shared(lang, "desktop.science.grid.timeZone.session")) {
				t.Fatalf("missing R default zone for %q", kind)
			}
			col.TimeZone = "America/New_York"
			if !strings.Contains(gridTimeZoneHint(lang, col), col.TimeZone) {
				t.Fatalf("lost explicit %s time zone", kind)
			}
		}
	}
}

func TestScienceGridTimeZoneRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises the timestamp display zone against R")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	a.sendScience(p, datasession.Request{Op: "execute", Code: `
events <- data.frame(id = 1:4,
  seen = as.POSIXct("2024-02-28 16:00:00", tz="UTC") + c(0, 86399, 86400, NA_real_))
attr(events$seen, "tzone") <- "Asia/Shanghai"`})
	h.settleChain()
	rule := datasession.Filter{Column: 2, Op: "between", Value: "2024-02-29 00:00:00", Upper: "2024-02-29 23:59:59"}
	a.sendScience(p, datasession.Request{Op: "table", Name: "events", Limit: 100, ColumnLimit: 2, Filters: []datasession.Filter{rule}})
	h.settleChain()
	tab := p.science.tables.recent
	if tab == nil || tab.page == nil || len(tab.page.Columns) != 2 || tab.grid.page != tab.page ||
		!slices.Equal(tab.page.SourceRows, []int{1, 2}) || len(tab.page.Rows) != 2 {
		t.Fatal("the closed leap-day interval must match exactly the first two records")
	}
	column := tab.page.Columns[1]
	if column.TimeZone != "Asia/Shanghai" || !strings.Contains(a.scienceColumnTooltip(column), column.TimeZone) {
		t.Fatalf("missing timestamp metadata: %+v", column)
	}
	for i, wall := range []string{rule.Value, rule.Upper} {
		if got := tab.page.Rows[i][1]; got == nil || *got != wall {
			t.Fatalf("wrong wall time at row %d", i+1)
		}
	}
	req := tab.grid.refreshRequest()
	if len(req.ColumnGuards) != 1 || req.ColumnGuards[0].TimeZone != column.TimeZone {
		t.Fatal("refresh lost the accepted time zone")
	}
	a.sendScience(p, datasession.Request{Op: "execute", Code: `attr(events$seen, "tzone") <- "UTC"`})
	h.settleChain()
	a.sendScience(p, req)
	h.settleChain()
	if p.science.tables.recent != tab || len(tab.page.Columns) != 2 || tab.page.Columns[1].TimeZone != "UTC" ||
		tab.page.Total != 4 || len(tab.request.Filters) != 0 || !strings.Contains(tab.grid.rejected, "seen") {
		t.Fatal("new timestamps kept a filter in the old time zone or lost its invalidation notice")
	}
}
