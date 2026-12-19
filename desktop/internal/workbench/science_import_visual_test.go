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
		{"light", "en-US", "penguins.csv", "write.csv(data.frame(species=rep(c('Adelie','Gentoo','Chinstrap'),10), island=rep(c('Dream','Biscoe','Dream'),10), bill_mm=seq(34.2,48.7,by=0.5), mass_g=rep(c(3750L,NA,4050L),10), included=rep(c(TRUE,FALSE),15)), 'penguins.csv', row.names=FALSE)"},
		{"dark", "zh-Hans", "监测记录.xlsx", "if (!requireNamespace('readxl',quietly=TRUE)) quit(status=42L); stopifnot(file.copy(readxl::readxl_example('datasets.xlsx'),'监测记录.xlsx'))"},
		{"light", "zh-Hans", "车辆.sqlite", "if (!requireNamespace('RSQLite',quietly=TRUE)) quit(status=42L); con <- DBI::dbConnect(RSQLite::SQLite(),'车辆.sqlite'); DBI::dbWriteTable(con,'里程',mtcars); DBI::dbWriteTable(con,'零件',data.frame(id=1:10)); DBI::dbDisconnect(con)"},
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
			h.redraw()
			h.settleChain()
			if err := h.driver.Advance(160 * time.Millisecond); err != nil {
				t.Fatal(err)
			}
			name := "science-import-" + filepath.Ext(tc.path)[1:] + "-" + tc.theme + "-" + tc.language + ".png"
			if err := window.Screenshot(filepath.Join(dir, name)); err != nil {
				t.Fatal(err)
			}
			code := h.hitLabeled(h.shared("desktop.science.import.code"))
			commit := h.hitLabeled(h.shared("desktop.science.import.commit"))
			if code.Height <= 0 || code.Bottom() > commit.Y {
				t.Fatalf("R expression must fit above footer: code=%+v commit=%+v", code, commit)
			}
		})
	}
}
