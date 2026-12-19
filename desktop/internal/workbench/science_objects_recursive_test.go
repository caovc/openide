package workbench

import (
	"encoding/json"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func prepareScienceRecursiveScope(t *testing.T, s *scienceState) *scienceObjectCatalog {
	t.Helper()
	v := prepareScienceFindScope(t, s, 50)
	// A fitted model is traversable even though its icon hint is empty.
	v.rows[0].item.SearchDescendants = true
	v.rows[2].item.Type, v.rows[2].item.SearchDescendants = "lm", true
	return v
}

func scienceRecursiveRequest(t *testing.T, s *scienceState) datasession.Request {
	t.Helper()
	v := &s.panels.objects
	v.setRecursive(true)
	v.query.SetText("amount")
	v.sync(s.objects, false)
	req, ok := v.objectFindRequest(false)
	if !ok || !req.Recursive || req.Op != "objectFind" || !req.Silent || req.Code != "" || req.Limit != scienceObjectPage {
		t.Fatalf("invalid recursive search request: %+v", req)
	}
	return req
}

func scienceRecursiveResults(req datasession.Request, total int) datasession.Response {
	found := &datasession.ObjectFind{Recursive: true, ChildCount: 120, Matched: total, Scanned: 120 + total}
	for i := req.Offset; i < min(total, req.Offset+scienceObjectPage); i++ {
		found.Matches = append(found.Matches, datasession.Object{Name: "amount", Type: "numeric", Summary: strconv.Itoa(i + 1), Position: 2})
		found.Paths = append(found.Paths, datasession.ObjectFindPath{Path: append(slices.Clip(req.ObjectPath), i+1, 2), Ancestors: []string{"group"}})
	}
	found.More = req.Offset+len(found.Matches) < total
	return datasession.Response{OK: true, ObjectFind: found}
}

func TestScienceObjectFindRecursivePages(t *testing.T) {
	s := &scienceState{}
	v := prepareScienceRecursiveScope(t, s)
	key, rows := v.selected, len(v.rows)
	req := scienceRecursiveRequest(t, s)
	raw, err := json.Marshal(req)
	if err != nil || !strings.Contains(string(raw), `"recursive":true`) || strings.Contains(string(raw), "code") ||
		req.Name != "report" || !slices.Equal(req.ObjectPath, []int{2}) {
		t.Fatalf("recursive request lost the selected branch: %s", raw)
	}
	first := scienceRecursiveResults(req, 52)
	if !v.acceptObjectFind(req, first) || v.acceptObjectFind(req, first) {
		t.Fatal("did not accept exactly one recursive page")
	}
	v.sync(s.objects, false)
	page := v.descendants
	if page == nil || page.invalid || len(page.rows) != scienceObjectPage ||
		page.rows[1].expression != "report[[2]][[2]][[2]]" || len(v.rows) != rows {
		t.Fatal("did not preserve duplicate child positions or the ordinary tree")
	}
	previous, next := v.objectFindOffsets()
	if previous != -1 || next != scienceObjectPage {
		t.Fatal("wrong page navigation")
	}
	last, ok := v.objectFindPage(false, next)
	if !ok || !last.Recursive || v.acceptObjectFind(req, first) || !v.acceptObjectFind(last, scienceRecursiveResults(last, 52)) {
		t.Fatal("a stale reply replaced a new search page")
	}
	if len(v.descendants.rows) != 2 || v.descendants.rows[1].expression != "report[[2]][[52]][[2]]" {
		t.Fatal("incorrect final page paths")
	}
	v.query.SetText("")
	v.sync(s.objects, false)
	if v.descendants != nil || v.selected != key || len(v.rows) != rows || v.rows[2].offset != 50 {
		t.Fatal("clearing a recursive search did not restore the original branch")
	}
}

func TestScienceObjectFindRecursiveRejectsChangedOrMalformedPaths(t *testing.T) {
	for _, change := range []func(*datasession.ObjectFind){
		func(f *datasession.ObjectFind) { f.Recursive = false },
		func(f *datasession.ObjectFind) { f.Paths[0].Path[0] = 1 },
		func(f *datasession.ObjectFind) { f.Paths[0].Path[1] = 0 },
		func(f *datasession.ObjectFind) { f.Paths[0].Path[1] = 121 },
		func(f *datasession.ObjectFind) { f.Paths[0].Path = make([]int, 17) },
		func(f *datasession.ObjectFind) { f.Paths[1] = f.Paths[0] },
		func(f *datasession.ObjectFind) { f.Paths[1].Ancestors = nil },
		func(f *datasession.ObjectFind) { f.Matches[0].Position = 3 },
		func(f *datasession.ObjectFind) { f.Matches[0].Binding = "active" },
		func(f *datasession.ObjectFind) { f.Scanned = scienceObjectFindLimit + 1 },
	} {
		s := &scienceState{}
		v := prepareScienceRecursiveScope(t, s)
		req := scienceRecursiveRequest(t, s)
		answer := scienceRecursiveResults(req, 2)
		change(answer.ObjectFind)
		if !v.acceptObjectFind(req, answer) || v.descendants == nil || !v.descendants.invalid || len(v.descendants.rows) != 0 {
			t.Fatal("a malformed path became available to the clipboard")
		}
	}
	s := &scienceState{}
	v := prepareScienceRecursiveScope(t, s)
	req := scienceRecursiveRequest(t, s)
	v.setRecursive(false)
	if v.acceptObjectFind(req, scienceRecursiveResults(req, 1)) || v.descendants != nil {
		t.Fatal("changing search mode kept the prior result")
	}
	for _, binding := range []string{"active", "lazy", "private"} {
		v.rows[0].item.Binding = binding
		v.selected = v.rows[0].key
		v.setRecursive(true)
		if _, ok := v.objectFindRequest(false); ok {
			t.Fatalf("searched a %s binding", binding)
		}
	}
}

func prepareScienceRecursive(t *testing.T, s *scienceState) *scienceObjectCatalog {
	t.Helper()
	s.provider = &integrations.R
	s.objects = []datasession.Object{{Name: "report", Type: "list", ChildCount: 120, SearchDescendants: true}}
	v := &s.panels.objects
	v.sync(s.objects, false)
	v.selected = v.rows[0].key
	req := scienceRecursiveRequest(t, s)
	reply := scienceRecursiveResults(req, 3)
	reply.ObjectFind.Paths[0].Ancestors[0] = "North"
	reply.ObjectFind.Paths[1].Ancestors[0] = "South"
	reply.ObjectFind.Paths[2].Ancestors[0] = "South"
	reply.ObjectFind.Scanned = scienceObjectFindLimit
	reply.ObjectFind.Truncated, reply.ObjectFind.DepthLimited = true, true
	if !v.acceptObjectFind(req, reply) {
		t.Fatal("missing recursive search page")
	}
	v.sync(s.objects, false)
	return v
}

func TestScienceObjectFindRecursiveNarrowControls(t *testing.T) {
	for _, lang := range []i18n.Language{i18n.English, i18n.Chinese} {
		a, page := scienceCatalogPage(lang, lang == i18n.Chinese, shellPanelMin, itemScienceVariables)
		prepareScienceRecursive(t, &a.project.science)
		driver, err := app.NewDriver(ui.Configure(page, app.Config{Width: 880, Height: 650}), nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(driver.Close)
		if err := driver.Pump(); err != nil {
			t.Fatal(err)
		}
		f := scienceCatalogFrame{t, page, driver, driver.Snapshot(), lang}
		copyButton := f.buttons("desktop.science.objects.copyExpression", 3)
		insert := f.buttons("desktop.science.objects.insertExpression", 3)
		if copyButton.Right() > insert.X || insert.Right() > shellPanelMin {
			t.Fatalf("overlapping search actions at minimum width: %+v %+v", copyButton, insert)
		}
		f.text("report[[1]]")
	}
}

func TestScienceObjectFindRecursiveArk(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" || os.Getenv("OPENIDE_TEST_R_PLUGIN") == "" && os.Getenv("OPENIDE_TEST_ARK_ADAPTER") == "" {
		t.Skip("requires a local R and Ark")
	}
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	a.sendScience(p, datasession.Request{Op: "execute", Code: "assign('data ` set', list(a = list(total = 3L), a = list(total = 4L, total = list(needle = 7L))))"})
	h.settleChain()
	a.openToolWindow(itemScienceVariables)
	h.redraw()
	v := &s.panels.objects
	index := slices.IndexFunc(v.indices, func(i int) bool { return v.rows[i].root == "data ` set" })
	if index < 0 {
		t.Fatal("local R did not return the test list")
	}
	h.click(center(h.hit(v.tree.RowID(index))))
	h.settleChain()
	key, console := v.selected, s.console
	h.clickLabeled(h.shared("desktop.science.descendants.toggle"))
	h.clickLabeled(h.shared("desktop.science.panels.variables"))
	h.typeText("needle")
	h.settleChain()
	want := "`data \\` set`[[2]][[2]][[1]]"
	if v.descendants == nil || v.descendants.invalid || len(v.descendants.rows) != 1 || v.descendants.rows[0].expression != want {
		t.Fatalf("incorrect recursive hit: %+v", v.descendants)
	}
	old := treeCopyText
	t.Cleanup(func() { treeCopyText = old })
	var copied string
	treeCopyText = func(text string) error { copied = text; return nil }
	h.clickShared("desktop.science.objects.copyExpression")
	if copied != want || s.console != console {
		t.Fatalf("incorrect copy or an evaluation occurred: %q", copied)
	}
	h.clickShared("desktop.science.objects.insertExpression")
	h.settleChain()
	if s.panels.prompt.Text() != want || s.console != console || s.busy {
		t.Fatal("inserting the position path evaluated or changed it")
	}
	a.openToolWindow(itemScienceVariables)
	h.redraw()
	h.clickLabeled(h.shared("desktop.science.panels.variables"))
	h.key(gfx.KeyEscape)
	h.settleChain()
	if v.descendants != nil || v.selected != key || v.query.Text() != "" {
		t.Fatal("Esc lost the collapsed branch selection")
	}
}
