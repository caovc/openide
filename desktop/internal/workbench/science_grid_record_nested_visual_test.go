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

func TestVisualScienceGridRecordNested(t *testing.T) {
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
		{"en", i18n.English, false, 920, 550},
		{"zh", i18n.Chinese, true, 780, 500},
		{"split", i18n.English, true, 300, 480},
		{"multi", i18n.English, true, 300, 480},
		{"compact", i18n.Chinese, false, 160, 540},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := nestedRecordFixture(tc.lang, tc.dark)
			g := &f.tab.grid
			w, err := headless.Open(ui.Configure(f.page, app.Config{Width: tc.width, Height: tc.height}), nil, headless.Options{})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(w.Close)
			d := w.Driver()
			analysisPaint(t, d)
			request := nestedRecordRequest
			if tc.name == "multi" {
				request = nestedRecordMatches
			}
			req := request(t, f, d)
			f.app.receiveScienceFor(f.app.project, req, nestedRecordReply(g, req), nil, f.tab)
			if err := d.Move(1, 1); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
			if g.detail.read == nil || !g.detail.read.verified {
				t.Fatal("missing nested value")
			}
			if tc.name == "multi" {
				checkNestedMatchVisible(t, d, g)
			}
			gridScrollHit(t, d, i18n.Shared(g.language, "desktop.science.grid.drill.open"))
			if err := w.Screenshot(filepath.Join(dir, "science-grid-record-nested-"+tc.name+".png")); err != nil {
				t.Fatal(err)
			}
		})
	}
}
