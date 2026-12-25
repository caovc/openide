package workbench

import (
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestScienceGridFindSelectColumn(t *testing.T) {
	for _, width := range []int{160, 260, 520, 840} {
		t.Run(strconv.Itoa(width), func(t *testing.T) {
			lang := i18n.English
			if width == 260 || width == 840 {
				lang = i18n.Chinese
			}
			g, cfg := gridFindPage(t, lang, width < 520, 8, width)
			g.page.Rows[0][1], g.page.Rows[2][2] = new("East"), new("Eastland")
			g.hideOtherColumns([]int{1, 2, 5})
			g.toggleFrozenRow(5)
			d, err := app.NewDriver(cfg, nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(d.Close)
			paint := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
				analysisPaint(t, d)
			}
			analysisPaint(t, d)
			analysisClick(t, d, i18n.Shared(lang, "desktop.science.grid.find.toggle"))
			selectLabel := i18n.Shared(lang, "desktop.science.grid.find.selectColumn")
			if hit := gridScrollHit(t, d, selectLabel); !hit.Disabled {
				t.Fatal("empty search offered a selection")
			}
			analysisClick(t, d, i18n.Shared(lang, "desktop.science.grid.find.whole"))
			paint(d.Type("east"))
			paint(d.Key(gfx.KeyEnter, ui.Shift))
			if g.find.total != 5 || g.find.reveal != 3 || g.currentRow() != 5 {
				t.Fatal("expected one city and four region matches, ending at the pinned row")
			}
			if width < 520 {
				shown := false
				for _, item := range d.Snapshot().Texts {
					if item.Value == g.find.compactLocation {
						shown = true
					}
				}
				if !shown {
					t.Fatalf("clipped result coordinates %q", g.find.compactLocation)
				}
			}
			hit := gridScrollHit(t, d, selectLabel)
			next := gridScrollHit(t, d, i18n.Shared(lang, "desktop.science.grid.find.next"))
			closeHit := gridScrollHit(t, d, i18n.Shared(lang, "desktop.science.grid.find.close"))
			if hit.Disabled || hit.Bounds.Width < 20 || hit.Bounds.X < next.Bounds.Right()-1 || hit.Bounds.Right() > closeHit.Bounds.X+1 ||
				closeHit.Bounds.Right() > float32(width)+1 || !strings.Contains(hit.Hint, gridFindColumnKeys) || !strings.Contains(hit.Hint, "8") || !strings.Contains(hit.Hint, "3") {
				t.Fatalf("missing loaded-column scope or clipped button: %+v", hit)
			}
			if width == 160 || width == 840 {
				paint(d.Key(gfx.KeyEnter, ui.Alt))
			} else {
				analysisClick(t, d, selectLabel)
			}
			analysisPaint(t, d)
			if g.find.open || g.find.gridFindSession != nil || g.active != 3 || g.currentRow() != 5 || !g.columnShown(3) || g.columnShown(4) ||
				g.bodySelected.Len() != 3 || d.Snapshot().Focused != g.frozenCells.At(3) || !slices.Equal(g.selectedFields().rows, []int{0, 1, 4, 5}) {
				t.Fatalf("wrong selection %v, cursor %d/%d, display %v, focus %v", g.selectedFields().rows, g.currentRow(), g.active, g.display, d.Snapshot().Focused)
			}
			save, copied := treeCopyText, ""
			t.Cleanup(func() { treeCopyText = save })
			treeCopyText = func(text string) error { copied = text; return nil }
			paint(d.Chord(ui.Primary, "c"))
			if copied != "East\nEast\nEast\nEast" {
				t.Fatalf("copied cells outside the matching field: %q", copied)
			}
		})
	}
}

func TestScienceGridFindSelectLongValues(t *testing.T) {
	g, cfg := gridFindPage(t, i18n.English, false, 8, 630)
	prefix := strings.Repeat("x", gridFindLiveBytes+128)
	for i, value := range []string{"🌱A", "🌱a", "🌱B", "", "🌱C", "🌱A ", "NA", "🌱B"} {
		g.page.Rows[i][1] = new(prefix + value)
	}
	g.page.Rows[3][1] = nil
	d, err := app.NewDriver(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	analysisPaint(t, d)
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.find.toggle"))
	analysisClick(t, d, i18n.Shared(g.language, "desktop.editorFind.case"))
	analysisClick(t, d, i18n.Shared(g.language, "desktop.editorFind.regex"))
	if err := d.Type("🌱[AB]$"); err != nil {
		t.Fatal(err)
	}
	awaitGridFind(t, d, g)
	if g.find.total != 3 || g.find.small {
		t.Fatalf("wrong full-value result %d", g.find.total)
	}
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.find.selectColumn"))
	clipboard, err := g.selectionTSV()
	if err != nil || clipboard != prefix+"🌱A\n"+prefix+"🌱B\n"+prefix+"🌱B" || !slices.Equal(g.selectedFields().rows, []int{0, 2, 7}) {
		t.Fatalf("selection used a clipped value: rows %v, copied %d bytes, err %v", g.selectedFields().rows, len(clipboard), err)
	}
}

func TestScienceGridFindSelectProjected(t *testing.T) {
	f := projectedPinGrid(i18n.English, false)
	g := &f.tab.grid
	g.page.PinColumns[0].Values[2] = new("confirmed twice")
	d := f.driver(t)
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.find.toggle"))
	if err := d.Type("confirmed"); err != nil {
		t.Fatal(err)
	}
	awaitGridFind(t, d, g)
	if !strings.Contains(g.find.selectionHint, "#34") {
		t.Fatalf("search lost projected column identity: %s", g.find.selectionHint)
	}
	g.find.pending = true
	if g.selectFindColumn() {
		t.Fatal("selected a pending result")
	}
	g.find.pending = false
	g.page.Stale = true
	if g.selectFindColumn() {
		t.Fatal("selected a stale page")
	}
	g.page.Stale = false
	g.find.field.SetText("new term")
	if g.selectFindColumn() {
		t.Fatal("selected the preceding query")
	}
	g.find.field.SetText("confirmed")
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.find.selectColumn"))
	if text, err := g.selectionTSV(); err != nil || text != "confirmed\nconfirmed twice" || g.active != 3 || len(f.sent) != 0 {
		t.Fatalf("copied the wrong projected field %q: %v", text, err)
	}
	g.toggleFrozenColumn(3)
	if g.selected.Len() != 0 || g.active != 0 {
		t.Fatal("unpinning left a retired projection selected")
	}
}

func TestScienceGridFindSelectColumnRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises Find in a real Ark tab")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	send := func(req datasession.Request) { t.Helper(); a.sendScience(p, req); h.settleChain() }
	send(datasession.Request{Op: "execute", Code: `find_set <- data.frame(id=1:120, city=rep("North",120), other=rep("South",120))
find_set$city[c(118,116,5)] <- c("East", "East Bay", "East")
find_set$other[117] <- "East"
find_set$city[119] <- NA_character_`})
	send(datasession.Request{Op: "table", Name: "find_set", SortColumn: 1, Descending: true, Limit: 50, ColumnLimit: 3})
	tab := p.science.tables.recent
	if tab == nil || tab.page == nil || tab.page.Total != 120 || len(tab.page.Rows) != 50 {
		t.Fatal("expected 50 loaded rows of 120")
	}
	g := &tab.grid
	before, query := g.page, gridQuerySnapshot(g.request)
	h.sendNamed(h.shared("desktop.science.grid.find.toggle"))
	h.frames()
	if err := h.driver.Type("East"); err != nil {
		t.Fatal(err)
	}
	h.frames()
	if g.find.total != 3 || g.currentRow() != 2 || g.active != 2 {
		t.Fatal("expected two city matches and a hit in another field")
	}
	if err := h.driver.Key(gfx.KeyEnter, ui.Alt); err != nil {
		t.Fatal(err)
	}
	h.frames()
	if text, err := g.selectionTSV(); err != nil || text != "East\nEast Bay" || g.find.open || g.page != before ||
		!sameGridQuery(g.request, query) || !slices.Equal(g.selectedFields().rows, []int{2, 4}) || h.driver.Snapshot().Focused != g.state.Rows().At(2) {
		t.Fatalf("Alt+Enter changed the query or selected the wrong cells: %q, %v", text, err)
	}
	if err := h.driver.Key(gfx.KeyF10, ui.Shift); err != nil {
		t.Fatal(err)
	}
	h.frames()
	h.sendNamed(h.shared("desktop.science.grid.keep.only"))
	h.frames()
	if !g.open || len(g.filters) != 1 || g.filters[0].Column != 2 || g.filters[0].Op != "in" || !slices.Equal(g.filters[0].Values, []string{"East", "East Bay"}) || g.page != before {
		t.Fatal("a local Find selection must only propose a draft")
	}
	h.sendNamed(h.shared("desktop.scienceQuery.apply"))
	h.settleChain()
	if !slices.Equal(g.page.SourceRows, []int{118, 116, 5}) {
		t.Fatalf("wrong rows after applying the filter: %v", g.page.SourceRows)
	}
	h.sendNamed(h.shared("desktop.science.grid.undoFilter"))
	h.settleChain()
	if g.page.Total != 120 || !sameGridQuery(g.request, query) {
		t.Fatal("undo lost the original sort or scope")
	}
}
