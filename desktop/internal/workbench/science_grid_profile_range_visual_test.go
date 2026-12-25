//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
)

func TestVisualScienceGridProfileRange(t *testing.T) {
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
		dark, sas     bool
		width, height int
	}{
		{"light-en", i18n.English, false, false, 900, 720},
		{"dark-zh", i18n.Chinese, true, false, 860, 650},
		{"narrow-en", i18n.English, true, false, 340, 480},
		{"sas-zh", i18n.Chinese, false, true, 300, 548},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := scoreAnalysisGrid(tc.lang, tc.dark)
			if tc.sas {
				table, req := scoreTable(nil, 0, 0, nil)
				table.Columns[1].Length, table.Columns[1].Format = 8, "BEST12."
				table.Rows[0][1] = nil
				f = newAnalysisGrid(table, req, tc.lang, tc.dark)
				f.app.project.science.provider = &integrations.SAS
			}
			g := &f.tab.grid
			w, err := headless.Open(ui.Configure(f.page, app.Config{Width: tc.width, Height: tc.height}), nil, headless.Options{})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(w.Close)
			d := w.Driver()
			shot := func(suffix string) {
				t.Helper()
				if err := d.Move(1, 1); err != nil {
					t.Fatal(err)
				}
				analysisPaint(t, d)
				if err := w.Screenshot(filepath.Join(dir, "science-grid-range-"+tc.name+suffix+".png")); err != nil {
					t.Fatal(err)
				}
			}
			analysisPaint(t, d)
			f.inspectColumn(t, d, "score")
			if !tc.sas {
				f.reply(t, d, analysisScoreReply)
				analysisClick(t, d, gridProfileScopeLabel(g.language, gridProfileScopeMatches))
			}
			p := g.overview.profile
			dragProfileEdge(t, d, p, true, 3)
			if p.span.first != 0 || p.span.end != 3 {
				t.Fatal("drag failed to select three bins")
			}
			shot("")
			if tc.width >= 650 {
				analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.analysis.filter"))
				if !g.open || len(g.filters) != 3 {
					t.Fatal("missing half-open range draft")
				}
				shot("-draft")
			}
		})
	}
}
