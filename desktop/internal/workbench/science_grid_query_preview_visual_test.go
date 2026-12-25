//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
)

func TestVisualScienceGridQueryPreview(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	const expr = "base::local({\n  x <- demo\n  rows <- base::which(((!base::is.na(x[[\"group\"]]) & (base::enc2utf8(base::as.character(x[[\"group\"]])) == \"A\")) & (!base::is.na(x[[\"净 额\"]]))), useNames = FALSE)\n  rows <- rows[base::order((x[[\"净 额\"]])[rows], (x[[\"id\"]])[rows], decreasing = base::c(TRUE, FALSE), method = \"radix\", na.last = TRUE)]\n  x[rows, , drop = FALSE]\n})"
	for _, tc := range []struct {
		name          string
		lang          i18n.Language
		dark          bool
		width, height int
	}{
		{"light-en", i18n.English, false, 920, 560},
		{"dark-zh", i18n.Chinese, true, 690, 480},
		{"narrow-en", i18n.English, true, 320, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := queryPreviewGrid(tc.lang, tc.dark)
			g := &f.tab.grid
			win, err := headless.Open(ui.Configure(f.page, app.Config{Width: tc.width, Height: tc.height}), nil, headless.Options{})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(win.Close)
			d := win.Driver()
			shot := func(name string) {
				t.Helper()
				if err := d.Move(1, 1); err != nil {
					t.Fatal(err)
				}
				analysisPaint(t, d)
				if err := win.Screenshot(filepath.Join(dir, "science-grid-query-"+tc.name+"-"+name+".png")); err != nil {
					t.Fatal(err)
				}
			}
			analysisPaint(t, d)
			shot("toolbar")
			analysisClick(t, d, i18n.Shared(tc.lang, "desktop.science.grid.queryPreview.open"))
			if len(f.sent) != 1 {
				t.Fatalf("preview sent %d requests", len(f.sent))
			}
			code := expr
			if tc.width < 400 {
				code = strings.Replace(expr, "== \"A\"", "%in% base::c("+strings.Repeat("\"Long group\", ", 1400)+"\"A\")", 1)
			}
			f.app.receiveScienceFor(f.app.project, f.sent[0], datasession.Response{OK: true, QueryCode: code}, nil, f.tab)
			analysisPaint(t, d)
			if g.queryPreview == nil {
				t.Fatal("no expression")
			}
			if len(code) <= gridDetailBytes {
				deadline := time.NewTimer(10 * time.Second)
				defer deadline.Stop()
				for g.queryPreview.index == nil {
					select {
					case <-d.Wakes():
						analysisPaint(t, d)
					case <-deadline.C:
						t.Fatal("no R syntax result")
					}
				}
			}
			shot("preview")
			analysisClick(t, d, i18n.Shared(tc.lang, "ui.close"))
		})
	}
}
