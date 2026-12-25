//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
)

func TestVisualScienceGridSplitControls(t *testing.T) {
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
		{"r-en", i18n.English, false, 1},
		{"sas-zh", i18n.Chinese, true, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := gridSplitStations(tc.lang, tc.sas)
			g := &f.tab.grid
			g.widths = []float32{0, 110, 106, 112, 100, 122}
			g.toggleFrozenColumn(2)
			g.toggleFrozenRow(1)
			const height = 420
			win, err := headless.Open(ui.Configure(f.page, app.Config{Width: 580, Height: height}), nil, headless.Options{Scale: tc.scale})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(win.Close)
			d := win.Driver()
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			label := func(key string) string { return i18n.Shared(tc.lang, key) }
			for i, width := range []int{580, 500, 480, 300, 580} {
				must(d.Resize(width, height))
				analysisPaint(t, d)
				g.state.Scroll.ScrollToX(35)
				analysisPaint(t, d)
				shot := func(name string) {
					t.Helper()
					analysisPaint(t, d)
					file := "science-grid-split-" + tc.name + "-" + strconv.Itoa(width) + "-" + name + ".png"
					must(win.Screenshot(filepath.Join(dir, file)))
				}
				checkCell := func(row int) gfx.Point {
					t.Helper()
					header, shown := g.headerRect(2)
					cell, ok := g.cellRect(row, 2)
					pt := center(cell)
					if !ok || !shown || g.fixedCount != 1 || g.columnAt(row, pt.X) != 2 || cell.X != header.X || cell.Width != header.Width ||
						cell.Right() > float32(width) || cell.Y < header.Bottom()-1 {
						t.Fatalf("pin or hit mismatch at %d: cell %v, header %v", width, cell, header)
					}
					return pt
				}
				checkCell(1)
				from, to := checkCell(2), checkCell(3)
				must(d.Press(from.X, from.Y, gfx.PointerButtonPrimary))
				must(d.Move(to.X, to.Y))
				must(d.Release(to.X, to.Y, gfx.PointerButtonPrimary))
				analysisPaint(t, d)
				verify := func() {
					t.Helper()
					value, err := g.selectionTSV()
					if err != nil || value != "北京\n深圳" || g.active != 2 || !g.rowFrozen(1) || len(f.sent) != 0 {
						t.Fatalf("drag selected %q at %d: %v", value, width, err)
					}
				}
				verify()
				if i > 0 && width == 580 {
					shot("restored")
				} else {
					shot("pins")
				}
				analysisClick(t, d, label("desktop.scienceGrid.actions"))
				item := gridScrollHit(t, d, label("desktop.science.grid.copySelection"))
				b := item.Bounds
				if item.Role != gfx.RoleMenuItem || item.Disabled || b.X < 0 || b.Y < 0 || b.Height < 18 || b.Right() > float32(width) || b.Bottom() > height {
					t.Fatalf("selection action clipped at %d: %+v", width, b)
				}
				if width == 300 {
					shot("actions")
				}
				must(d.Key(gfx.KeyEscape, 0))
				analysisPaint(t, d)
				if g.actionsOpen {
					t.Fatalf("Escape kept the menu open at %d", width)
				}
				verify()
			}
		})
	}
}

func TestVisualScienceGridSplitGroups(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		theme, lang string
		scale       float64
	}{
		{"light", "en", 1},
		{"dark", "zh-Hans", 2},
	} {
		t.Run(tc.lang, func(t *testing.T) {
			h, w := scienceHarnessAtScale(t, tc.theme, tc.lang, tc.scale)
			left, right := openGridSplit(t, h, tc.lang == "zh-Hans")
			for _, width := range []int{1440, minWindowWidth} {
				if err := h.driver.Resize(width, 690); err != nil {
					t.Fatal(err)
				}
				if err := h.driver.Move(1, 1); err != nil {
					t.Fatal(err)
				}
				h.redraw()
				h.frames()
				if err := w.Screenshot(filepath.Join(dir, "science-grid-split-workbench-"+tc.lang+"-"+strconv.Itoa(width)+".png")); err != nil {
					t.Fatal(err)
				}
				checkSplitFindVisible(t, left)
				checkSplitFindVisible(t, right)
				if !left.summaryCollapsed || right.summaryCollapsed || left.currentRow() != 4 || right.currentRow() != 2 {
					t.Fatal("split workspace lost independent query state")
				}
			}
		})
	}
}
