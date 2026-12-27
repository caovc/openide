package workbench

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/gfx"
)

func TestScienceGridDecimalPlacesMenu(t *testing.T) {
	for _, lang := range []i18n.Language{i18n.English, i18n.Chinese} {
		name := i18n.Shared(lang, "desktop.science.grid.context.decimalPlaces")
		t.Run(name, func(t *testing.T) {
			value, other, exponent := "1.234567892", "3.456", "1.23e3"
			col := datasession.Column{Name: "value", Type: "numeric", Storage: "double"}
			page := &datasession.Table{
				Name: "readings", Total: 3, TotalColumns: 2, Columns: []datasession.Column{col, col},
				Rows: [][]*string{{&other, &value}, {&other, &exponent}, {&other, nil}},
			}
			f := newAnalysisGrid(page, datasession.Request{Op: "table", Name: page.Name, SortColumn: 1,
				Filters: []datasession.Filter{{Column: 1, Op: "gt", Value: "1"}}}, lang, lang == i18n.Chinese)
			g, d := &f.tab.grid, f.driver(t)
			before := gridQuerySnapshot(g.request)
			open := func(header bool) {
				t.Helper()
				rect, ok := g.headerRect(2)
				if !header {
					rect, ok = g.cellRect(0, 2)
				}
				if !ok {
					t.Fatal("no column target")
				}
				p := center(rect)
				if err := d.ClickButton(p.X, p.Y, gfx.PointerButtonSecondary); err != nil {
					t.Fatal(err)
				}
				analysisPaint(t, d)
			}
			previous := -1
			for _, tc := range []struct {
				header   bool
				digits   int
				expected string
			}{{true, 4, "1.2346"}, {false, 0, "1"}, {true, 8, "1.23456789"}} {
				open(tc.header)
				analysisClick(t, d, name)
				for digits := 0; digits <= 8; digits++ {
					label := gridDecimalPlaceLabel(lang, digits)
					hit := gridScrollHit(t, d, label)
					if !strings.Contains(label, strconv.Itoa(digits)) || hit.Disabled || hit.Selected != (digits == previous) || hit.Role != gfx.RoleMenuItem || hit.Bounds.Height < 18 {
						t.Fatalf("option %q after %d places: %+v", label, previous, hit)
					}
				}
				analysisClick(t, d, gridDecimalPlaceLabel(lang, tc.digits))
				previous = tc.digits
				if g.Cell(0, 2) != tc.expected || g.Cell(0, 1) != other || g.Cell(1, 2) != exponent || g.Cell(2, 2) != g.missing {
					t.Fatalf("preview at %d places: %q %q %q %q", tc.digits, g.Cell(0, 2), g.Cell(0, 1), g.Cell(1, 2), g.Cell(2, 2))
				}
				rule, issue := g.gridValueRuleFor(0, 2, false)
				if issue != "" || rule.Op != "in" || !slices.Equal(rule.Values, []string{"1.234567892"}) {
					t.Fatalf("filter used displayed value: %+v %s", rule, issue)
				}
			}
			open(false)
			analysisClick(t, d, i18n.Shared(lang, "desktop.science.grid.context.restoreDecimals"))
			if g.Cell(0, 2) != "1.234567892" || len(g.digitFormats) != 0 || len(f.sent) != 0 || !sameGridQuery(g.request, before) {
				t.Fatal("preview changed the data, query or server requests")
			}
		})
	}
}
