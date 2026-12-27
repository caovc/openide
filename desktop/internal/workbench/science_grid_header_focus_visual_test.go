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

func TestVisualScienceGridHeaderFocus(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name                  string
		lang                  i18n.Language
		dark                  bool
		width, height, column int
		mode                  gridHeaderMode
	}{
		{"light-en", i18n.English, false, 820, 480, 3, gridHeaderBoth},
		{"r-order-en", i18n.English, false, 360, 380, 1, gridHeaderNames},
		{"sas-order-zh", i18n.Chinese, true, 280, 360, 1, gridHeaderNames},
		{"dark-zh-long", i18n.Chinese, true, 740, 440, 4, gridHeaderNames},
		{"narrow-zh", i18n.Chinese, true, 280, 370, 2, gridHeaderLabels},
		{"pinned-en", i18n.English, false, 740, 440, 3, gridHeaderBoth},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := gridHeaderFocusFixture(tc.lang, tc.dark)
			if tc.name == "r-order-en" || tc.name == "sas-order-zh" {
				f = gridOrderFixture(tc.lang, tc.dark, tc.name == "sas-order-zh")
			}
			if tc.name == "pinned-en" {
				f = projectedPinGrid(tc.lang, tc.dark)
			}
			g := &f.tab.grid
			g.setHeaderMode(tc.mode)
			win, err := headless.Open(ui.Configure(f.page, app.Config{Width: tc.width, Height: tc.height}), nil, headless.Options{})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(win.Close)
			focusGridHeader(t, win.Driver(), g, tc.column)
			if err := win.Screenshot(filepath.Join(dir, "science-grid-header-focus-"+tc.name+".png")); err != nil {
				t.Fatal(err)
			}
		})
	}
}
