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

func TestVisualScienceGridRecordRead(t *testing.T) {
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
		{"light-en", i18n.English, false, false, 920, 540},
		{"dark-zh", i18n.Chinese, true, false, 780, 450},
		{"sas-narrow", i18n.English, true, true, 300, 440},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := recordReadFixture(tc.lang, tc.dark, tc.sas)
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
				if err := w.Screenshot(filepath.Join(dir, "science-grid-record-read-"+tc.name+"-"+suffix+".png")); err != nil {
					t.Fatal(err)
				}
			}
			analysisPaint(t, d)
			selectRecordField(t, d, g, 65)
			shot("initial")
			analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.recordRead.load"))
			if len(f.sent) != 1 {
				t.Fatal("missing record request")
			}
			req := f.sent[0]
			f.app.receiveScienceFor(f.app.project, req, recordReadReply(g, req, new("65008")), nil, f.tab)
			shot("loaded")
			if g.detail.read == nil || !g.detail.read.verified {
				t.Fatal("value not received")
			}
		})
	}
}
