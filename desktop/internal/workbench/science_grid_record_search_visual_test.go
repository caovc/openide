//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
)

func TestVisualScienceGridRecordSearch(t *testing.T) {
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
		{"r-en", i18n.English, false, false, 920, 510},
		{"sas-zh", i18n.Chinese, true, true, 300, 465},
		{"r-compact", i18n.English, true, false, 160, 530},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := recordReadFixture(tc.lang, tc.dark, tc.sas)
			g := &f.tab.grid
			columns := g.catalog.columns
			g.catalog.columns = nil
			w, err := headless.Open(ui.Configure(f.page, app.Config{Width: tc.width, Height: tc.height}), nil, headless.Options{})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(w.Close)
			d := w.Driver()
			shot := func(step string) {
				t.Helper()
				if err := d.Move(1, 1); err != nil {
					t.Fatal(err)
				}
				analysisPaint(t, d)
				if err := w.Screenshot(filepath.Join(dir, "science-grid-record-search-"+tc.name+"-"+step+".png")); err != nil {
					t.Fatal(err)
				}
			}
			analysisPaint(t, d)
			enterRecordSearch(t, d, g, "#65")
			shot("local")
			analysisClick(t, d, i18n.SharedFormat(tc.lang, "desktop.science.grid.catalog.load", map[string]string{"total": "65"}))
			if len(f.sent) != 1 {
				t.Fatal("missing catalog read")
			}
			f.tab.receiveCatalog(f.sent[0], datasession.Response{OK: true, Schema: columns})
			shot("match")
			analysisClick(t, d, i18n.Shared(tc.lang, "desktop.science.grid.record.search"))
			recordSearchKey(t, d, gfx.KeyEnter)
			if !g.detail.outside || len(f.sent) != 1 {
				t.Fatal("unexpected value read")
			}
			shot("selected")
		})
	}
}
