//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
)

func TestVisualScienceQueryValuesCompact(t *testing.T) {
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
		scale float64
	}{
		{"r-en", i18n.English, false, 2},
		{"sas-zh", i18n.Chinese, true, 1.5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := queryValuesAtLimit(t, tc.lang, tc.sas)
			win, err := headless.Open(ui.Configure(f.page, app.Config{Width: 320, Height: 510}), nil, headless.Options{Scale: tc.scale})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(win.Close)
			d := win.Driver()
			for _, width := range []int{320, 500, 960} {
				if err := d.Resize(width, 510); err != nil {
					t.Fatal(err)
				}
				analysisPaint(t, d)
				analysisPaint(t, d)
				if err := win.Screenshot(filepath.Join(dir, "science-query-values-"+tc.name+"-"+strconv.Itoa(width)+".png")); err != nil {
					t.Fatal(err)
				}
				checkQueryValuesWidth(t, d, tc.lang, width)
			}
		})
	}
}
