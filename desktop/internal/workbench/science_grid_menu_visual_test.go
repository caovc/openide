//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
)

func TestVisualScienceGridMenu(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, style := range []struct{ theme, language string }{{"light", "zh-Hans"}, {"dark", "en"}} {
		t.Run(style.theme+"-"+style.language, func(t *testing.T) {
			h, window := scienceHarness(t, style.theme, style.language)
			p, page := h.app.project, scienceGridMenuPage()
			h.app.showScienceTable(p, nil, page, datasession.Request{Op: "table", Name: page.Name})
			h.redraw()
			h.settleChain()
			g := &p.science.tables.recent.grid
			shot := func(name string) {
				t.Helper()
				h.settleChain()
				if err := window.Screenshot(filepath.Join(dir, "science-grid-menu-"+name+"-"+style.theme+"-"+style.language+".png")); err != nil {
					t.Fatal(err)
				}
			}
			rect, ok := g.state.CellRect(1, 2)
			if !ok {
				t.Fatal("grid cell not visible")
			}
			h.sendClick(center(rect))
			if err := h.driver.Key(gfx.KeyDown, gfx.ModifierShift); err != nil {
				t.Fatal(err)
			}
			h.sendNamed(h.shared("desktop.scienceGrid.actions"))
			shot("actions")
			h.sendNamed(h.shared("desktop.science.grid.headers"))
			shot("headers")
			h.sendNamed(h.shared("desktop.science.grid.headerLabels"))
			h.settleChain()
			if g.headerMode() != gridHeaderLabels || g.actionsOpen {
				t.Fatal("label choice did not update the grid")
			}
			h.sendNamed(h.shared("desktop.science.grid.overview"))
			h.settleChain()
			h.typeText("tree")
			if len(g.overview.matches) != 2 {
				t.Fatal("search did not find both labels")
			}
			shot("search")
		})
	}
}

func TestVisualScienceGridMenuCompact(t *testing.T) {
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
		{"light-en", i18n.English, false, 760, 500},
		{"narrow-zh", i18n.Chinese, true, 280, 500},
		{"short-en", i18n.English, true, 760, 320},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newAnalysisGrid(scienceGridMenuPage(), datasession.Request{}, tc.lang, tc.dark)
			f.tab.grid.startCells(1, 2, false)
			window, err := headless.Open(ui.Configure(f.page, app.Config{Width: tc.width, Height: tc.height}), nil, headless.Options{})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(window.Close)
			d := window.Driver()
			shot := func(name string) {
				t.Helper()
				analysisPaint(t, d)
				if err := window.Screenshot(filepath.Join(dir, "science-grid-menu-"+name+"-"+tc.name+".png")); err != nil {
					t.Fatal(err)
				}
			}
			analysisPaint(t, d)
			analysisClick(t, d, i18n.Shared(tc.lang, "desktop.scienceGrid.actions"))
			shot("compact")
			if tc.height < 500 {
				for _, key := range []gfx.Key{gfx.KeyDown, gfx.KeyEnd} {
					if err := d.Key(key, 0); err != nil {
						t.Fatal(err)
					}
					analysisPaint(t, d)
				}
				shot("scrolled")
			} else {
				analysisClick(t, d, i18n.Shared(tc.lang, "desktop.science.grid.analysis.exportOptions"))
				shot("options")
			}
		})
	}
}
