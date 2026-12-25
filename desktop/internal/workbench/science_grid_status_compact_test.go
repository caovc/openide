package workbench

import (
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
)

func gridCompactStatusFixture(lang i18n.Language, dark, sas bool) *analysisGrid {
	f := queryPreviewGrid(lang, dark)
	if sas {
		f.app.project.science.provider = &integrations.SAS
	}
	g := &f.tab.grid
	r := g.request
	r.FilterDraft = append(cloneQueryFilters(r.Filters), datasession.Filter{Column: 3, Op: "gt", Value: "10", Paused: true})
	page := *g.page
	if sas {
		page.SourceTotal = nil
	}
	g.accept(&page, r, lang)
	f.tab.page = &page
	f.tab.request = r
	before := r
	before.Filters = []datasession.Filter{{Column: 2, Op: "in", Values: []string{"A", "B"}}}
	before.FilterDraft = nil
	g.offerFilterUndo(before, r)
	return f
}

func TestScienceGridStatusWidths(t *testing.T) {
	for _, tc := range []struct {
		lang i18n.Language
		sas  bool
	}{
		{i18n.Chinese, true}, {i18n.English, true}, {i18n.English, false},
	} {
		lang, sas := tc.lang, tc.sas
		f := gridCompactStatusFixture(lang, !sas, sas)
		g := &f.tab.grid
		d := f.driver(t)
		page, req := g.page, g.request
		for _, width := range []int{320, 500, 960, 260} {
			if err := d.Resize(width, 480); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
			analysisPaint(t, d)
			hit := func(key string) gfx.Hit {
				t.Helper()
				control := gridScrollHit(t, d, i18n.Shared(lang, key))
				if b := control.Bounds; b.Width < 20 || b.X < 0 || b.Right() > float32(width) || control.Disabled {
					t.Fatalf("inaccessible %s in %d pixels: %+v", key, width, b)
				}
				return control
			}
			clearFilters, clearOrder := hit("desktop.science.grid.clearFilters"), hit("desktop.science.grid.clearSort")
			if (clearFilters.Bounds.Y < clearOrder.Bounds.Y) != (width < 480) {
				t.Fatalf("filter and sort layout at %d px: %+v %+v", width, clearFilters.Bounds, clearOrder.Bounds)
			}
			hit("desktop.science.grid.undoFilter")
			if !sas {
				preview := hit("desktop.science.grid.queryPreview.open")
				copyCode := hit("desktop.science.objects.copyExpression")
				if preview.Bounds.X < clearOrder.Bounds.Right() || copyCode.Bounds.X < preview.Bounds.Right() {
					t.Fatalf("overlapping query controls in %d pixels", width)
				}
			}
			var lines strings.Builder
			for _, item := range d.Snapshot().Texts {
				lines.WriteString(item.Value)
				lines.WriteByte('\n')
			}
			matches, order := g.summary.matches, g.summary.order
			if width < 300 || sas && width < 640 {
				matches = g.summary.shortMatches
			}
			if width < 600 {
				order = g.summary.shortOrder
			}
			if sas {
				if page.SourceTotal != nil || !strings.Contains(g.summary.shortMatches, "?") || strings.Contains(g.summary.matches, "%") {
					t.Fatal("SAS summary assumed a source total")
				}
				if matches != g.summary.matches {
					if h := gridScrollHit(t, d, g.summary.matches); h.Role != gfx.RoleStatus || h.Focusable {
						t.Fatal("compact summary lost its unknown denominator explanation")
					}
				}
			}
			if order != g.summary.order {
				if full := gridScrollHit(t, d, g.summary.order); full.Role != gfx.RoleStatus || full.Focusable {
					t.Fatal("short order lost its accessible name or added a tab stop")
				}
			}
			for _, label := range []string{g.summary.filters, matches, order} {
				if !strings.Contains(lines.String(), label) {
					t.Fatalf("cropped status %q at width %d: %s", label, width, lines.String())
				}
			}
			if g.page != page || !sameGridQuery(g.request, req) || len(f.sent) != 0 {
				t.Fatal("resize requested another page or rewrote the query")
			}
		}
		clickGridSummary(t, d, lang, "desktop.science.grid.clearSort")
		clickGridSummary(t, d, lang, "desktop.science.grid.clearFilters")
		clickGridSummary(t, d, lang, "desktop.science.grid.undoFilter")
		if len(f.sent) != 3 || f.sent[0].SortColumn != 0 || len(f.sent[0].FilterDraft) != 3 || len(f.sent[1].Filters) != 0 || f.sent[1].SortColumn != 3 ||
			len(f.sent[2].Filters) != 1 || f.sent[2].Filters[0].Op != "in" || g.canUndoGridFilter() || !sameGridQuery(req, g.request) {
			t.Fatalf("wrong action in the compact summary: %+v", f.sent)
		}
	}
}

func clickGridSummary(t *testing.T, d *app.Driver, lang i18n.Language, key string) {
	t.Helper()
	analysisClick(t, d, i18n.Shared(lang, key))
}

func TestScienceGridUndoAvailability(t *testing.T) {
	g := &gridCompactStatusFixture(i18n.English, false, false).tab.grid
	if !g.canUndoGridFilter() {
		t.Fatal("missing undo")
	}
	if n := testing.AllocsPerRun(30, func() {
		if !g.canUndoGridFilter() {
			t.Fatal("lost undo")
		}
	}); n != 0 {
		t.Fatalf("idle summary copied the undo request: %.0f allocations", n)
	}
	g.request.Query = "changed"
	if g.canUndoGridFilter() {
		t.Fatal("a changed query retained its undo button")
	}
}

func TestScienceGridFindStatusAccessible(t *testing.T) {
	g, cfg := gridFindPage(t, i18n.English, true, 8, 320)
	d, err := app.NewDriver(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	analysisPaint(t, d)
	gridFindClick(t, d, i18n.Shared(g.language, "desktop.science.grid.find.toggle"))
	if err := d.Type("East"); err != nil {
		t.Fatal(err)
	}
	awaitGridFind(t, d, g)
	check := func(label, where string) {
		t.Helper()
		hit := gridScrollHit(t, d, label)
		if hit.Role != gfx.RoleStatus || hit.Live != gfx.LivePolite || hit.Focusable || hit.Value != where || d.Snapshot().Focused == hit.ID {
			t.Fatalf("find status missing or stole input focus: %+v", hit)
		}
	}
	check("1 / 4", "Row 1 · Column 3")
	if err := d.Key(gfx.KeyF3, 0); err != nil {
		t.Fatal(err)
	}
	awaitGridFind(t, d, g)
	check("2 / 4", "Row 2 · Column 3")
	gridFindClick(t, d, i18n.Shared(g.language, "desktop.editorFind.regex"))
	if err := d.Type("["); err != nil {
		t.Fatal(err)
	}
	awaitGridFind(t, d, g)
	check(g.find.problem.label(g.language), "")
}
