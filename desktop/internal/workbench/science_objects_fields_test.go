package workbench

import (
	"os"
	"slices"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
)

func TestScienceObjectEnvMixedReference(t *testing.T) {
	var v scienceObjectCatalog
	root := v.newRow("sampleBox", nil, &datasession.Object{Kind: "s4", ChildCount: 1})
	inner := v.childRow(root, 1, &datasession.Object{Kind: "environment", Member: "@records", ChildCount: 1})
	value := v.childRow(inner, 1, &datasession.Object{Kind: "list", Member: "$a\"\n额", ChildCount: 2})
	leaf := v.childRow(value, 2, &datasession.Object{Kind: "s4", ChildCount: 2})
	slot := v.childRow(leaf, 2, &datasession.Object{Kind: "r6", Member: "@data", ChildCount: 2})
	last := v.childRow(slot, 1, &datasession.Object{Member: "$foo"})
	want := `base::get("foo", envir = methods::slot(base::get("a\"\u000a额", envir = methods::slot(sampleBox, "records"), inherits = FALSE)[[2]], "data"), inherits = FALSE)`
	if got := last.reference(); got != want {
		t.Fatalf("mixed member reference %q, want %q", got, want)
	}
	if !last.matchesPath(last.request("inspect")) || !inner.contains(last) || inner.canSearchDescendants() || slot.canSearchDescendants() {
		t.Fatal("incorrect environment ancestry or recursive scope")
	}
	if !root.validChild("@data") || root.validChild("$data") || value.validChild("$a") || !inner.validChild("$abc") || !slot.validChild("$foo") {
		t.Fatal("accepted a member from the wrong container")
	}
	for _, key := range []string{"", "$", "@slot", "$.__enclos_env__", "$\x00", "$\xff"} {
		if inner.validChild(key) || slot.validChild(key) {
			t.Fatalf("accepted invalid field %q", key)
		}
	}
}

func TestScienceObjectEnvArk(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" || os.Getenv("OPENIDE_TEST_R_PLUGIN") == "" && os.Getenv("OPENIDE_TEST_ARK_ADAPTER") == "" {
		t.Skip("requires local R and Ark")
	}
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	a.sendScience(p, datasession.Request{Op: "execute", Code: `hits <- 0L
cache <- new.env(parent=emptyenv())
cache$items <- structure(list(0L, data.frame(id=42L)), names=c("twins","twins"))
cache$self <- cache
makeActiveBinding("active", function() { hits <<- hits + 1L; 0L }, cache)
delayedAssign("promise", {hits <<- hits+1L; 0L}, assign.env=cache)`})
	h.settleChain()
	a.openToolWindow(itemScienceVariables)
	h.redraw()
	v := &s.panels.objects
	lookup := func(key string) scienceObjectRow {
		t.Helper()
		idx := slices.IndexFunc(v.rows, func(row scienceObjectRow) bool { return row.root == "cache" && row.item.Member == key })
		if idx < 0 {
			t.Fatalf("missing field %q: %s", key, s.console)
		}
		return v.rows[idx]
	}
	parent := lookup("")
	if parent.item.ChildCount != 4 || parent.canSearchDescendants() {
		t.Fatalf("bad root %+v", parent.item)
	}
	a.pageScienceObject(p, parent, 0)
	h.settleChain()
	if lookup("$active").item.Binding != "active" || lookup("$promise").item.Binding != "lazy" || lookup("$self").item.ChildCount != 4 {
		t.Fatal("unsafe binding or recursive environment expansion")
	}
	items := lookup("$items")
	v.selected = items.key
	h.redraw()
	h.clickLabeled(h.shared("desktop.science.descendants.toggle"))
	h.clickLabeled(h.shared("desktop.science.panels.variables"))
	h.typeText("twins")
	h.settleChain()
	page := v.descendants
	if page == nil || page.invalid || len(page.rows) != 2 || page.rows[1].expression != `base::get("items", envir = cache, inherits = FALSE)[[2]]` {
		t.Fatalf("wrong environment paths: %+v", page)
	}
	h.clickShared("desktop.science.panels.viewTable")
	h.settleChain()
	tab := s.tables.recent
	if tab == nil || tab.page == nil || tab.page.Name != "cache$items[[2]]" || tab.page.PreviewID == "" || len(tab.page.Rows) != 1 || len(tab.page.Rows[0]) != 1 || tab.page.Rows[0][0] == nil || *tab.page.Rows[0][0] != "42" {
		t.Fatalf("environment table did not open: %s", s.console)
	}
	a.sendScience(p, datasession.Request{Op: "execute", Code: "stopifnot(hits == 0L); browser_guard_41 <- hits + 41L"})
	h.settleChain()
	if !slices.ContainsFunc(s.objects, func(o datasession.Object) bool { return o.Name == "browser_guard_41" && o.Summary == "41" }) {
		t.Fatalf("browsing dispatched a getter or promise: %s", s.console)
	}
}
