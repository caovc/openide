package workbench

import (
	"slices"
	"strconv"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
)

// The fallback SAS dictionary omits Length. Compare independent single-cell
// and range filters, the quality pass, the profile and both selection views.
func TestScienceGridMissingAcrossViews(t *testing.T) {
	for _, tc := range []struct {
		name     string
		sas      bool
		col      datasession.Column
		values   []*string
		missing  []int
		excluded int
	}{
		{"R strings", false, datasession.Column{Type: "character"}, []*string{nil, new(""), new(" "), new("\t"), new("\u00a0"), new("NA"), new("NaN")}, []int{0}, 0},
		{"SAS character", true, datasession.Column{Type: "character", Length: 8}, []*string{nil, new(""), new("   "), new("\t"), new("\u00a0"), new("NA"), new("NaN")}, []int{0, 1, 2}, 0},
		{"SAS fallback", true, datasession.Column{Type: "character"}, []*string{nil, new(""), new("   "), new("\t"), new("\u00a0"), new("NA"), new("NaN")}, []int{0, 1, 2}, 0},
		{"R double", false, datasession.Column{Type: "numeric"}, []*string{nil, new("NaN"), new("Inf"), new("42")}, []int{0, 1}, 1},
		{"SAS numeric", true, datasession.Column{Type: "numeric", Length: 8}, []*string{nil, new("NaN"), new("Inf"), new("42")}, []int{0}, 2},
		{"SAS fallback numeric", true, datasession.Column{Type: "numeric"}, []*string{nil, new("NaN"), new("Inf"), new("42")}, []int{0}, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.col.Name = "measure"
			page := gridQualityPage([]datasession.Column{tc.col}, nil)
			page.Total, page.QueryVersion = len(tc.values), 1
			for _, v := range tc.values {
				page.Rows = append(page.Rows, []*string{v})
			}
			f := newAnalysisGrid(page, datasession.Request{}, i18n.English, false)
			if tc.sas {
				f.app.project.science.provider = &integrations.SAS
			}
			g := &f.tab.grid
			g.startCells(0, 1, false)
			g.extendCells(g.Len()-1, 1)
			d := f.driver(t)
			missing := len(tc.missing)
			valid := len(tc.values) - missing - tc.excluded
			s := &g.aggregate
			if s.sas != tc.sas || s.values[metricMissing] != strconv.Itoa(missing) || s.values[metricValid] != strconv.Itoa(valid) {
				t.Fatalf("wrong selection metrics: %v", s.values)
			}
			bars := s.distributionChart()
			count := 0
			for _, item := range bars.items {
				n, err := strconv.Atoi(item.count)
				if err != nil {
					t.Fatal(err)
				}
				count += n
			}
			if count != valid {
				t.Fatalf("distribution included %d values, want %d", count, valid)
			}
			for i := range tc.values {
				rule, issue := g.gridValueRuleFor(i, 1, tc.sas)
				want := slices.Contains(tc.missing, i)
				if (rule.Op == "missing") != want || want && issue != "" {
					t.Fatalf("row %d disagrees with the missing filter: %v (%s)", i, rule, issue)
				}
				if tc.sas && tc.col.Type == "numeric" && !want {
					if _, finite := gridProfileNumber(*tc.values[i]); finite != (issue == "") || finite && rule.Op != "eq" {
						t.Fatalf("row %d bypassed SAS numeric validation: %v (%s)", i, rule, issue)
					}
				}
			}
			if tc.col.Type == "character" {
				// Tab is present, but control characters are invalid filter
				// operands. It must be rejected, never silently classified as missing.
				menu := &gridContext{source: page, row: 0, column: 1}
				if g.gridKeepRule(menu, tc.sas).issue == "" {
					t.Fatal("tab was dropped or entered a filter")
				}
				g.selected.Remove(3)
				rule := g.gridKeepRule(menu, tc.sas)
				g.selected.Add(3)
				if rule.issue != "" || !rule.missing || len(rule.rule.Values) != valid-1 || !slices.Contains(rule.rule.Values, "\u00a0") {
					t.Fatalf("multi-value filter dropped a literal: %+v", rule)
				}
			}
			analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.overview"))
			analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.quality.open"))
			q := g.overview.quality
			if q == nil || len(q.columns) != 1 || q.columns[0].missing != missing || q.columns[0].first != 0 {
				t.Fatalf("wrong quality count: %+v", q)
			}
			analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.profile.back"))
			analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.profile.open"))
			p := g.overview.profile
			if p == nil || p.valid != valid || p.missing != missing || p.excluded != tc.excluded || len(f.sent) != 0 {
				t.Fatalf("wrong loaded profile: %+v, reads %d", p, len(f.sent))
			}
			for _, scope := range []gridProfileScope{gridProfileScopeMatches, gridProfileScopeSource, gridProfileScopeLoaded} {
				_, read := g.chooseProfileScope(scope, tc.sas)
				if read || p.valid != valid || p.missing != missing || p.excluded != tc.excluded {
					t.Fatalf("scope %d changed the summary: %+v", scope, p.gridColumnProfile)
				}
			}
		})
	}
}

func TestScienceGridMissingSASProfileRead(t *testing.T) {
	col := datasession.Column{Name: "arm", Type: "character"}
	page := gridQualityPage([]datasession.Column{col}, [][]*string{{new("")}})
	page.Total = 4
	f := newAnalysisGrid(page, datasession.Request{Query: "visit"}, i18n.Chinese, true)
	f.app.project.science.provider = &integrations.SAS
	g := &f.tab.grid
	d := f.driver(t)
	f.inspectColumn(t, d, "arm")
	p := g.overview.profile
	if p == nil || p.missing != 1 || len(f.sent) != 0 {
		t.Fatal("empty character field should be missing before the silent read")
	}
	analysisClick(t, d, gridProfileScopeLabel(g.language, gridProfileScopeMatches))
	if len(f.sent) != 1 || !p.loading {
		t.Fatal("expected one silent read for the other matches")
	}
	req := f.sent[0]
	reply := gridQualityPage([]datasession.Column{col}, [][]*string{{new("")}, {new(" ")}, {new("NA")}, {new("\t")}})
	if err := f.tab.receiveProfile(req, datasession.Response{OK: true, Table: reply}); err != nil {
		t.Fatal(err)
	}
	if p.loading || p.missing != 2 || p.valid != 2 || p.distinct != 2 || g.page != page {
		t.Fatalf("silent read lost the SAS missing rule: %+v", p.gridColumnProfile)
	}
}
