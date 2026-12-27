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
				if width == 160 {
					// The first field fills this narrow band. Deliberately
					// expose a strip of its neighbour with a manual scroll.
					v.state.Scroll.ScrollToX(18)
					analysisPaint(t, d)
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
					if width == 160 && (h.X > v.left+v.columns[0].Width+1 || h.Right() < float32(width)-1) {
						t.Fatalf("neighbouring text visible next to active column %d: %v", v.active, h)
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

// Exercise the rendered rectangles, including partially visible cells.
// The inspector and copy paths still need exact text outside those bounds.
func TestScienceGridPreviewPaintWindow(t *testing.T) {
	for _, swap := range []bool{false, true} {
		f := gridPreviewFixture(500, 50, i18n.English, false)
		g := &f.tab.grid
		d := f.driver(t)
		if swap {
			g.startCells(0, 1, false)
			g.extendCells(499, 50)
			g.toggleTranspose()
		} else {
			previewGridSlice(t, g)
		}
		analysisPaint(t, d)
		v := g.slice.view
		if swap {
			v = g.transpose.view
		}
		source := gridPreviewRows{g, v}
		paint := gridPreviewPaintRows{source}
		for _, width := range []int{920, 230, 710} {
			if err := d.Resize(width, 542); err != nil {
				t.Fatal(err)
			}
			checkGridPreviewFrame(t, d, source)
			analysisPaint(t, d)
			scroll := &v.state.Scroll
			for _, offset := range []float32{0, scroll.MaxX()/3 + .5, scroll.MaxX()} {
				scroll.ScrollToX(offset)
				analysisPaint(t, d)
				checkGridPreviewFrame(t, d, source)
				if paint.Cell(0, 0) == "" || paint.Cell(0, 0) != source.Cell(0, 0) {
					t.Fatal("missing frozen row name")
				}
				left := v.left + v.columns[0].Width
				right := v.left + scroll.ViewportWidth
				visible, hidden := 0, 0
				for i := 1; i < len(v.columns); i++ {
					cell, ok := v.state.CellRect(0, i)
					if !ok {
						t.Fatalf("missing cell %d at width %d", i, width)
					}
					value, shown := source.Cell(0, i), paint.Cell(0, i)
					if value == "" {
						t.Fatalf("missing source value in column %d", i)
					}
					if cell.Right() > left && cell.X < right {
						visible++
						if shown != value {
							t.Fatalf("clipped visible column %d at width %d offset %.2f", i, width, offset)
						}
					} else if cell.Right() < v.left-3 || cell.X > right+3 {
						hidden++
						if shown != "" {
							t.Fatalf("painted offscreen column %d at width %d offset %.2f", i, width, offset)
						}
					}
				}
				if visible == 0 || hidden == 0 {
					t.Fatalf("invalid viewport at width %d offset %.2f", width, offset)
				}
			}
		}
	}
}

// Check the actual Viva frame before a second paint can conceal stale
// clipping on a thumb drag, a resize, a font change or a width update.
func checkGridPreviewFrame(t *testing.T, d *app.Driver, source gridPreviewRows) {
	t.Helper()
	v := source.view
	snap := d.Snapshot()
	if !v.state.Scroll.Dragging() {
		name := source.Cell(0, 0)
		named := false
		for _, hit := range snap.Hits {
			if hit.Role == gfx.RoleOption && hit.Label == name {
				named = true
				break
			}
		}
		if !named {
			t.Fatalf("lost accessible row label %q", name)
		}
	}
	right := v.left + v.state.Scroll.ViewportWidth
	for i := 1; i < len(v.columns); i++ {
		rect, ok := v.state.CellRect(0, i)
		if !ok || rect.X < v.left+v.columns[0].Width || rect.Right() > right {
			continue
		}
		word := source.Cell(0, i)
		if len(word) > 6 {
			continue
		}
		found := false
		for _, label := range snap.Labels {
			at := center(label.Bounds)
			if label.Value == word && at.X >= rect.X && at.X < rect.Right() && at.Y >= rect.Y && at.Y < rect.Bottom() {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("missing %q in visible column %d at %.1f of %.1f", word, i, v.state.Scroll.OffsetX, v.state.Scroll.ViewportWidth)
		}
	}
}

func TestScienceGridPreviewPaintDrag(t *testing.T) {
	f := gridPreviewFixture(500, 50, i18n.English, false)
	g := &f.tab.grid
	d := f.driver(t)
	g.startCells(0, 1, false)
	g.extendCells(499, 50)
	g.toggleTranspose()
	analysisPaint(t, d)
	v := g.transpose.view
	source := gridPreviewRows{g, v}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	checkGridPreviewFrame(t, d, source)
	cell, _ := v.state.CellRect(0, 1)
	at := center(cell)
	must(d.Move(at.X, at.Y))
	analysisPaint(t, d)
	track := gridScrollHit(t, d, v.horizontal).Bounds
	y := center(track).Y
	must(d.Press(track.X+4, y, gfx.PointerButtonPrimary))
	must(d.Move(center(track).X, y))
	if v.state.Scroll.OffsetX <= 0 || !v.state.Scroll.Dragging() {
		t.Fatal("scrollbar drag did not move the preview")
	}
	checkGridPreviewFrame(t, d, source)
	must(d.Release(center(track).X, y, gfx.PointerButtonPrimary))
	must(d.Resize(420, 542))
	checkGridPreviewFrame(t, d, source)
	f.app.theme.Metrics.FontSizeM += 2
	must(d.Paint())
	checkGridPreviewFrame(t, d, source)
}
