package workbench

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestScienceGridPreviewKeyboardEdges(t *testing.T) {
	for _, swap := range []bool{false, true} {
		name := "slice"
		if swap {
			name = "transpose"
		}
		t.Run(name, func(t *testing.T) {
			f := gridPreviewFixture(500, 50, i18n.English, swap)
			g := &f.tab.grid
			g.startCells(0, 1, false)
			g.extendCells(499, 50)
			d := f.driver(t)
			if swap {
				g.toggleTranspose()
			} else {
				previewGridSlice(t, g)
			}
			analysisPaint(t, d)
			v := g.slice.view
			if swap {
				v = g.transpose.view
			}
			if v == nil {
				t.Fatal("missing preview")
			}
			previewGridClick(t, d, v, 0, 1)
			key := func(k gfx.Key, mods gfx.Modifiers) {
				t.Helper()
				if err := d.Key(k, mods); err != nil {
					t.Fatal(err)
				}
				analysisPaint(t, d)
			}
			hint := func(button, tip string) {
				t.Helper()
				hit := gridScrollHit(t, d, i18n.Shared(g.language, button))
				if !strings.Contains(hit.Hint, i18n.Shared(g.language, tip)) {
					t.Fatalf("missing edge shortcut in %q", hit.Hint)
				}
			}
			hint("desktop.science.grid.profile.next", "desktop.science.grid.preview.lastColumn")
			key(gfx.KeyRight, ui.Primary)
			_, right := v.clippedColumns(g.viewport)
			if v.active != len(v.columns)-1 || v.state.Selected() != 0 || right != 0 {
				t.Fatalf("missing last column %d with next=%d", v.active, right)
			}
			hint("desktop.science.grid.profile.previous", "desktop.science.grid.preview.firstColumn")
			key(gfx.KeyLeft, ui.Primary)
			if v.active != 1 || v.state.Selected() != 0 || v.state.Scroll.OffsetX != 0 {
				t.Fatal("failed to return to first field")
			}
			key(gfx.KeyRight, ui.Primary)
			key(gfx.KeyEnd, 0)
			key(gfx.KeyEnter, ui.Shift)
			if g.transpose.on || g.slice.on || g.active != 50 || g.currentRow() != 499 || len(f.sent) != 0 {
				t.Fatalf("wrong source row/column %d/%d", g.currentRow(), g.active)
			}
		})
	}
}

func TestScienceGridPreviewClippedColumns(t *testing.T) {
	for _, width := range []int{160, 320, 960} {
		for _, swap := range []bool{false, true} {
			name := "slice"
			if swap {
				name = "transpose"
			}
			t.Run(name+"/"+strconv.Itoa(width), func(t *testing.T) {
				f := gridPreviewFixture(12, 6, i18n.English, false)
				g := &f.tab.grid
				g.startCells(0, 1, false)
				g.extendCells(4, 6)
				d, err := app.NewDriver(ui.Configure(f.page, app.Config{Width: width, Height: 520}), nil)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(d.Close)
				analysisPaint(t, d)
				if swap {
					g.toggleTranspose()
				} else {
					previewGridSlice(t, g)
				}
				analysisPaint(t, d)
				v := g.slice.view
				if swap {
					v = g.transpose.view
				}
				left := i18n.Shared(g.language, "desktop.science.grid.profile.previous")
				right := i18n.Shared(g.language, "desktop.science.grid.profile.next")
				visible := func(label string) bool {
					t.Helper()
					for _, hit := range d.Snapshot().Hits {
						if !hit.IsLabel && hit.Label == label {
							if hit.Disabled || hit.Bounds.X < 0 || hit.Bounds.Right() > float32(width)+1 {
								t.Fatalf("unreachable edge action %q at %v", label, hit.Bounds)
							}
							return true
						}
					}
					return false
				}
				if v == nil || visible(left) || visible(right) != (width < 960) {
					t.Fatal("wrong initial overflow controls")
				}
				if width == 960 {
					return
				}
				// Use the visible strip of the first column cut by the right
				// edge. This also exercises columns wider than their viewport.
				column := 0
				for i := 1; i < len(v.columns); i++ {
					cell, ok := v.state.CellRect(0, i)
					if ok && cell.X < float32(width)-2 && cell.Right() > float32(width)+1 {
						column = i
						if err := d.Click(cell.X+1, center(cell).Y); err != nil {
							t.Fatal(err)
						}
						break
					}
				}
				analysisPaint(t, d)
				if column == 0 || v.active != column || v.state.Selected() != 0 || !visible(left) {
					t.Fatalf("click did not reveal partial column %d, active=%d, row=%d", column, v.active, v.state.Selected())
				}
				checkVisible := func() {
					t.Helper()
					h, ok := v.state.HeaderRect(v.active)
					if !ok || h.X < v.left+v.columns[0].Width-1 || h.Right() > float32(width)+1 {
						t.Fatalf("active column %d outside visible area: %v", v.active, h)
					}
				}
				checkVisible()
				// At this offset a data cell is underneath the frozen names.
				// The row changes, but the obscured cell must not take focus.
				target, ok := v.state.CellRect(1, v.active)
				if !ok {
					t.Fatal("missing second visible row")
				}
				if err := d.Click(v.left+5, center(target).Y); err != nil {
					t.Fatal(err)
				}
				analysisPaint(t, d)
				if v.state.Selected() != 1 || v.active != column {
					t.Fatalf("row header redirected the click to column %d", v.active)
				}
				for step := 0; step < len(v.columns) && visible(right); step++ {
					analysisClick(t, d, right)
					checkVisible()
				}
				if visible(right) || v.active != len(v.columns)-1 {
					t.Fatal("right action did not reach the last field")
				}
				for step := 0; step < len(v.columns) && visible(left); step++ {
					analysisClick(t, d, left)
					checkVisible()
				}
				if visible(left) || v.active != 1 || g.active != 6 || !slices.Equal(g.selectedFields().rows, []int{0, 1, 2, 3, 4}) || len(f.sent) != 0 {
					t.Fatal("edge navigation changed the source table or failed to return")
				}
			})
		}
	}
}
