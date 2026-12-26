package workbench

import (
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

func TestScienceGridPreviewRelayout(t *testing.T) {
	for _, swap := range []bool{false, true} {
		pad, short := strings.Repeat("\u200B", 10), "x"
		rows := [][]*string{{&pad, &pad, &short}, {&pad, &pad, &short}, {&pad, &pad, &short}}
		if swap {
			rows = [][]*string{{&pad, &pad, &pad}, {&pad, &pad, &pad}, {&short, &short, &short}}
		}
		page := gridQualityPage([]datasession.Column{{Name: "a"}, {Name: "b"}, {Name: "c"}}, rows)
		f := newAnalysisGrid(page, datasession.Request{}, i18n.English, false)
		g := &f.tab.grid
		g.startCells(0, 1, false)
		g.extendCells(2, 3)
		d, err := app.NewDriver(ui.Configure(f.page, app.Config{Width: 320, Height: 542}), nil)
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
		previewGridClick(t, d, v, 0, 3)
		check := func() {
			t.Helper()
			h, ok := v.state.HeaderRect(3)
			if !ok || v.active != 3 || v.state.Selected() != 0 || h.X < v.left+v.columns[0].Width-1 || h.Right() > v.left+g.viewport+1 {
				t.Fatalf("lost cursor on relayout: swap=%v, x=%v, width=%v, cell=%v", swap, v.state.Scroll.OffsetX, g.viewport, h)
			}
		}
		check()
		before := v.columns[1].Width
		g.showGridWhitespace(true)
		analysisPaint(t, d)
		check()
		if v.columns[1].Width <= before || v.state.Scroll.OffsetX <= 0 {
			t.Fatal("fixture did not move the last field beyond the original viewport")
		}
		if err := d.Resize(230, 542); err != nil {
			t.Fatal(err)
		}
		analysisPaint(t, d)
		check()
		v.state.Scroll.ScrollToX(0)
		analysisPaint(t, d)
		f.app.theme.Metrics.FontSizeM += 1
		analysisPaint(t, d)
		if v.state.Scroll.OffsetX != 0 || v.active != 3 || len(f.sent) != 0 {
			t.Fatal("repaint or font change snapped a manually scrolled preview back to the cursor")
		}
	}
}
