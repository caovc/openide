package workbench

import (
	"strconv"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestScienceGridPreviewCompact(t *testing.T) {
	for _, width := range []int{160, 320, 960} {
		t.Run(strconv.Itoa(width), func(t *testing.T) {
			lang := i18n.English
			if width == 320 {
				lang = i18n.Chinese
			}
			f := gridPreviewFixture(24, 6, lang, width == 320)
			g := &f.tab.grid
			g.page.Rows[2][2] = new(strings.Repeat("a", gridDetailBytes+1))
			d, err := app.NewDriver(ui.Configure(f.page, app.Config{Width: width, Height: 580}), nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(d.Close)
			analysisPaint(t, d)
			previewGridSlice(t, g)
			analysisPaint(t, d)
			v := g.slice.view
			v.reveal(3, g.viewport)
			analysisPaint(t, d)
			if width <= 320 {
				cell, ok := v.state.CellRect(2, 3)
				left := v.left + v.columns[0].Width
				if !ok || cell.X < left-1 || cell.X > left+1 || cell.Right() < v.left+g.viewport-1 || cell.Right() > v.left+g.viewport+1 {
					t.Fatalf("wide cell leaves a clipped neighbor next to the row number: %v in %.1f..%.1f", cell, left, v.left+g.viewport)
				}
			}
			previewGridClick(t, d, v, 2, 3)
			if err := d.Key(gfx.KeyEnter, 0); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
			label := func(id string) string { return i18n.Shared(lang, id) }
			if g.previewDetail == nil {
				t.Fatal("missing dialog")
			}
			position := gridScrollHit(t, d, g.previewDetail.location)
			copy := gridScrollHit(t, d, label("desktop.science.grid.preview.copyOriginal"))
			if position.Role != gfx.RoleStatus || position.Hint != position.Label || copy.Bounds.Right()+2 > position.Bounds.Right() || position.Bounds.Y < copy.Bounds.Bottom() {
				t.Fatalf("location inaccessible or focus outline clipped: %v %v", position, copy)
			}
			if width == 160 && (position.Bounds.Height < 23 || position.Value != "Row 3\nColumn 3") {
				t.Fatalf("shortened location: %v", position.Bounds)
			}
			for part := 1; part <= 2; part++ {
				if part == 2 {
					analysisClick(t, d, label("desktop.scienceGrid.nextPart"))
				}
				status := i18n.SharedFormat(lang, "desktop.scienceGrid.part", map[string]string{"part": strconv.Itoa(part), "total": "2"})
				hit := gridScrollHit(t, d, status)
				if hit.Role != gfx.RoleStatus || hit.Hint != status || hit.Live != gfx.LivePolite || hit.Bounds.Width < 18 || hit.Bounds.X < position.Bounds.X || hit.Bounds.Right() > position.Bounds.Right() {
					t.Fatalf("part count inaccessible or clipped: %+v", hit)
				}
				if width == 160 && hit.Value != strconv.Itoa(part)+"/2" {
					t.Fatalf("missing compact counter %q", hit.Value)
				}
			}
			if err := d.Key(gfx.KeyEscape, 0); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
			if g.previewDetail != nil || len(f.sent) != 0 {
				t.Fatal("pager reloaded source or retained dialog")
			}
		})
	}
}
