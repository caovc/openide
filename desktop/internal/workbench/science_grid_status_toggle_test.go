package workbench

import (
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/gfx"
)

const (
	gridSummaryCollapse = "desktop.science.grid.summary.collapse"
	gridSummaryExpand   = "desktop.science.grid.summary.expand"
)

func TestScienceGridStatusDisclosure(t *testing.T) {
	for _, lang := range []i18n.Language{i18n.English, i18n.Chinese} {
		for _, sas := range []bool{true, false} {
			f := gridCompactStatusFixture(lang, !sas, sas)
			g := &f.tab.grid
			d := f.driver(t)
			if err := d.Resize(320, 420); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
			page, req := g.page, g.request
			g.startCells(1, 2, false)
			analysisPaint(t, d)
			before := g.body.Y
			key := func(k gfx.Key) {
				t.Helper()
				if err := d.Key(k, 0); err != nil {
					t.Fatal(err)
				}
				analysisPaint(t, d)
			}
			button := func(expanded bool) gfx.Hit {
				t.Helper()
				label := gridSummaryCollapse
				if !expanded {
					label = gridSummaryExpand
				}
				h := gridScrollHit(t, d, i18n.Shared(lang, label))
				if h.Role != gfx.RoleButton || !h.Expandable || h.Expanded != expanded || !h.Focusable || h.Disabled ||
					!strings.Contains(h.Description, g.summary.matches) || !strings.Contains(h.Description, g.summary.order) ||
					h.Bounds.Width < 20 || h.Bounds.Right() > g.body.Right() {
					t.Fatalf("missing or inaccessible summary disclosure: %+v", h)
				}
				return h
			}
			start := button(true)
			for n := len(d.Snapshot().Hits) + 1; n > 0 && d.Snapshot().Focused != start.ID; n-- {
				key(gfx.KeyTab)
			}
			if d.Snapshot().Focused != start.ID {
				t.Fatal("summary is unreachable by Tab")
			}
			key(gfx.KeyEnter)
			if !g.summaryCollapsed || g.body.Y >= before || button(false).ID != start.ID || d.Snapshot().Focused != start.ID {
				t.Fatalf("collapsed summary did not free one row or keep focus: before %v now %v", before, g.body.Y)
			}
			for _, hit := range d.Snapshot().Hits {
				if hit.Label == i18n.Shared(lang, "desktop.science.grid.clearFilters") || hit.Label == i18n.Shared(lang, "desktop.science.grid.clearSort") {
					t.Fatal("collapsed bar retained a hidden clear action")
				}
			}
			var text strings.Builder
			for _, item := range d.Snapshot().Texts {
				text.WriteString(item.Value)
				text.WriteByte('\n')
			}
			for _, want := range []string{g.summary.filters, g.summary.shortMatches, g.summary.sortCount} {
				if want == "" || !strings.Contains(text.String(), want) {
					t.Fatalf("missing collapsed count %q in %s", want, text.String())
				}
			}
			key(gfx.KeySpace)
			if g.summaryCollapsed || g.body.Y != before || button(true).ID != start.ID || !g.canUndoGridFilter() ||
				len(f.sent) != 0 || g.page != page || !sameGridQuery(g.request, req) || g.currentRow() != 1 || g.active != 2 {
				t.Fatal("disclosure changed selection, query, undo or page")
			}
			clickGridSummary(t, d, lang, gridSummaryCollapse)
			// Another tab has its own preference. Accepting a different
			// window in this tab preserves the choice but replaces counts.
			other := gridCompactStatusFixture(lang, !sas, sas)
			next := *page
			next.Total = 20
			g.accept(&next, req, lang)
			analysisPaint(t, d)
			if !g.summaryCollapsed || other.tab.grid.summaryCollapsed || !strings.Contains(button(false).Description, "20") || len(f.sent) != 0 {
				t.Fatal("summary preference leaked across tabs or displayed an old count")
			}
		}
	}
}
