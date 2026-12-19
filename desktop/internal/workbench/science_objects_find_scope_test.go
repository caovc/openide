package workbench

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func scienceFindReadings(offset int) []datasession.Object {
	items := make([]datasession.Object, min(scienceObjectPage, 120-offset))
	for i := range items {
		n := offset + i + 1
		items[i] = datasession.Object{Name: fmt.Sprintf("sample_%03d", n), Position: n, Type: "integer", Summary: fmt.Sprint(n)}
	}
	return items
}

// Both report and its second child have three pages. The duplicate label
// on the first child must not affect either the search or the copied path.
func prepareScienceFindScope(t *testing.T, s *scienceState, offset int) *scienceObjectCatalog {
	t.Helper()
	s.provider = &integrations.R
	s.objects = []datasession.Object{{Name: "report", Type: "list", ChildCount: 120}}
	v := &s.panels.objects
	v.sync(s.objects, false)
	page := make([]datasession.Object, scienceObjectPage)
	page[0] = datasession.Object{Name: "group", Type: "list", ChildCount: 3}
	page[1] = datasession.Object{Name: "group", Type: "list", ChildCount: 120}
	for i := 2; i < len(page); i++ {
		page[i] = datasession.Object{Name: fmt.Sprintf("region_%d", i+1), Type: "NULL"}
	}
	v.pending = v.rows[0].key
	v.receive(v.rows[0].request("children"), datasession.Response{OK: true, Children: page}, nil)
	child := v.rows[2]
	req := child.request("children")
	req.Offset = offset
	v.pending = child.key
	v.receive(req, datasession.Response{OK: true, Children: scienceFindReadings(offset)}, nil)
	v.sync(s.objects, false)
	v.selected = v.rows[3].key
	if !slices.Equal(v.rows[3].path, []int{2, offset + 1}) {
		t.Fatal("missing regular child page")
	}
	return v
}

func showScienceFindPage(t *testing.T, s *scienceState, offset int) {
	t.Helper()
	v := &s.panels.objects
	var req datasession.Request
	var ok bool
	if !v.findAnswered {
		v.query.SetText("sample")
		v.sync(s.objects, false)
		req, ok = v.objectFindRequest(false)
	} else {
		req, ok = v.objectFindPage(false, offset)
	}
	if !ok || req.Name != "report" || !slices.Equal(req.ObjectPath, []int{2}) || req.Query != "sample" ||
		req.Op != "objectFind" || req.Offset != offset || req.Limit != scienceObjectPage || req.Code != "" || !req.Silent {
		t.Fatalf("wrong branch or hit page: %+v", req)
	}
	if _, duplicate := v.objectFindPage(false, offset); duplicate {
		t.Fatal("accepted a duplicate page request")
	}
	hits := scienceFindReadings(offset)
	reply := datasession.Response{OK: true, ObjectFind: &datasession.ObjectFind{
		ChildCount: 120, Matched: 120, More: offset+len(hits) < 120, Matches: hits,
	}}
	if !v.acceptObjectFind(req, reply) || v.acceptObjectFind(req, reply) {
		t.Fatal("a hit page must be accepted exactly once")
	}
	v.sync(s.objects, false)
	if len(v.indices) != len(hits)+2 || v.matches != len(hits) || v.findMatched != 120 ||
		!slices.Equal(v.visible(2).path, []int{2, offset + 1}) ||
		!slices.Equal(v.visible(len(v.indices)-1).path, []int{2, offset + len(hits)}) {
		t.Fatalf("hit page at %d lost ancestors or repeated regular page hits: %v", offset, v.indices)
	}
	if _, repeated := v.objectFindRequest(false); repeated {
		t.Fatal("redraw automatically requested another page")
	}
}

func TestScienceObjectFindNestedPages(t *testing.T) {
	s := &scienceState{}
	v := prepareScienceFindScope(t, s, 50)
	firstKey, count := v.selected, len(v.rows)
	for _, offset := range []int{0, 50, 100, 50, 0} {
		showScienceFindPage(t, s, offset)
	}
	v.query.SetText("")
	v.sync(s.objects, false)
	if len(v.rows) != count || v.selected != firstKey || v.rows[3].key != firstKey || v.rows[2].offset != 50 ||
		v.findPositions != nil || !slices.Equal(v.rows[3].path, []int{2, 51}) {
		t.Fatal("clearing search failed to restore the original page and selected child")
	}
}

