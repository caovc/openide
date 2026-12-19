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

func TestVisualScienceGridPins(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name                 string
		lang                 i18n.Language
		dark                 bool
		width, height, count int
	}{
		{"light-en", i18n.English, false, 860, 540, 2},
		{"dark-zh", i18n.Chinese, true, 640, 530, 2},
		{"narrow-en", i18n.English, false, 380, 540, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := pinAnalysisGrid(tc.lang, tc.dark)
			g := &f.tab.grid
			g.toggleFrozenColumn(4)
			g.toggleFrozenColumn(2)
			g.toggleFrozenRow(1)
			window, err := headless.Open(ui.Configure(f.page, app.Config{Width: tc.width, Height: tc.height}), nil, headless.Options{})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(window.Close)
			d := window.Driver()
			analysisPaint(t, d)
			analysisPaint(t, d)
			if g.fixedCount != tc.count {
				t.Fatalf("width=%d pins=%d", tc.width, g.fixedCount)
			}
			g.startCells(2, 4, false)
			g.extendCells(4, 2)
			if tc.width > 400 {
				g.state.Scroll.ScrollToX(77)
			}
			shot := func(suffix string) {
				t.Helper()
				if err := d.Move(1, 1); err != nil {
					t.Fatal(err)
				}
				analysisPaint(t, d)
				if err := window.Screenshot(filepath.Join(dir, "science-grid-pins-"+tc.name+suffix+".png")); err != nil {
					t.Fatal(err)
				}
			}
			shot("")
			r, ok := g.headerRect(2)
			if !ok {
				t.Fatal("second pin not shown")
			}
			if err := d.ClickButton(r.X+17, center(r).Y, gfx.PointerButtonSecondary); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
			gridScrollHit(t, d, i18n.Shared(tc.lang, "desktop.science.grid.context.unfreezeAllColumns"))
			shot("-menu")
			if len(f.sent) != 0 {
				t.Fatal("pin menu sent a table request")
			}
		})
	}
}

func TestVisualScienceGridProjections(t *testing.T) {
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
		{"light-en", i18n.English, false, 740, 510},
		{"dark-zh", i18n.Chinese, true, 570, 490},
		{"narrow-zh", i18n.Chinese, false, 295, 490},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := projectedPinGrid(tc.lang, tc.dark)
			g := &f.tab.grid
			g.toggleFrozenRow(1)
			window, err := headless.Open(ui.Configure(f.page, app.Config{Width: tc.width, Height: tc.height}), nil, headless.Options{})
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
				if err := window.Screenshot(filepath.Join(dir, "science-grid-references-"+tc.name+"-"+name+".png")); err != nil {
					t.Fatal(err)
				}
			}
			analysisPaint(t, d)
			g.startCells(0, 3, false)
			g.extendCells(0, 1)
			shot("selection")
			g.state.Scroll.ScrollToX(0)
			analysisPaint(t, d)
			header, ok := g.headerRect(3)
			if !ok {
				t.Fatal("missing source reference")
			}
			if err := d.ClickButton(header.X+19, center(header).Y, gfx.PointerButtonSecondary); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
			gridScrollHit(t, d, g.referenceLabel(3))
			shot("menu")
			if err := d.Key(gfx.KeyEscape, 0); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
			unavailable := *g.page
			unavailable.PinColumns = nil
			unavailable.PinVersion = 0
			g.accept(&unavailable, g.request, tc.lang)
			analysisPaint(t, d)
			shot("unavailable")
			if len(f.sent) != 0 || g.pinWarning == "" {
				t.Fatal("missing references lost the fallback notice or triggered a read")
			}
		})
	}
}
