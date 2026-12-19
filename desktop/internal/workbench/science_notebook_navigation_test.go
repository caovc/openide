package workbench

import (
	"runtime"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/vivaui/viva/gfx"
)

func TestScienceNotebookStatus(t *testing.T) {
	h, _, server := fakeConsoleArk(t)
	a, p := h.app, h.app.project
	d, v := openNotebookForCompletion(t, h)
	column := func(want string) {
		t.Helper()
		if got := a.chromeStatusText(catalogIndex[itemCaret]); got != want {
			t.Fatalf("cell caret = %s, want %s", got, want)
		}
	}
	notebookDraft(t, h, d, "x <- '猫'\nA🌟中Z")
	column("2:6")
	if p.lspStatusLanguage() != "" || a.lspStatusServer() != nil || a.lspStatusText() != h.shared("desktop.science.notebook.disconnected") {
		t.Fatal("an unpaired cell borrowed another kernel or JSON status")
	}
	d.rSessionMode = rDocumentUseCurrent
	if p.lspStatusLanguage() != "r" || a.lspStatusServer() != server {
		t.Fatal("current kernel unavailable from cell status")
	}
	v.goTo(&core.NavigationTarget{Line: 1, Column: 2})
	column("2:2")
	v.goTo(&core.NavigationTarget{Line: 9999, Column: 9999})
	column("2:6")
	a.notebookPick(p, d, v, 0)
	if p.lspStatusLanguage() != "" || a.lspStatusServer() != nil {
		t.Fatal("Markdown cell shows an R language server")
	}
	v.source = true
	d.view.GoToNavigation(0, 0, false)
	column("1:1")
	if got := p.lspStatusLanguage(); got != d.languageID {
		t.Fatalf("JSON status language = %q", got)
	}
}

func TestScienceNotebookNavigation(t *testing.T) {
	h, _, _ := fakeConsoleArk(t)
	a, p := h.app, h.app.project
	a.navigation.delay = -1
	d, v := openNotebookForCompletion(t, h)
	notebookDraft(t, h, d, "first\nA😀中Z\nlast")
	before, rev := d.view.TextSnapshot().String(), d.view.Revision()
	h.click(center(h.button(itemCaret)))
	enter := func(from, to string) {
		t.Helper()
		awaitDocumentState(t, h, func() bool { return a.navigation.target != nil && h.driver.Snapshot().Focused == navigationField })
		if got := a.navigation.input.Text(); got != from {
			t.Fatalf("starting position = %q, want %q", got, from)
		}
		if err := h.driver.Type(to); err != nil {
			t.Fatal(err)
		}
		h.key(gfx.KeyEnter)
		awaitDocumentState(t, h, func() bool { return !a.navigation.open && h.driver.Snapshot().Focused == v.fieldID })
	}
	enter("3:5", "2")
	editor := v.editor.GetEditor()
	r := editor.Selection()
	if got := editor.String()[editor.ByteOffset(r.Start):editor.ByteOffset(r.End)]; got != "A😀中Z" {
		t.Fatalf("selected %q", got)
	}
	mod, key := gfx.ModifierControl, 'g'
	if runtime.GOOS == "darwin" {
		mod, key = gfx.ModifierMeta, 'l'
	}
	if ok, err := h.driver.ShortcutChord(mod, key); err != nil || !ok {
		t.Fatalf("open Go to Line = %t, %v", ok, err)
	}
	enter("2:6", "2:4")
	if got := a.chromeStatusText(catalogIndex[itemCaret]); got != "2:4" {
		t.Fatalf("cell position %q", got)
	}
	if !a.openNavigation(p) {
		t.Fatal("cannot reopen")
	}
	a.navigation.target = &core.NavigationTarget{Line: 2, Column: 3}
	a.navigation.validated = a.navigation.input.Text()
	a.notebookPick(p, d, v, 0)
	caret := editor.Caret()
	a.confirmNavigation(p)
	if a.navigation.open || editor.Caret() != caret || d.view.Revision() != rev || d.view.TextSnapshot().String() != before {
		t.Fatal("a stale navigation changed a different cell or its underlying JSON")
	}
}
