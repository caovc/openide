package workbench

import (
	"os"
	"slices"
	"strconv"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
)

func gridSplitStations(lang i18n.Language, sas bool) *analysisGrid {
	page := gridFindData(8)
	page.QueryVersion = 1
	page.Rows[6][1] = nil
	page.SourceTotal = new(page.Total)
	req := datasession.Request{Op: "table", Name: page.Name, Limit: 100, ColumnLimit: 30, SortColumn: 1}
	f := newAnalysisGrid(page, req, lang, lang == i18n.Chinese)
	if sas {
		f.app.project.science.provider = &integrations.SAS
	}
	return f
}

func TestScienceGridSplitToolbar(t *testing.T) {
	for _, width := range []int{160, 191, 230, 260} {
		t.Run(strconv.Itoa(width), func(t *testing.T) {
			const lang = i18n.English
			f := gridSplitStations(lang, false)
			g, d := &f.tab.grid, f.driver(t)
			if err := d.Resize(width, 500); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
			analysisPaint(t, d)
			label := func(key string) string { return i18n.Shared(lang, key) }
			check := func(key string, menu, disabled bool) {
				t.Helper()
				h := gridScrollHit(t, d, label(key))
				b := h.Bounds
				if (h.Role == gfx.RoleMenuItem) != menu || h.Disabled != disabled || b.Width <= 0 || b.Height < 18 || b.X < 0 || b.Right() > float32(width) {
					t.Fatalf("%q clipped or in wrong surface at %d: %v role %v, disabled %v", key, width, b, h.Role, h.Disabled)
				}
			}
			const actions = "desktop.scienceGrid.actions"
			for _, key := range []string{"desktop.science.grid.find.toggle", "desktop.science.grid.overview", "ui.refresh", actions} {
				check(key, false, false)
			}
			overflow := width < gridViewMenuWidth
			if overflow {
				analysisClick(t, d, label(actions))
			}
			const slice = "desktop.science.grid.slice.open"
			check(slice, overflow, false)
			check("desktop.science.grid.listDrill.open", overflow, true)
			check("desktop.scienceGrid.details", width < gridDetailMenuWidth, false)
			analysisClick(t, d, label(slice))
			if !g.slice.open || g.actionsOpen || len(f.sent) != 0 {
				t.Fatal("slice was unreachable or sent a request from the narrow toolbar")
			}
		})
	}
}

func TestScienceGridSplitFindIME(t *testing.T) {
	for _, lang := range []i18n.Language{i18n.English, i18n.Chinese} {
		f := gridSplitStations(lang, lang == i18n.Chinese)
		g, d := &f.tab.grid, f.driver(t)
		must := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
		}
		g.startCells(0, 1, false)
		analysisClick(t, d, i18n.Shared(lang, "desktop.science.grid.find.toggle"))
		if lang == i18n.English {
			// Exercise both the asynchronous regex path and literal lookup.
			analysisClick(t, d, i18n.Shared(lang, "desktop.editorFind.regex"))
		}
		for _, width := range []int{580, 500, 480, 300, 580} {
			must(d.Resize(width, 420))
			analysisPaint(t, d)
			input := gridScrollHit(t, d, i18n.Shared(lang, "desktop.science.grid.find.input"))
			if input.ID != d.Snapshot().Focused || input.Bounds.Width < 90 || input.Bounds.Right() > float32(width) {
				t.Fatalf("find entry lost focus or usable width at %d: %+v", width, input.Bounds)
			}
			for _, candidate := range []string{"s", "[", "shang", "上海"} {
				must(d.Compose(candidate))
				if !g.find.field.GetEditor().CompositionActive() || g.find.key.query != "" || g.find.total != 0 ||
					g.find.pending || g.find.field.Invalid || g.currentRow() != 0 || g.active != 1 {
					t.Fatalf("preedit %q moved selection or started a search at %d: %q, row %d", candidate, width, g.find.key.query, g.currentRow())
				}
			}
		}
		must(d.Key(gfx.KeyEnter, 0))
		awaitGridFind(t, d, g)
		if g.find.field.GetEditor().CompositionActive() || g.find.key.query != "上海" || g.find.total != 2 || g.currentRow() != 4 || g.active != 2 {
			t.Fatalf("IME commit skipped the first match: %q at %d, %d", g.find.count, g.currentRow(), g.active)
		}
		must(d.Key(gfx.KeyEnter, 0))
		if g.currentRow() != 5 {
			t.Fatal("Enter after committing did not advance")
		}
		must(d.SelectText(0, 2))
		must(d.Compose("bei"))
		must(d.Key(gfx.KeyEscape, 0))
		if !g.find.open || g.currentRow() != 5 || g.find.key.query != "上海" || g.find.total != 2 {
			t.Fatal("Escape during composition dismissed Find or lost the previous match")
		}
		g.find.field.GetEditor().CancelComposition()
		analysisPaint(t, d)
		must(d.Key(gfx.KeyEscape, 0))
		if g.find.open || g.currentRow() != 0 || g.active != 1 || len(f.sent) != 0 {
			t.Fatal("Escape did not restore the original selection locally")
		}
	}
}

