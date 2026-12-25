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

func TestVisualScienceGridStatusWidths(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name      string
		lang      i18n.Language
		dark, sas bool
		scale     float64
	}{
		{"r-en", i18n.English, true, false, 2},
		{"sas-zh", i18n.Chinese, false, true, 1.5},
		{"sas-en", i18n.English, true, true, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := gridCompactStatusFixture(tc.lang, tc.dark, tc.sas)
			g := &f.tab.grid
			win, err := headless.Open(ui.Configure(f.page, app.Config{Width: 320, Height: 440}), nil, headless.Options{Scale: tc.scale})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(win.Close)
			d := win.Driver()
			analysisPaint(t, d)
			analysisClick(t, d, i18n.Shared(tc.lang, "desktop.science.grid.find.toggle"))
			if err := d.Type("30"); err != nil {
				t.Fatal(err)
			}
			awaitGridFind(t, d, g)
			for _, width := range []int{320, 500, 960} {
				if err := d.Resize(width, 440); err != nil {
					t.Fatal(err)
				}
				analysisPaint(t, d)
				analysisPaint(t, d)
				if g.find.total != 5 || g.currentRow() != 0 || g.active != 3 || len(f.sent) != 0 {
					t.Fatal("bad highlight after resize")
				}
				if err := win.Screenshot(filepath.Join(dir, "science-grid-status-"+tc.name+"-"+strconv.Itoa(width)+".png")); err != nil {
					t.Fatal(err)
				}
				clickGridSummary(t, d, tc.lang, gridSummaryCollapse)
				if !g.summaryCollapsed || g.find.total != 5 || g.currentRow() != 0 || g.active != 3 || len(f.sent) != 0 {
					t.Fatal("collapsing the filter bar lost the current hit")
				}
				if err := win.Screenshot(filepath.Join(dir, "science-grid-status-collapsed-"+tc.name+"-"+strconv.Itoa(width)+".png")); err != nil {
					t.Fatal(err)
				}
				clickGridSummary(t, d, tc.lang, gridSummaryExpand)
			}
		})
	}
}

func TestVisualScienceGridStatusAtLastRow(t *testing.T) {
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
			f := gridFullStatusFixture(tc.lang, tc.sas)
			g := &f.tab.grid
			win, err := headless.Open(ui.Configure(f.page, app.Config{Width: 320, Height: 390}), nil, headless.Options{Scale: tc.scale})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(win.Close)
			d := win.Driver()
			for _, width := range []int{160, 191, 260, 320, 480, 960} {
				if err := d.Resize(width, 390); err != nil {
					t.Fatal(err)
				}
				analysisPaint(t, d)
				for _, folded := range []bool{false, true} {
					g.state.Scroll.ScrollTo(float32(g.Len()) * g.rowHeight())
					analysisPaint(t, d)
					analysisPaint(t, d)
					name, toggle := "expanded", gridSummaryCollapse
					if folded {
						name, toggle = "collapsed", gridSummaryExpand
					}
					file := "science-grid-status-last-" + tc.name + "-" + name + "-" + strconv.Itoa(width) + ".png"
					if err := win.Screenshot(filepath.Join(dir, file)); err != nil {
						t.Fatal(err)
					}
					clickGridSummary(t, d, tc.lang, toggle)
				}
			}
		})
	}
}
