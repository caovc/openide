//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
)

func TestVisualScienceQueryPaste(t *testing.T) {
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
		text  string
	}{
		{"r-en", i18n.English, false, 2, "001\n002\nA\n002\n上海\n\"a,b\""},
		{"sas-zh", i18n.Chinese, true, 1.5, "001\n上海\n002,003"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := queryValuesFlow(tc.lang, tc.sas)
			g := &f.tab.grid
			g.openQueryValues(0)
			req, _ := g.queryValuesRequest()
			f.app.receiveScienceValues(f.app.project, f.tab, req, datasession.Response{OK: true, Values: []string{"A", "B"}})
			win, err := headless.Open(ui.Configure(f.page, app.Config{Width: 320, Height: 510}), nil, headless.Options{Scale: tc.scale})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(win.Close)
			d := win.Driver()
			analysisPaint(t, d)
			label := func(key string) string { return i18n.Shared(tc.lang, key) }
			analysisClick(t, d, label("desktop.scienceQuery.paste.title"))
			analysisClick(t, d, label("desktop.scienceQuery.paste.input"))
			queryPasteClipboard(t, d, tc.text)
			for _, width := range []int{320, 680} {
				if err := d.Resize(width, 510); err != nil {
					t.Fatal(err)
				}
				analysisPaint(t, d)
				analysisPaint(t, d)
				p := g.values.paste
				queryValuesStatus(t, d, p.result.status(tc.lang, 1))
				cancel := gridScrollHit(t, d, label("ui.cancel")).Bounds
				add := gridScrollHit(t, d, label("desktop.scienceQuery.paste.add"))
				field := gridScrollHit(t, d, label("desktop.scienceQuery.paste.input")).Bounds
				opts := gridScrollHit(t, d, label("desktop.scienceQuery.paste.literal")).Bounds
				if cancel.X < 0 || cancel.Right() > add.Bounds.X || add.Bounds.Right() > float32(width) || add.Bounds.Bottom() > 510 || add.Disabled != tc.sas || field.Height < 60 || field.Bottom() > opts.Y || opts.Bottom() > cancel.Y {
					t.Fatalf("paste layout %d: %+v %+v %+v %+v", width, field, opts, cancel, add.Bounds)
				}
				if err := win.Screenshot(filepath.Join(dir, "science-query-paste-"+tc.name+"-"+strconv.Itoa(width)+".png")); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
