//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
)

func showAnalysisMatches(t *testing.T, d *app.Driver, g *scienceGrid) {
	t.Helper()
	// Narrow panels put the three scope buttons in a single menu.
	picker := i18n.Shared(g.language, "desktop.science.grid.profile.scopePicker")
	for _, hit := range d.Snapshot().Hits {
		if !hit.IsLabel && hit.Label == picker {
			analysisClick(t, d, picker)
			break
		}
	}
	analysisClick(t, d, gridProfileScopeLabel(g.language, gridProfileScopeMatches))
	if p := g.overview.profile; p == nil || p.scope != gridProfileScopeMatches || p.loading {
		t.Fatal("matching summary not displayed")
	}
}

func TestVisualScienceGridAnalysis(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name          string
		lang          i18n.Language
		dark          bool
		width, height int
	}{
		{"light-en", i18n.English, false, 900, 720},
		{"dark-zh", i18n.Chinese, true, 860, 650},
		{"narrow-en", i18n.English, true, 340, 480},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := scoreAnalysisGrid(tc.lang, tc.dark)
			g := &f.tab.grid
			window, err := headless.Open(ui.Configure(f.page, app.Config{Width: tc.width, Height: tc.height}), nil, headless.Options{})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(window.Close)
			d := window.Driver()
			shot := func(name string) {
				t.Helper()
				analysisPaint(t, d)
				if err := window.Screenshot(filepath.Join(dir, "science-grid-analysis-"+name+"-"+tc.name+".png")); err != nil {
					t.Fatal(err)
				}
			}
			analysisPaint(t, d)
			f.inspectColumn(t, d, "score")
			f.reply(t, d, analysisScoreReply)
			showAnalysisMatches(t, d, g)
			if !g.outlierCell(0, 2) || len(g.overview.profile.bins) != 5 {
				t.Fatal("matching score summary missing")
			}
			shot("matches")
			if tc.height >= 650 {
				analysisClick(t, d, i18n.Shared(tc.lang, "desktop.science.grid.analysis.showOutlier"))
				shot("outliers")
			}
			g.overview.showDuplicates(g)
			analysisPaint(t, d)
			f.reply(t, d, `{"ok":true,"duplicateGroups":{"rows":20,"columns":2,"groups":2,"extra":3,"involved":5,"duplicates":[{"rows":[2,9,10]},{"rows":[6,11]}]}}`)
			shot("duplicates")
			analysisClick(t, d, duplicateRowsLine(tc.lang, []int{2, 9, 10}))
			if g.overview.duplicateScan.expanded == nil || len(g.overview.duplicateScan.expanded.rows) != 3 {
				t.Fatal("group did not expand")
			}
			shot("records")
			analysisClick(t, d, i18n.Shared(tc.lang, "desktop.science.grid.analysis.groups"))
			analysisClick(t, d, i18n.SharedFormat(tc.lang, "desktop.science.grid.analysis.keys", map[string]string{"count": "2"}))
			shot("keys")

			table, req := scoreTable(nil, 0, 0, nil)
			for i, value := range []string{"1", "12", "28", "39", "60", "72", "89", "100"} {
				*table.Rows[i][1] = value
			}
			f.tab.receivePage(table, req)
			g.acceptArrivedPage(f.tab, tc.lang)
			if !g.enableScale(2, gridColumnRange{hasEndpoints: true, minimum: 1, maximum: 100, valid: 8, rows: 8}) {
				t.Fatal("could not show the source color scale")
			}
			shot("scale")
			if tc.name == "dark-zh" {
				g.toggleFrozenColumn(2)
				g.frozenRow = 4
				g.startCells(5, 2, true)
				shot("scale-frozen")
			}
			f.tab.receivePage(scoreTable([]int{0, 2, 4}, 8, 20, []datasession.Filter{{Column: 1, Op: "eq", Value: "A"}}))
			g.acceptArrivedPage(f.tab, tc.lang)
			analysisPaint(t, d)
			f.inspectColumn(t, d, "group")
			f.reply(t, d, constantMatchReply)
			showAnalysisMatches(t, d, g)
			shot("constant")
		})
	}
}
