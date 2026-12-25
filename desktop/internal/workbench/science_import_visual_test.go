//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestVisualScienceImport(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" || os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR and OPENIDE_TEST_R=1 for import screenshots")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ theme, language, path, script string }{
		{"light", "zh-Hans", "subjects.sas7bdat", scienceHavenFixture},
		{"dark", "zh-Hans", "answers.sas7bdat", scienceSASCatalogFixture(t)},
		{"dark", "en-US", "monitor.csv", "writeLines(c('station,temp,temp,source', 'North,15,22,A', 'South,18,25,B', 'West,14,24,C'), 'monitor.csv')"},
		{"dark", "en-US", "visits.xpt", scienceHavenFixture},
		{"light", "en-US", "penguins.csv", "write.csv(data.frame(species=rep(c('Adelie','Gentoo','Chinstrap'),10), island=rep(c('Dream','Biscoe','Dream'),10), bill_mm=seq(34.2,48.7,by=0.5), mass_g=rep(c(3750L,NA,4050L),10), included=rep(c(TRUE,FALSE),15)), 'penguins.csv', row.names=FALSE)"},
		{"dark", "zh-Hans", "监测记录.xlsx", "if (!requireNamespace('readxl',quietly=TRUE)) quit(status=42L); stopifnot(file.copy(readxl::readxl_example('datasets.xlsx'),'监测记录.xlsx'))"},
		{"light", "zh-Hans", "车辆.sqlite", "if (!requireNamespace('RSQLite',quietly=TRUE)) quit(status=42L); con <- DBI::dbConnect(RSQLite::SQLite(),'车辆.sqlite'); DBI::dbWriteTable(con,'里程',mtcars); DBI::dbWriteTable(con,'零件',data.frame(id=1:10)); DBI::dbDisconnect(con)"},
		{"dark", "en-US", "weather.sqlite", "if (!requireNamespace('RSQLite',quietly=TRUE)) quit(status=42L); con <- DBI::dbConnect(RSQLite::SQLite(),'weather.sqlite'); DBI::dbWriteTable(con,'observations',data.frame(station=rep(c('Cape Town','Clark'),15),day=1:30,temp_c=seq(18,32.5,by=0.5),max_temp_c=seq(22,36.5,by=0.5),humidity=seq(40,69))); DBI::dbWriteTable(con,'stations',data.frame(id=1:10)); DBI::dbDisconnect(con)"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			h, window := scienceHarness(t, tc.theme, tc.language)
			a, p := h.app, h.app.project
			t.Cleanup(func() { a.closeScience(p) })
			scienceImportFixture(t, p.root, tc.script)
			a.openScienceImport(p, tc.path)
			waitScienceImport(t, h)
			d := p.science.imports
			if d == nil || !d.ready() {
				t.Fatalf("no sample for %s", tc.path)
			}
			codeLabel := h.shared("desktop.science.import.code")
			if tc.path == "answers.sas7bdat" {
				chooseScienceSASCatalog(t, h, filepath.Join(p.root, "formats.sas7bcat"))
				if !d.ready() || d.preview.CatalogColumns != 1 || d.notice == "" {
					t.Fatalf("missing catalog sample: %s", d.problem)
				}
			}
			if tc.path == "monitor.csv" {
				h.click(center(h.popupHit(h.shared("ui.clear"))))
				h.clickLabeled(h.shared("desktop.science.import.searchColumns"))
				h.typeText("temp")
				h.clickLabeled(h.shared("desktop.science.import.pickMatches"))
				advanceImportSelection(t, h)
				if !d.ready() || len(d.preview.Columns) != 2 || d.projection.count != 2 {
					t.Fatalf("missing selected CSV columns: %s", d.problem)
				}
			}
			if tc.path == "weather.sqlite" {
				h.click(center(h.popupHit(h.shared("ui.clear"))))
				h.clickLabeled(h.shared("desktop.science.import.searchColumns"))
				h.typeText("temp")
				h.clickLabeled(h.shared("desktop.science.import.pickMatches"))
				advanceImportSelection(t, h)
				if !d.ready() || len(d.preview.Columns) != 2 {
					t.Fatalf("missing SQL projection: %s", d.problem)
				}
				h.clickLabeled(h.shared("desktop.science.import.sql"))
				codeLabel = h.shared("desktop.science.import.sqlOutput")
			}
			h.redraw()
			h.settleChain()
			if err := h.driver.Advance(160 * time.Millisecond); err != nil {
				t.Fatal(err)
			}
			name := "science-import-" + filepath.Ext(tc.path)[1:] + "-" + tc.theme + "-" + tc.language + ".png"
			if err := window.Screenshot(filepath.Join(dir, name)); err != nil {
				t.Fatal(err)
			}
			code := h.hitLabeled(codeLabel)
			// The R tab and the code panel share their accessible name.
			for _, hit := range h.driver.Snapshot().Hits {
				if !hit.IsLabel && hit.Label == codeLabel && hit.Bounds.Height > code.Height {
					code = hit.Bounds
				}
			}
			commit := h.hitLabeled(h.shared("desktop.science.import.commit"))
			if code.Height <= 0 || code.Bottom() > commit.Y {
				t.Fatalf("expression must fit above footer: code=%+v commit=%+v", code, commit)
			}
		})
	}
}