func TestScienceObjectFindCappedLastPage(t *testing.T) {
	s := &scienceState{}
	v := prepareScienceFindScope(t, s, 0)
	showScienceFindPage(t, s, 0)
	// Jump to the penultimate page without issuing 1998 redundant scans.
	const limit = scienceObjectFindLimit
	v.rows[2].item.ChildCount = limit + 1
	v.findOffset, v.findMatched, v.findTruncated = limit-2*scienceObjectPage, limit, true
	req, ok := v.objectFindPage(false, limit-scienceObjectPage)
	if !ok {
		t.Fatal("last page of the bounded scan was unreachable")
	}
	hits := make([]datasession.Object, scienceObjectPage)
	for i := range hits {
		hits[i] = datasession.Object{Name: "sample", Position: req.Offset + i + 1}
	}
	// Neither a larger matched count nor a stale More flag may extend the
	// source cap. The ordinary first page must not reappear below these hits.
	reply := datasession.Response{OK: true, ObjectFind: &datasession.ObjectFind{
		ChildCount: limit + 1, Matched: limit + 1, Matches: hits, More: true, Truncated: true,
	}}
	beyond := req
	beyond.Offset = limit
	if v.acceptObjectFind(beyond, reply) || !v.acceptObjectFind(req, reply) {
		t.Fatal("accepted an out-of-range page or lost its valid reply")
	}
	v.sync(s.objects, false)
	previous, next := v.objectFindOffsets()
	if !v.findTruncated || v.findMatched != limit || v.matches != scienceObjectPage || previous != limit-2*scienceObjectPage ||
		next >= 0 || !slices.Equal(v.visible(scienceObjectPage+1).path, []int{2, limit}) {
		t.Fatalf("last page crossed the cap or repeated earlier results: matches=%d, previous=%d, next=%d", v.matches, previous, next)
	}
	if _, ok := v.objectFindPage(false, limit); ok {
		t.Fatal("requested an offset past the scan cap")
	}
}

func TestScienceObjectFindShortenedLoadedName(t *testing.T) {
	s := &scienceState{}
	v := prepareScienceFindScope(t, s, 50)
	loaded := v.rows[3]
	loaded.item.Name = strings.Repeat("物", 255) + "…"
	v.query.SetText("tail")
	v.sync(s.objects, false)
	req, ok := v.objectFindRequest(false)
	match := *loaded.item
	match.Position = 51
	reply := datasession.Response{OK: true, ObjectFind: &datasession.ObjectFind{
		ChildCount: 120, Matched: 1, Matches: []datasession.Object{match},
	}}
	if !ok || !v.acceptObjectFind(req, reply) {
		t.Fatal("missing long-name search")
	}
	v.sync(s.objects, false)
	if v.matches != 1 || len(v.indices) != 3 || v.visible(2).key != loaded.key || len(v.rows) != 101 {
		t.Fatal("a match beyond the shortened label must reuse its loaded row")
	}
}

func TestScienceObjectFindTemporarySubtreeAndLateReply(t *testing.T) {
	s := &scienceState{}
	v := prepareScienceFindScope(t, s, 50)
	count := len(v.rows)
	v.query.SetText("needle")
	v.sync(s.objects, false)
	req, ok := v.objectFindRequest(false)
	reply := datasession.Response{OK: true, ObjectFind: &datasession.ObjectFind{ChildCount: 120, Matched: 2, Matches: []datasession.Object{
		{Name: "needle", Type: "list", Position: 20, ChildCount: 1}, {Name: "needle", Type: "list", Position: 117, ChildCount: 1},
	}}}
	if !ok || !v.acceptObjectFind(req, reply) {
		t.Fatal("cannot search nested list")
	}
	v.sync(s.objects, false)
	first := v.visible(2)
	if !slices.Equal(first.path, []int{2, 20}) || !slices.Equal(v.visible(3).path, []int{2, 117}) ||
		!slices.Equal(v.rows[4].path, []int{2, 51}) {
		t.Fatal("hits were not merged in source order around the loaded page")
	}
	v.pending = first.key
	v.receive(first.request("children"), datasession.Response{OK: true, Children: []datasession.Object{
		{Name: "needle inner", Type: "list", ChildCount: 1},
	}}, nil)
	v.sync(s.objects, false)
	inner := v.visible(3)
	if !slices.Equal(inner.path, []int{2, 20, 1}) || inner.item.Name != "needle inner" {
		t.Fatal("temporary search result did not expand in its own branch")
	}
	v.selected, v.pending = inner.key, inner.key
	v.query.SetText("later")
	v.sync(s.objects, false)
	v.receive(inner.request("children"), datasession.Response{OK: true, Children: []datasession.Object{{Name: "late"}}}, nil)
	if len(v.rows) != count || v.pending != 0 || v.currentRow(first) || v.currentRow(inner) {
		t.Fatal("a temporary descendant or late child reply survived changing the query")
	}
	late, ok := v.objectFindRequest(false)
	if !ok || !slices.Equal(late.ObjectPath, []int{2}) {
		t.Fatal("search moved to the outer list")
	}
	v.collapse(2)
	if v.acceptObjectFind(late, reply) || v.findToken != 0 || v.rows[2].count != 0 || len(v.rows) != scienceObjectPage+1 {
		t.Fatal("a late search reply reopened a collapsed branch")
	}
	v.query.SetText("")
	v.sync(s.objects, false)
	if v.selected != v.rows[2].key {
		t.Fatal("clearing a search restored a key from a collapsed branch")
	}
}

