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

func TestScienceGridInteger64Bounds(t *testing.T) {
	col := datasession.Column{Name: "record", Type: "integer64", Storage: "double"}
	q := scienceQuery{source: &datasession.Table{Columns: []datasession.Column{col}}}
	for _, lang := range []i18n.Language{i18n.English, i18n.Chinese} {
		invalid := i18n.Shared(lang, "desktop.scienceQuery.invalidInteger64")
		reversed := i18n.Shared(lang, "desktop.scienceQuery.invertedRange")
		if !strings.Contains(invalid, "9223372036854775807") || queryValueHint(lang, col) == "" {
			t.Fatal("missing integer64 guidance")
		}
		for _, tc := range []struct{ lower, upper, problem string }{
			{" -9223372036854775807 ", "+9223372036854775807", ""},
			{"9007199254740992", "9007199254740993", ""},
			{"9007199254740993", "9007199254740992", reversed},
			{"-9007199254740992", "-9007199254740993", reversed},
			{"-0", "+00", ""},
			{"-9223372036854775808", "0", invalid},
			{"0", "9223372036854775808", invalid},
			{"1e5", "", invalid}, {"3.0", "", invalid},
		} {
			rule := datasession.Filter{Column: 1, Op: "eq", Value: tc.lower}
			if tc.upper != "" {
				rule.Op, rule.Upper = "between", tc.upper
			}
			if got := q.filterProblem(lang, rule); got != tc.problem {
				t.Errorf("bounds %+v: %q, want %q", rule, got, tc.problem)
			}
		}
	}
}

func TestScienceGridInteger64DecimalPreview(t *testing.T) {
	ids := []string{"9007199254740992", "9007199254740993", "-9007199254740993", "-9223372036854775807", "9223372036854775807"}
	page := &datasession.Table{
		Name: "records", Total: len(ids), TotalColumns: 1,
		Columns: []datasession.Column{{Name: "code", Type: "integer64", Storage: "double"}},
	}
	for i := range ids {
		page.Rows = append(page.Rows, []*string{&ids[i]})
	}
	g := &scienceGrid{}
	g.accept(page, datasession.Request{Op: "table", Name: page.Name}, i18n.English)
	for _, tc := range []struct {
		digits int
		suffix string
	}{{2, ".00"}, {0, ""}, {8, ".00000000"}} {
		g.setDisplayDigits(1, tc.digits)
		for row, id := range ids {
			if got := g.Cell(row, 1); got != id+tc.suffix {
				t.Errorf("displaying %s at %d places: %q", id, tc.digits, got)
			}
		}
	}
	g.clearDisplayDigits(1)
	if g.Cell(1, 1) != "9007199254740993" || *page.Rows[1][0] != "9007199254740993" {
		t.Fatal("display formatting changed the ID")
	}
}

func TestScienceGridInteger64RSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises integer64 grids against R")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	copied := queryPreviewClipboard(t)
	send := func(req datasession.Request) { t.Helper(); a.sendScience(p, req); h.settleChain() }
	send(datasession.Request{Op: "execute", Code: `
 records <- data.frame(id=1:7)
 if (requireNamespace("bit64",quietly=TRUE)) {
   records$code <- bit64::as.integer64(c("-9223372036854775807","-1","0",
     "9007199254740992","9007199254740993","9223372036854775807",NA))
 } else records$code <- "no bit64"
 View(records)`})
	current := func() *datasession.Table {
		t.Helper()
		tab := p.science.tables.recent
		if tab == nil || tab.page == nil || len(tab.page.Columns) != 2 || len(tab.page.Rows) == 0 {
			t.Fatalf("missing records: %.500s", p.science.console)
		}
		return tab.page
	}
	page := current()
	if page.Columns[1].Type == "character" && page.Rows[0][1] != nil && *page.Rows[0][1] == "no bit64" {
		t.Skip("optional bit64 package unavailable")
	}
	const selected = "9007199254740993"
	if page.Columns[1].Type != "integer64" || len(page.Rows) != 7 || page.Rows[4][1] == nil || *page.Rows[4][1] != selected || page.Rows[6][1] != nil {
		t.Fatal("View lost integer64 codes or NA")
	}
	profile := profileGridColumn(page, 1, gridProfileNumbers)
	if profile.valid != 2 || profile.missing != 1 || profile.excluded != 4 {
		t.Fatalf("rounded large IDs into statistics: %+v", profile)
	}
	send(datasession.Request{Op: "table", Name: "records", ColumnLimit: 2, Limit: 100, SortColumn: 2, Descending: true,
		Filters: []datasession.Filter{{Column: 2, Op: "ge", Value: selected}}})
	if !slices.Equal(current().SourceRows, []int{6, 5}) {
		t.Fatalf("inexact filter or ordering: %v", current().SourceRows)
	}
	h.clickLabeled(h.shared("desktop.science.objects.copyExpression"))
	h.settleChain()
	if !strings.Contains(*copied, selected) {
		t.Fatalf("missing exact bound in %q", *copied)
	}
	send(datasession.Request{Op: "execute", Code: "again <- " + *copied + "\nView(again)"})
	page = current()
	if page.Name != "again" || len(page.Rows) != 2 || page.Rows[1][1] == nil || *page.Rows[1][1] != selected {
		t.Fatal("copied query changed integer64 IDs")
	}
}
