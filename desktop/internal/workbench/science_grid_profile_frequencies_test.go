package workbench

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
)

func TestScienceGridFrequencyBrowser(t *testing.T) {
	for _, sas := range []bool{false, true} {
		page := gridFindData(8)
		page.SourceTotal = new(8)
		lang := i18n.English
		if sas {
			page.Columns[1].Length = 32
			lang = i18n.Chinese
		}
		f := newAnalysisGrid(page, datasession.Request{Op: "table", Name: page.Name, Limit: 30}, lang, sas)
		if sas {
			f.app.project.science.provider = &integrations.SAS
		}
		g := &f.tab.grid
		d := f.driver(t)
		f.inspectColumn(t, d, "city")
		p := g.overview.profile
		if p == nil || p.distinct <= 5 || len(p.bins) != 5 || p.bins[4].others == 0 {
			t.Fatal("expected a compact chart with a remainder")
		}
		open := func() {
			t.Helper()
			analysisClick(t, d, i18n.Shared(lang, "desktop.science.grid.frequency.open"))
			analysisPaint(t, d)
			if x := p.frequencies; x == nil || len(x.shown) != p.distinct || x.shown[0].count != 2 || x.shown[0].value != "上海" {
				t.Fatal("missing ranked frequencies")
			}
		}
		open()
		last := p.frequencies.shown[len(p.frequencies.shown)-1]
		if err := d.Type(last.value); err != nil {
			t.Fatal(err)
		}
		analysisPaint(t, d)
		if len(p.frequencies.shown) != 1 || p.frequencies.shown[0].value != last.value || p.valid != 8 || len(f.sent) != 0 {
			t.Fatal("search changed the denominator or read the session")
		}
		analysisClick(t, d, i18n.Shared(lang, "desktop.science.grid.analysis.backToProfile"))
		if p.frequencies != nil || len(p.bins) != 5 || g.selected.Len() != 0 {
			t.Fatal("back changed the original chart or selection")
		}
		open()
		if err := d.Type("上海"); err != nil {
			t.Fatal(err)
		}
		analysisPaint(t, d)
		analysisClick(t, d, gridProfileSelectLabel(lang, 2))
		if !slices.Equal(g.selectedFields().rows, []int{4, 5}) || g.active != 2 || g.overview.open || len(f.sent) != 0 {
			t.Fatal("category selection did not recover its two original rows")
		}
	}
}

func TestScienceGridFrequencyRemoteBounds(t *testing.T) {
	counts := []datasession.ProfileCount{{Value: "A", Count: 3}, {Value: "B", Count: 2}, {Value: "C", Count: 2}, {Value: "D", Count: 1}, {Value: "E", Count: 1}, {Value: "prefix", Count: 1, Truncated: true}}
	counts[5].Value = strings.Repeat("x", 60) + "needle" + strings.Repeat("z", 190)
	if !validMoreFrequencies(counts, 8, 12) || validMoreFrequencies(counts, 8, 11) || validMoreFrequencies(counts, 6, 11) || validMoreFrequencies(counts, 8, 13) {
		t.Fatal("frequency bounds accepted an impossible remainder")
	}
	p := &gridProfileView{scope: gridProfileScopeMatches}
	m := &p.matched
	m.valid, m.mode = 12, gridProfileValues
	m.frequencies(&datasession.ColumnProfile{Distinct: new(8), Counts: counts, MoreValues: true})
	p.remote, p.gridColumnProfile = m, &m.gridColumnProfile
	p.openFrequencyList(i18n.English)
	if p.frequencies == nil {
		t.Fatal("validated remote tail was lost")
	}
	x := p.frequencies
	x.filter()
	if len(x.shown) != 6 || !x.shown[5].truncated || x.shown[5].value != "" {
		t.Fatal("remote prefix became a real category")
	}
	x.search.SetText("needle")
	x.filter()
	if len(x.shown) != 1 || x.shown[0].value != "" || !x.shown[0].truncated {
		t.Fatal("search did not reach the full returned prefix")
	}
	for _, query := range []string{"\"", "…"} {
		x.search.SetText(query)
		x.filter()
		if len(x.shown) != 0 {
			t.Fatal("search matched formatting added to a truncated label")
		}
	}
	p.clearSummary()
	if p.frequencies != nil {
		t.Fatal("new summary retained old categories")
	}
	counts[5].Truncated = false
	counts[5].Value = "A"
	if validMoreFrequencies(counts, 8, 12) {
		t.Fatal("duplicate full values accepted")
	}
}

func TestScienceGridFrequencyPrefixRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises a truncated frequency prefix in a live R tab")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	send := func(req datasession.Request) { t.Helper(); a.sendScience(p, req); h.settleChain() }
	send(datasession.Request{Op: "execute", Code: "sites <- data.frame(site=c(letters[1:5],paste0(strrep('x',60),'needle',strrep('z',520))))"})
	send(datasession.Request{Op: "table", Name: "sites", Limit: 3, ColumnLimit: 1})
	tab := p.science.tables.recent
	if tab == nil || tab.page == nil || len(tab.page.Rows) != 3 {
		t.Fatal("expected three loaded sites")
	}
	g := &tab.grid
	h.clickLabeled(h.shared("desktop.science.grid.overview"))
	h.typeText("site")
	h.clickLabeled(h.shared("desktop.science.grid.profile.open"))
	h.settleChain()
	h.clickLabeled(gridProfileScopeLabel(g.language, gridProfileScopeMatches))
	h.clickLabeled(h.shared("desktop.science.grid.frequency.open"))
	h.typeText("needle")
	f := g.overview.profile.frequencies
	if f == nil || len(f.shown) != 1 || !f.shown[0].truncated || f.shown[0].value != "" || g.open || p.science.busy {
		t.Fatal("prefix search lost a remote match or authorized a filter operand")
	}
	for _, hit := range h.driver.Snapshot().Hits {
		if !hit.IsLabel && !hit.Disabled && (hit.Label == h.shared("desktop.science.grid.analysis.filter") || hit.Label == gridProfileSelectLabel(g.language, 1)) {
			t.Fatal("a truncated frequency exposed filter or select")
		}
	}
}

func TestScienceGridFrequencyRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises the ranked frequency response in a live R tab")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	send := func(req datasession.Request) { t.Helper(); a.sendScience(p, req); h.settleChain() }
	send(datasession.Request{Op: "execute", Code: "sites <- data.frame(id=1:120, site=rep(sprintf('Site%02d',1:40),3))"})
	send(datasession.Request{Op: "table", Name: "sites", Limit: 10, ColumnLimit: 2})
	tab := p.science.tables.recent
	if tab == nil || tab.page == nil || len(tab.page.Rows) != 10 {
		t.Fatal("expected ten loaded sites")
	}
	g, page := &tab.grid, tab.page
	h.clickLabeled(h.shared("desktop.science.grid.overview"))
	h.typeText("site")
	h.clickLabeled(h.shared("desktop.science.grid.profile.open"))
	h.settleChain()
	h.clickLabeled(gridProfileScopeLabel(g.language, gridProfileScopeMatches))
	h.clickLabeled(h.shared("desktop.science.grid.frequency.open"))
	view := g.overview.profile
	if view == nil || view.frequencies == nil || view.distinct != 40 || view.valid != 120 || len(view.frequencies.shown) != 32 {
		t.Fatal("expected 32 returned frequencies out of 40 distinct values")
	}
	value := view.frequencies.shown[16].value
	h.typeText(value)
	if len(view.frequencies.shown) != 1 || view.frequencies.shown[0].count != 3 {
		t.Fatal("search did not use the remote value")
	}
	h.clickLabeled(h.shared("desktop.science.grid.analysis.filter"))
	if !g.open || g.overview.open || g.page != page || p.science.busy || len(g.filters) != 1 || g.filters[0].Column != 2 || !slices.Equal(g.filters[0].Values, []string{value}) {
		t.Fatal("choosing a frequency changed the table or lost the filter operand")
	}
}
