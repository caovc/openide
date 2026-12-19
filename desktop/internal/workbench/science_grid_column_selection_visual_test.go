//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
)

func TestVisualScienceGridColumnSelection(t *testing.T) {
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
		dark  bool
		width int
	}{
		{"light-en", i18n.English, false, 890},
		{"dark-zh", i18n.Chinese, true, 595},
		{"narrow-zh", i18n.Chinese, false, 312},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := pinAnalysisGrid(tc.lang, tc.dark)
			g := &f.tab.grid
			g.toggleFrozenColumn(4)
			g.toggleFrozenRow(1)
			window, err := headless.Open(ui.Configure(f.page, app.Config{Width: tc.width, Height: 490}), nil, headless.Options{})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(window.Close)
			d := window.Driver()
			shot := func(name string) {
				t.Helper()
				if err := d.Move(1, 1); err != nil {
					t.Fatal(err)
				}
				analysisPaint(t, d)
				if err := window.Screenshot(filepath.Join(dir, "science-grid-columns-"+tc.name+"-"+name+".png")); err != nil {
					t.Fatal(err)
				}
			}
			analysisPaint(t, d)
			analysisPaint(t, d)
			clickGridHeaderWith(t, d, g, 4, ui.Primary)
			if tc.width < 400 {
				g.state.Scroll.ScrollToX(float32(2-g.fixedCount) * 125)
				analysisPaint(t, d)
			}
			clickGridHeaderWith(t, d, g, 2, ui.Primary)
			if tc.width < 400 {
				g.state.Scroll.ScrollToX(0)
				analysisPaint(t, d)
			}
			if !g.hasWholeColumns() || !g.columnSelected(2) || !g.columnSelected(4) || g.columnSelected(1) {
				t.Fatalf("header toggles followed the wrong fields: %+v", g.cells)
			}
			shot("selection")
			header, _ := g.headerRect(4)
			if err := d.ClickButton(header.X+18, center(header).Y, gfx.PointerButtonSecondary); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
			gridScrollHit(t, d, i18n.Shared(g.language, "desktop.science.grid.headers.remove"))
			shot("menu")
		})
	}
}