func TestScienceObjectFindNarrowControls(t *testing.T) {
	for _, lang := range []i18n.Language{i18n.English, i18n.Chinese} {
		t.Run(lang.Code(), func(t *testing.T) {
			a, page := scienceCatalogPage(lang, lang == i18n.Chinese, shellPanelMin, itemScienceVariables)
			s := &a.project.science
			prepareScienceFindScope(t, s, 0)
			showScienceFindPage(t, s, 0)
			showScienceFindPage(t, s, 50)
			driver, err := app.NewDriver(ui.Configure(page, app.Config{Width: 880, Height: 480}), nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(driver.Close)
			if err := driver.Pump(); err != nil {
				t.Fatal(err)
			}
			f := scienceCatalogFrame{t, page, driver, driver.Snapshot(), lang}
			load := f.buttons("desktop.science.import.title", 1)
			clearGlobal := f.buttons("desktop.science.objects.clearGlobal", 1)
			collapse := f.buttons("desktop.science.objects.collapse", 1)
			if load.X < 0 || load.Right() > clearGlobal.X || clearGlobal.Right() > collapse.X ||
				load.Y != collapse.Y || clearGlobal.Y != collapse.Y {
				t.Fatalf("clipped object controls: %+v %+v %+v", load, clearGlobal, collapse)
			}
			previous := f.buttons("desktop.science.objects.findPrevious", 1)
			next := f.buttons("desktop.science.objects.findNext", 1)
			if previous.Width != shellHideSize || next.Width != shellHideSize || previous.Right() > next.X || next.Right() > shellPanelMin {
				t.Fatalf("clipped search navigation: %+v %+v", previous, next)
			}
			f.text("report[[2]]")
			f.text(i18n.SharedFormat(lang, "desktop.science.objects.findRangeCompact", map[string]string{
				"first": "51", "last": "100", "total": "120",
			}))
			for _, hit := range f.snap.Hits {
				if !hit.IsLabel && hit.Label == i18n.Shared(lang, "desktop.science.objects.next") {
					t.Fatal("regular child pagination could replace the searched branch")
				}
			}
		})
	}
}

func TestScienceObjectFindCappedArk(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" || os.Getenv("OPENIDE_TEST_ARK_ADAPTER") == "" {
		t.Skip("set OPENIDE_TEST_R and OPENIDE_TEST_ARK_ADAPTER")
	}
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	a.sendScience(p, datasession.Request{Op: "execute", Code: `wide <- setNames(vector("list", 100001L), rep("hit", 100001L))`})
	h.settleChain()
	a.openToolWindow(itemScienceVariables)
	h.redraw()
	v := &s.panels.objects
	h.click(center(h.hit(v.tree.DisclosureID(0))))
	h.settleChain()
	h.clickLabeled(h.shared("desktop.science.panels.variables"))
	h.typeText("hit")
	h.settleChain()
	check := func(offset int) {
		t.Helper()
		if !v.findTruncated || v.findMatched != scienceObjectFindLimit || v.findTotal != scienceObjectFindLimit+1 ||
			v.findOffset != offset || v.matches != scienceObjectPage || len(v.indices) != scienceObjectPage+1 ||
			!slices.Equal(v.visible(1).path, []int{offset + 1}) ||
			!slices.Equal(v.visible(scienceObjectPage).path, []int{offset + scienceObjectPage}) {
			t.Fatalf("capped scan at %d: truncated=%t matches=%d/%d offset=%d", offset, v.findTruncated, v.matches, v.findMatched, v.findOffset)
		}
	}
	check(0)
	h.clickShared("desktop.science.objects.findNext")
	h.settleChain()
	check(scienceObjectPage)
	h.clickShared("desktop.science.objects.findPrevious")
	h.settleChain()
	check(0)
}

