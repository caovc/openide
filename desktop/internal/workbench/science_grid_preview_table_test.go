package workbench

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func previewGridClick(t *testing.T, d *app.Driver, v *gridPreviewTable, row, column int) {
	t.Helper()
	r, ok := v.state.CellRect(row, column)
	if !ok {
		t.Fatalf("missing preview cell %d/%d", row, column)
	}
	if err := d.Click(center(r).X, center(r).Y); err != nil {
		t.Fatal(err)
	}
	analysisPaint(t, d)
	if v.state.Selected() != row || v.active != column {
		t.Fatalf("preview selected %d/%d instead of %d/%d", v.state.Selected(), v.active, row, column)
	}
}

func TestScienceGridPreviewAxes(t *testing.T) {
	for _, swap := range []bool{false, true} {
		mode := "slice"
		if swap {
			mode = "transpose"
		}
		t.Run(mode, func(t *testing.T) {
			f := gridPreviewFixture(24, 6, i18n.English, false)
			g := &f.tab.grid
			original := strings.Repeat("Long\nrecord 東京 ", 90) + "end"
			*g.page.Rows[2][2] = original
			g.setDisplayDigits(2, 2)
			g.startCells(0, 1, false)
			g.extendCells(4, 4)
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
				t.Fatal("missing preview table")
			}
			for col := 0; col < 4; col++ {
				h, ok := v.state.HeaderRect(col)
				if !ok || h.Width < 40 {
					t.Fatalf("missing header %d", col)
				}
				for row := 0; row < 4; row++ {
					cell, ok := v.state.CellRect(row, col)
					if !ok || cell.Width != h.Width || cell.X != h.X {
						t.Fatalf("header %d at %v and row %d at %v no longer share an axis", col, h, row, cell)
					}
				}
			}
			copyLabel := i18n.Shared(g.language, "desktop.scienceGrid.copyCell")
			save, copied := treeCopyText, ""
			t.Cleanup(func() { treeCopyText = save })
			treeCopyText = func(s string) error { copied = s; return nil }
			source := gridPreviewRows{g, v}
			for _, tc := range []struct {
				r, c    int
				value   string
				missing bool
			}{
				{2, 3, original, false}, {3, 2, "", true}, {4, 3, "", false}, {2, 2, "100.03125", false},
			} {
				row, col := tc.r, tc.c
				if swap {
					row, col = col-1, row+1
				}
				previewGridClick(t, d, v, row, col)
				copied = "unchanged"
				if err := d.Chord(ui.Primary|ui.Shift, "c"); err != nil {
					t.Fatal(err)
				}
				analysisPaint(t, d)
				if tc.missing && copied != "unchanged" || !tc.missing && copied != tc.value {
					t.Fatalf("copy-cell shortcut copied %q, missing=%v", copied, tc.missing)
				}
				if raw, missing := source.value(row, col); raw != tc.value || missing != tc.missing {
					t.Fatalf("incorrect raw cell %q, missing=%v", raw, missing)
				}
				if tc.missing {
					if !gridScrollHit(t, d, copyLabel).Disabled || source.Cell(row, col) != g.missing {
						t.Fatal("missing value became a copyable empty string")
					}
					continue
				}
				copied = "unchanged"
				analysisClick(t, d, copyLabel)
				if copied != tc.value || source.Cell(row, col) != gridText(tc.value) {
					t.Fatal("preview shortened the copied text or changed its precision")
				}
			}
			previewGridClick(t, d, v, 0, 1)
			if err := d.Chord(ui.Primary, "c"); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
			want := "Seattle"
			if swap {
				var err error
				want, err = g.selectionTSV()
				if err != nil {
					t.Fatal(err)
				}
			}
			if copied != want {
				t.Fatalf("copy shortcut returned %q", copied)
			}
			if len(f.sent) != 0 || g.active != 4 || !slices.Equal(g.selectedFields().rows, []int{0, 1, 2, 3, 4}) {
				t.Fatal("preview activity changed the original range")
			}
			back := i18n.Shared(g.language, "desktop.science.grid.slice.back")
			if swap {
				back = i18n.Shared(g.language, "desktop.science.grid.transpose.restore")
			}
			analysisClick(t, d, back)
			if g.slice.view != nil || g.transpose.view != nil || g.slice.on || g.transpose.on || len(f.sent) != 0 || source.Len() != 0 || source.Cell(0, 1) != "" {
				t.Fatal("preview retained after Back")
			}
		})
	}
}

func TestScienceGridPreviewNavigation(t *testing.T) {
	for _, width := range []int{160, 320, 960} {
		t.Run(strconv.Itoa(width), func(t *testing.T) {
			rows := 1500
			if width == 320 {
				rows = 500
			}
			f := gridPreviewFixture(rows, 30, i18n.Chinese, width == 320)
			if width == 320 {
				f.app.project.science.provider = &integrations.SAS
			}
			g := &f.tab.grid
			g.startCells(4, 1, false)
			d, err := app.NewDriver(ui.Configure(f.page, app.Config{Width: width, Height: 550}), nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(d.Close)
			analysisPaint(t, d)
			g.state.Scroll.ScrollTo(36)
			analysisPaint(t, d)
			previewGridSlice(t, g)
			analysisPaint(t, d)
			v := g.slice.view
			if v == nil {
				t.Fatal("no table")
			}
			if _, shown := v.state.CellRect(rows-1, 1); shown {
				t.Fatal("offscreen row received a hit target")
			}
			previewGridClick(t, d, v, 0, 1)
			key := func(k gfx.Key) {
				t.Helper()
				if err := d.Key(k, 0); err != nil {
					t.Fatal(err)
				}
				analysisPaint(t, d)
			}
			key(gfx.KeyDown)
			if v.state.Selected() != 1 {
				t.Fatal("down did not advance within the slice")
			}
			for range 12 {
				key(gfx.KeyRight)
			}
			if v.active != 13 || v.state.Scroll.OffsetX <= 0 {
				t.Fatalf("right arrow failed to reveal column 13: %d @ %v", v.active, v.state.Scroll.OffsetX)
			}
			h, ok := v.state.HeaderRect(13)
			if !ok || h.X < v.columns[0].Width-1 || h.Right() > float32(width)+1 {
				t.Fatalf("active field is hidden at %v", h)
			}
			key(gfx.KeyEnd)
			if v.state.Selected() != rows-1 || v.state.Scroll.Offset <= 0 {
				t.Fatal("End did not reach the last loaded row")
			}
			key(gfx.KeyHome)
			for range 12 {
				key(gfx.KeyLeft)
			}
			if v.active != 1 || v.state.Scroll.OffsetX != 0 || v.state.Selected() != 0 {
				t.Fatal("did not return to the first cell")
			}
			key(gfx.KeyEscape)
			if g.slice.on || g.slice.view != nil || g.currentRow() != 4 || g.state.Scroll.Offset != 36 || len(f.sent) != 0 {
				t.Fatalf("Escape changed the accepted selection or scroll: slice=%v row=%d offset=%v", g.slice.on, g.currentRow(), g.state.Scroll.Offset)
			}
		})
	}
}