func TestScienceGridSplitFilterIME(t *testing.T) {
	for _, lang := range []i18n.Language{i18n.English, i18n.Chinese} {
		f := gridSplitStations(lang, lang == i18n.English)
		g, d := &f.tab.grid, f.driver(t)
		must := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
		}
		label := func(key string) string { return i18n.Shared(lang, key) }
		const open = "desktop.science.grid.filterRows"
		field := label("desktop.scienceGrid.filter")
		apply := label("desktop.scienceGrid.apply")
		draft := ""
		for _, width := range []int{580, 500, 480, 300, 580, 300} {
			must(d.Resize(width, 420))
			analysisPaint(t, d)
			if width < 360 {
				analysisClick(t, d, label(open))
			} else {
				analysisClick(t, d, field)
			}
			input := gridScrollHit(t, d, field)
			if input.ID != d.Snapshot().Focused || input.Bounds.Width < 140 || input.Bounds.Right() > float32(width) || g.filter.Text() != draft {
				t.Fatalf("filter lost width, draft or focus at %d: %+v, %q", width, input.Bounds, g.filter.Text())
			}
			if g.filter.Text() != "" {
				must(d.SelectText(0, 2))
			}
			must(d.Compose("shang"))
			if !g.filter.GetEditor().CompositionActive() || !gridScrollHit(t, d, apply).Disabled {
				t.Fatalf("filter allowed submitting a pinyin candidate at %d", width)
			}
			must(d.Key(gfx.KeyEscape, 0))
			if g.filterPopover != (width < 360) || len(f.sent) != 0 {
				t.Fatalf("filter exposed uncommitted input or dismissed its overlay at %d", width)
			}
			must(d.Compose("上海"))
			must(d.Key(gfx.KeyEnter, 0))
			draft = "上海"
			if g.filter.Text() != draft || gridScrollHit(t, d, apply).Disabled || len(f.sent) != 0 {
				t.Fatalf("first Enter did not just commit the candidate at %d: %q", width, g.filter.Text())
			}
		}
		must(d.Key(gfx.KeyEnter, 0))
		if len(f.sent) != 1 || f.sent[0].Query != "上海" || f.sent[0].SortColumn != 1 || g.filterPopover || g.request.Query != "" {
			t.Fatalf("expected exactly one sorted request after commit: %+v", f.sent)
		}
	}
}

func TestScienceGridSplitFilterRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 submits a committed row filter to R")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"zh-Hans"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	s := &p.science
	t.Cleanup(func() { a.closeScience(p) })
	a.sendScience(p, datasession.Request{Op: "execute", Code: `cities <- data.frame(id=1:4, city=c("北京","上海","深圳","上海")); View(cities)`})
	h.settleChain()
	tab := s.tables.recent
	if tab == nil || tab.page == nil || tab.page.Total != 4 || tab.grid.page != tab.page {
		t.Fatalf("no initial cities table: %.300s", s.console)
	}
	g, original := &tab.grid, tab.page
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		h.frames()
	}
	if _, ok := h.findPageHit(h.shared("desktop.science.grid.filterRows")); ok {
		h.sendNamed(h.shared("desktop.science.grid.filterRows"))
	} else {
		h.sendNamed(h.shared("desktop.scienceGrid.filter"))
	}
	must(h.driver.Compose("shang"))
	if !g.filter.GetEditor().CompositionActive() || !h.pageHit(h.shared("desktop.scienceGrid.apply")).Disabled {
		t.Fatal("uncommitted pinyin reached the filter controls")
	}
	must(h.driver.Compose("上海"))
	must(h.driver.Key(gfx.KeyEnter, 0))
	if g.filter.Text() != "上海" || s.busy || g.page != original || g.request.Query != "" {
		t.Fatal("confirming a candidate submitted a query to R")
	}
	must(h.driver.Key(gfx.KeyEnter, 0))
	h.settleChain()
	filtered := g.page
	if s.busy || g.stale || filtered == original || filtered.Total != 2 || filtered.SourceTotal == nil || *filtered.SourceTotal != 4 ||
		!slices.Equal(filtered.SourceRows, []int{2, 4}) || g.request.Query != "上海" {
		t.Fatalf("incorrect accepted rows for 上海: %+v", filtered)
	}
	h.sendNamed(h.shared(gridSummaryCollapse))
	h.sendNamed(h.shared("desktop.science.grid.find.toggle"))
	must(h.driver.Compose("shang"))
	must(h.driver.Type("上海"))
	if !g.summaryCollapsed || !g.find.open || g.find.total != 2 || g.currentRow() != 0 || g.active != 2 {
		t.Fatal("local Find failed in the collapsed filtered table")
	}
	must(h.driver.Key(gfx.KeyEnter, 0))
	if g.currentRow() != 1 || g.page != filtered || s.busy || g.raw(1, 1) == nil || *g.raw(1, 1) != "4" {
		t.Fatal("local Find lost the second source row or reloaded the page")
	}
	must(h.driver.Key(gfx.KeyEscape, 0))
	h.sendNamed(h.shared(gridSummaryExpand))
	h.sendNamed(h.shared("desktop.science.grid.clearFilters"))
	h.settleChain()
	if g.summaryCollapsed || g.find.open || s.busy || g.page.Total != 4 || g.request.Query != "" || g.filter.Text() != "" ||
		!slices.Equal(g.page.SourceRows, []int{1, 2, 3, 4}) {
		t.Fatalf("clearing did not restore all source rows: %+v", g.page)
	}
}

// Resizing a split should reveal a match without turning Find into a
// persistent scroll lock. Moving the selection also relinquishes the match.
func TestScienceGridSplitFindResize(t *testing.T) {
	const lang = i18n.English
	f := gridSplitStations(lang, false)
	g, d := &f.tab.grid, f.driver(t)
	analysisClick(t, d, i18n.Shared(lang, "desktop.science.grid.find.toggle"))
	if err := d.Type("武汉"); err != nil {
		t.Fatal(err)
	}
	awaitGridFind(t, d, g)
	resize := func(width int) {
		t.Helper()
		if err := d.Resize(width, 320); err != nil {
			t.Fatal(err)
		}
		analysisPaint(t, d)
		analysisPaint(t, d)
	}
	resize(191)
	checkSplitFindVisible(t, g)
	if g.currentRow() != 7 || g.active != 2 || g.state.Scroll.Offset <= 0 || g.state.Scroll.OffsetX <= 0 {
		t.Fatal("the last match wasn't brought into the smaller viewport")
	}
	at := center(g.body)
	if err := d.Scroll(gfx.ScrollEvent{X: at.X, Y: at.Y, DeltaY: -8000, Precise: true}); err != nil {
		t.Fatal(err)
	}
	analysisPaint(t, d)
	analysisPaint(t, d)
	if g.state.Scroll.Offset != 0 || g.currentRow() != 7 || !g.find.open {
		t.Fatal("Find prevented browsing other records")
	}
	r, ok := g.cellRect(0, 2)
	if !ok {
		t.Fatal("first record missing after scrolling")
	}
	pt := center(r)
	if err := d.Click(pt.X, pt.Y); err != nil {
		t.Fatal(err)
	}
	resize(184)
	if !g.find.open || g.active != 2 || g.currentRow() != 0 || g.state.Scroll.Offset != 0 || len(f.sent) != 0 {
		t.Fatal("resizing after selecting another cell moved back to the previous match")
	}
}