func TestScienceObjectFindNestedArk(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" || os.Getenv("OPENIDE_TEST_ARK_ADAPTER") == "" {
		t.Skip("set OPENIDE_TEST_R and OPENIDE_TEST_ARK_ADAPTER")
	}
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	a.sendScience(p, datasession.Request{Op: "execute", Code: `report <- local({
  x <- vector("list", 120)
  x[[1]] <- list(1, 2, 3)
  x[[2]] <- setNames(as.list(1:120), sprintf("sample_%03d", 1:120))
  names(x[[2]])[5] <- paste0("sample_005", strrep("x", 256), "tail")
  names(x)[1:2] <- c("group", "group")
  x
})`})
	h.settleChain()
	a.openToolWindow(itemScienceVariables)
	h.redraw()
	v := &s.panels.objects
	for _, index := range []int{0, 2} {
		h.click(center(h.hit(v.tree.DisclosureID(index))))
		h.settleChain()
	}
	h.click(center(h.hit(v.tree.RowID(3))))
	h.clickLabeled(h.shared("desktop.science.panels.variables"))
	v.tree.Scroll.ScrollTo(19.5 * v.tree.RowHeight)
	h.redraw()
	first := v.tree.Scroll.Offset
	selected, console := v.selected, s.console
	if first != 19.5*v.tree.RowHeight || selected != v.rows[3].key {
		t.Fatal("missing scrolled selection before searching")
	}
	h.typeText("sample")
	h.settleChain()
	check := func(offset, count int) {
		t.Helper()
		if v.findMatched != 120 || v.findOffset != offset || v.matches != count || len(v.indices) != count+2 ||
			!slices.Equal(v.visible(2).path, []int{2, offset + 1}) || s.console != console {
			t.Fatalf("nested page offset=%d, matches=%d/%d, visible=%d", v.findOffset, v.matches, v.findMatched, len(v.indices))
		}
	}
	check(0, 50)
	h.clickShared("desktop.science.objects.findNext")
	h.settleChain()
	check(50, 50)
	h.clickShared("desktop.science.objects.findNext")
	h.settleChain()
	check(100, 20)
	h.clickShared("desktop.science.objects.findPrevious")
	h.settleChain()
	check(50, 50)
	h.clickLabeled(h.shared("desktop.science.panels.variables"))
	h.key(gfx.KeyEscape)
	h.settleChain()
	restored := v.tree.Scroll.Offset
	if v.selected != selected || restored != first || len(v.rows) != 101 || v.query.Text() != "" || v.findKey != 0 {
		t.Fatalf("Esc lost the original branch, selection or scroll position: first=%.1f, restored=%.1f", first, restored)
	}
	h.clickLabeled(h.shared("desktop.science.panels.variables"))
	h.typeText("tail")
	h.settleChain()
	if v.findMatched != 1 || v.matches != 1 || len(v.indices) != 3 ||
		!slices.Equal(v.visible(2).path, []int{2, 5}) || v.visible(2).found {
		t.Fatal("the full name should match the shortened child already on the first page")
	}
	h.key(gfx.KeyEscape)
	h.settleChain()
	h.clickLabeled(h.shared("desktop.science.panels.variables"))
	h.typeText("absent")
	h.settleChain()
	if len(v.indices) != 0 {
		t.Fatal("unmatched query retained rows")
	}
	h.key(gfx.KeyEscape)
	h.settleChain()
	if v.selected != selected || v.tree.Scroll.Offset != first || len(v.rows) != 101 {
		t.Fatalf("clearing an empty result lost the original scroll position: first=%.1f, restored=%.1f", first, v.tree.Scroll.Offset)
	}
}
