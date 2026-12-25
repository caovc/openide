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

func TestVisualScienceGridFrequencyBrowser(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		width int
		lang  i18n.Language
		dark  bool
	}{{"en-160", 160, i18n.English, false}, {"zh-320", 320, i18n.Chinese, true}, {"en-860", 860, i18n.English, false}} {
		t.Run(tc.name, func(t *testing.T) {
			page := gridFindData(16)
			page.SourceTotal = new(16)
			f := newAnalysisGrid(page, datasession.Request{Op: "table", Name: page.Name, Limit: 30}, tc.lang, tc.dark)
			win, err := headless.Open(ui.Configure(f.page, app.Config{Width: tc.width, Height: 610}), nil, headless.Options{Scale: 2})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(win.Close)
			d := win.Driver()
			analysisPaint(t, d)
			f.inspectColumn(t, d, "city")
			analysisClick(t, d, i18n.Shared(tc.lang, "desktop.science.grid.frequency.open"))
			analysisPaint(t, d)
			if err := win.Screenshot(filepath.Join(dir, "science-grid-frequencies-"+tc.name+".png")); err != nil {
				t.Fatal(err)
			}
		})
	}
}
