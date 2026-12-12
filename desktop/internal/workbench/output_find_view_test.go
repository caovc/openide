package workbench

import (
	"strconv"
	"testing"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/uistyle"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestOutputFindBarLayoutAndComposition(t *testing.T) {
	for _, width := range []int{160, 299, 300, 640} {
		t.Run(strconv.Itoa(width), func(t *testing.T) {
			a := &App{systemLanguage: i18n.Chinese}
			a.theme, a.colors = lightLook()
			f := &outputFind{open: true, focus: true, current: 998, matches: make([]outputFindMatch, 1000), truncated: true}
			// Keep the known matches fixed while testing the bar independently
			// of a search worker and the surrounding tool window's minimum width.
			page := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
				ui.Column(c).Fill().Children(func() { a.outputFindBar(c, nil, f, nil, nil) })
			}})
			driver, err := app.NewDriver(ui.Configure(page, app.Config{Width: width, Height: 180}), nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(driver.Close)
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			must(driver.Pump())
			snapshot := driver.Snapshot()
			var controls []gfx.Rect
			for _, key := range []string{"desktop.runFind.field", "desktop.editorFind.previous", "desktop.editorFind.next", "native.searchOptions", "desktop.editorFind.close"} {
				label := i18n.Shared(a.language(), key)
				var rect gfx.Rect
				for _, hit := range snapshot.Hits {
					if !hit.IsLabel && hit.Label == label {
						rect = hit.Bounds
						break
					}
				}
				if rect.Width < 20 || rect.X < 0 || rect.Right() > float32(width) {
					t.Fatalf("%q missing or clipped: %+v", label, rect)
				}
				for _, other := range controls {
					if rect.X < other.Right() && other.X < rect.Right() && rect.Y < other.Bottom() && other.Y < rect.Bottom() {
						t.Fatalf("%q overlaps a control: %+v and %+v", label, rect, other)
					}
				}
				controls = append(controls, rect)
			}
			if stacked := controls[1].Y >= controls[0].Bottom(); stacked != (width < 300) {
				t.Fatalf("unexpected find bar rows: %+v", controls)
			}
			for _, key := range []gfx.Key{gfx.KeyEnter, gfx.KeyEscape} {
				must(driver.Compose("查"))
				must(driver.Pump())
				if !f.query.GetEditor().CompositionActive() {
					t.Fatal("find field did not receive composition")
				}
				must(driver.Key(key, 0))
				must(driver.Pump())
				if !f.open || f.current != 998 {
					t.Fatalf("find bar consumed %v during composition", key)
				}
			}
		})
	}
}
