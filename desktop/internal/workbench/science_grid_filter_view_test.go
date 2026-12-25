package workbench

import (
	"testing"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestScienceGridFilterNarrow(t *testing.T) {
	for _, lang := range []i18n.Language{i18n.English, i18n.Chinese} {
		f := scienceGridScrollPage(lang, lang == i18n.Chinese, 8)
		g := &f.grid
		d, err := app.NewDriver(ui.Configure(f.page, app.Config{Width: 260, Height: 420}), nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(d.Close)
		must := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
		}
		label := func(key string) string { return i18n.Shared(lang, key) }
		click := func(key string) { t.Helper(); analysisClick(t, d, label(key)) }
		const open = "desktop.science.grid.filterRows"
		field := label("desktop.scienceGrid.filter")
		analysisPaint(t, d)
		button := gridScrollHit(t, d, label(open))
		if b := button.Bounds; b.Width < 20 || b.X < 0 || b.Right() > 260 || b.Right() > gridScrollHit(t, d, label("desktop.science.grid.find.toggle")).Bounds.X {
			t.Fatalf("collapsed filter is clipped or overlaps find: %+v", b)
		}
		click(open)
		input := gridScrollHit(t, d, field)
		if !g.filterPopover || !g.scrollBlocked() || input.Bounds.Width < 152 || input.Bounds.Right() > 260 || d.Snapshot().Focused != input.ID {
			t.Fatalf("filter did not open with a usable, focused field: %+v", input.Bounds)
		}
		must(d.Type("East"))
		must(d.Key(gfx.KeyEscape, 0))
		if g.filterPopover || g.scrollBlocked() || len(f.sent) != 0 || g.filter.Text() != "East" || g.request.Query != "" {
			t.Fatal("Escape discarded or applied the filter draft")
		}
		must(d.Resize(480, 420))
		analysisPaint(t, d)
		if b := gridScrollHit(t, d, field).Bounds; b.Width < 150 || g.filter.Text() != "East" {
			t.Fatalf("resizing lost the inline filter: %+v", b)
		}
		must(d.Resize(260, 420))
		analysisPaint(t, d)
		click(open)
		must(d.Key(gfx.KeyEnter, 0))
		if g.filterPopover || len(f.sent) != 1 || f.sent[0].Query != "East" || f.sent[0].SortColumn != 1 || g.request.Query != "" {
			t.Fatalf("expected one sorted table read on Enter, got %+v", f.sent)
		}
		next := *g.page
		g.accept(&next, f.sent[0], lang)
		analysisPaint(t, d)
		click(open)
		// The Chinese summary and field clear buttons share a label.
		// Only the one in the focused editor's popover clears its text.
		input = gridScrollHit(t, d, field)
		var clear gfx.Hit
		for _, item := range d.Snapshot().Hits {
			if !item.IsLabel && !item.Disabled && item.Label == label("desktop.scienceGrid.clear") && item.Layer == input.Layer && item.Scope == input.Scope {
				clear = item
			}
		}
		if clear.ID.IsZero() {
			t.Fatal("missing clear action in row filter")
		}
		point := center(clear.Bounds)
		must(d.Click(point.X, point.Y))
		if g.filterPopover || len(f.sent) != 2 || f.sent[1].Query != "" || g.request.Query != "East" {
			t.Fatalf("clear %v: open=%v text=%q accepted=%q sent=%+v", lang, g.filterPopover, g.filter.Text(), g.request.Query, f.sent)
		}
	}
}
