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
		inspect := f.buttons("desktop.science.panels.inspect", 3)
		copyButton := f.buttons("desktop.science.objects.copyExpression", 3)
		insert := f.buttons("desktop.science.objects.insertExpression", 3)
		if inspect.X < 0 || inspect.Right() > copyButton.X || copyButton.Right() > insert.X || insert.Right() > shellPanelMin {
			t.Fatalf("overlapping search actions at minimum width: %+v %+v %+v", inspect, copyButton, insert)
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

func TestScienceObjectFindRecursiveRejectsStaleOpen(t *testing.T) {
	for _, change := range []string{
		"query", "pending", "page", "filter", "hidden", "scope", "resized", "path", "binding",
		"list", "busy", "another session", "returned session", "closed", "trust", "environment",
	} {
		t.Run(change, func(t *testing.T) {
			p := &project{}
			p.trust.codeAllowed.Store(true)
			s := &p.science
			client := datasession.New(t.Context(), &integrations.R, "")
			defer client.Close()
			s.client = client
			v := prepareScienceRecursiveScope(t, s)
			req := scienceRecursiveRequest(t, s)
			reply := scienceRecursiveResults(req, 52)
			reply.ObjectFind.Matches[1].Table = true
			if !v.acceptObjectFind(req, reply) {
				t.Fatal("missing recursive results")
			}
			v.sync(s.objects, false)
			page := v.descendants
			page.filterRows(v.appliedFilter)
			target := p.descendantTarget(page, page.rows[1])
			table, ok := target.request(p, "table")
			if !ok || table.Op != "table" || table.Name != "report" || table.Code != "" ||
				!slices.Equal(table.ObjectPath, []int{2, 2, 2}) {
				t.Fatalf("wrong table request: %+v", table)
			}
			table.ObjectPath[0] = 99
			if _, ok := target.request(p, "inspect"); !ok {
				t.Fatal("a request shared the resolved path")
			}
			if _, ok := p.descendantTarget(page, page.rows[0]).request(p, "table"); ok {
				t.Fatal("a scalar was opened as a table")
			}
			if _, ok := target.request(p, "execute"); ok {
				t.Fatal("a search result became executable code")
			}
			switch change {
			case "query":
				v.query.SetText("new")
			case "pending":
				if _, ok := v.objectFindPage(false, scienceObjectPage); !ok {
					t.Fatal("could not request the next page")
				}
			case "page":
				last, ok := v.objectFindPage(false, scienceObjectPage)
				if !ok || !v.acceptObjectFind(last, scienceRecursiveResults(last, 52)) {
					t.Fatal("could not replace the page")
				}
			case "filter":
				s.panels.tablesOnly = true
			case "hidden":
				page.visible = page.visible[2:]
			case "scope":
				v.selected = v.rows[0].key
			case "resized":
				v.rows[2].item.ChildCount--
			case "path":
				page.rows[1].row.path[1] = 1
			case "binding":
				page.rows[1].row.item.Binding = "active"
			case "list":
				s.objects = slices.Clone(s.objects)
			case "busy":
				s.busy = true
			case "another session":
				s.client = datasession.New(t.Context(), &integrations.R, "")
				defer s.client.Close()
			case "returned session":
				s.rGeneration++
			case "closed":
				client.Close()
			case "trust":
				p.trust.revision++
			case "environment":
				v.environment = "package:datasets"
			}
			if _, ok := target.request(p, "table"); ok {
				t.Fatal("a stale table target survived")
			}
			if _, ok := target.request(p, "inspect"); ok {
				t.Fatal("a stale object was inspected")
			}
		})
	}
}

func TestScienceObjectFindRecursiveIgnoresClosingProject(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	if s.client == nil {
		s.client = datasession.New(t.Context(), &integrations.R, p.root)
		t.Cleanup(s.client.Close)
	}
	const draft = "result <- "
	s.panels.prompt.SetText(draft)
	v := prepareScienceRecursive(t, s)
	page := v.descendants
	page.filterRows(v.appliedFilter)
	target := p.descendantTarget(page, page.rows[0])

	// A result clicked before the close request can still be queued in
	// c.After. Keep both the project and its session current until it runs.
	p.tree.beginWrite()
	closed := false
	a.requestCloseProjectWithCancel(func() { closed = true }, nil)
	if _, ok := target.request(p, "inspect"); !ok || !a.closingProject || a.project != p || closed {
		t.Fatal("the close request did not leave a current result while waiting")
	}
	a.useScienceDescendant(p, target, true, surfaceContextMenu)
	a.openScienceDescendant(p, target, "inspect", surfaceButton)
	if s.busy || s.panels.prompt.Text() != draft {
		t.Fatal("a late result action changed the draft or started an inspection")
	}
	a.closeScience(p)
	p.tree.endWrite()
	h.settleChain()
	if !closed || a.project != nil || a.closingProject {
		t.Fatal("the project did not close after its pending write")
	}
}

func openScienceRecursivePreview(t *testing.T, h *harness, buttons bool) scienceDescendantTarget {
	t.Helper()
	a, p := h.app, h.app.project
	s := &p.science
	t.Cleanup(func() { a.closeScience(p) })
	a.sendScience(p, datasession.Request{Op: "execute", Code: `report <- list(
  group = list("净额" = 111L),
  group = list("净额" = data.frame("单价" = c(203L, 204L)))
)`})
	h.settleChain()
	a.openToolWindow(itemScienceVariables)
	h.redraw()
	v := &s.panels.objects
	index := slices.IndexFunc(v.indices, func(i int) bool { return v.rows[i].root == "report" })
	if index < 0 {
		t.Fatalf("missing local list: %s %s", s.console, s.log)
	}
	h.click(center(h.hit(v.tree.RowID(index))))
	h.settleChain()
	h.clickLabeled(h.shared("desktop.science.descendants.toggle"))
	h.clickLabeled(h.shared("desktop.science.panels.variables"))
	h.typeText("净额")
	h.settleChain()
	page := v.descendants
	if page == nil || page.invalid || len(page.rows) != 2 || page.rows[0].row.item.Table || !page.rows[1].row.item.Table {
		t.Fatalf("expected a scalar and a table under duplicate names: %+v", page)
	}
	target := p.descendantTarget(page, page.rows[1])
	before := s.console
	point := func(index int) gfx.Point {
		box := h.hit(page.list.RowID(index))
		return gfx.Point{X: box.X + 12, Y: box.Bottom() - 9}
	}
	if buttons {
		h.clickShared("desktop.science.panels.inspect")
	} else {
		h.click(point(0))
		if s.busy || s.console != before || page.list.Selected() != 0 {
			t.Fatal("single click should only select the result")
		}
		h.key(gfx.KeyEnter)
	}
	h.settleChain()
	if out := strings.TrimPrefix(s.console, before); !strings.Contains(out, "111") || strings.Contains(out, "203") {
		t.Fatalf("expected the first matching integer: %q", out)
	}
	a.openToolWindow(itemScienceVariables)
	h.redraw()
	if buttons {
		h.clickShared("desktop.science.panels.viewTable")
	} else {
		at := point(1)
		if err := h.driver.DoubleClick(at.X, at.Y); err != nil {
			t.Fatal(err)
		}
	}
	h.settleChain()
	tab := s.tables.recent
	if tab == nil || tab.page == nil || tab.page.PreviewID == "" || tab.page.Name != "report[[2]][[1]]" ||
		len(tab.page.Rows) != 2 || len(tab.page.Rows[0]) != 1 || tab.page.Rows[0][0] == nil || *tab.page.Rows[0][0] != "203" {
		t.Fatalf("expected a preview of the second match: %s %s", s.console, s.log)
	}
	return target
}

func TestScienceObjectFindRecursiveOpensNestedMatches(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("requires a local R session")
	}
	h, s := scienceConsoleHarness(t)
	target := openScienceRecursivePreview(t, h, false)
	a, p := h.app, h.app.project
	v := &s.panels.objects
	selected := v.selected
	a.openToolWindow(itemScienceVariables)
	h.redraw()
	h.clickLabeled(h.shared("desktop.science.panels.variables"))
	h.key(gfx.KeyEscape)
	h.settleChain()
	if v.descendants != nil || v.selected != selected || v.query.Text() != "" {
		t.Fatal("opening the search results lost the original branch")
	}
	if _, ok := target.request(p, "table"); ok {
		t.Fatal("a dismissed result still opened a table")
	}
	h.clickLabeled(h.shared("desktop.science.panels.variables"))
	h.typeText("净额")
	h.settleChain()
	if v.descendants == nil || len(v.descendants.rows) != 2 {
		t.Fatal("could not repeat the original search")
	}
	target = p.descendantTarget(v.descendants, v.descendants.rows[1])
	if _, ok := target.request(p, "table"); !ok {
		t.Fatal("a fresh result was not available before the replacement")
	}
	a.sendScience(p, datasession.Request{Op: "execute", Code: "report[[2]][[1]] <- data.frame(value = 999L)"})
	h.settleChain()
	if _, ok := target.request(p, "table"); ok {
		t.Fatal("the old result still targets a replacement object")
	}
	tab := s.tables.recent
	if tab == nil || tab.page == nil || tab.page.PreviewID == "" {
		t.Fatal("the replacement removed the existing preview")
	}
	req := tab.grid.refreshRequest()
	a.sendScienceTo(p, req, tab)
	h.settleChain()
	if tab.page == nil || tab.page.PreviewID != req.PreviewID || len(tab.page.Rows) != 2 ||
		len(tab.page.Rows[0]) != 1 || tab.page.Rows[0][0] == nil || *tab.page.Rows[0][0] != "203" {
		t.Fatal("the preview followed the changed position")
	}
}
