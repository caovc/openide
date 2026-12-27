//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
)

func TestVisualScienceGridFindPage(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		lang  i18n.Language
		sas   bool
		width int
	}{
		{"r-en", i18n.English, false, 920}, {"sas-zh", i18n.Chinese, true, 300},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := pageFindFixture(tc.lang, tc.sas)
			w, err := headless.Open(ui.Configure(f.page, app.Config{Width: tc.width, Height: 535}), nil, headless.Options{Scale: 2})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(w.Close)
			d := w.Driver()
			startPageFind(t, f, d)
			analysisClick(t, d, i18n.Shared(tc.lang, "desktop.scienceGrid.nextRows"))
			acceptPageFind(t, f, d, 8)
			if err := w.Screenshot(filepath.Join(dir, "science-grid-find-page-"+tc.name+".png")); err != nil {
				t.Fatal(err)
			}
		})
	}
}
