package workbench

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/gfx"
)

func debugReturnTitle(h *harness, index int) string {
	return i18n.SharedFormat(h.app.language(), "desktop.science.debug.returnToSource", map[string]string{"number": strconv.Itoa(index + 1)})
}

func openDebugReturnMenu(t *testing.T, h *harness, doc *document, index int) gfx.Point {
	t.Helper()
	x, y, _ := editorPointAt(t, h, doc.view, 0, 3)
	if err := h.driver.ClickButton(x, y, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	if err := h.driver.Pump(); err != nil {
		t.Fatal(err)
	}
	more := center(h.popupHit(h.shared("desktop.contextMenu.moreRunDebug")))
	if err := h.driver.Click(more.X, more.Y); err != nil {
		t.Fatal(err)
	}
	if err := h.driver.Pump(); err != nil {
		t.Fatal(err)
	}
	return center(h.popupHit(debugReturnTitle(h, index)))
}

func TestDebugRReturnToSourceFromAnotherEditorAndFindAction(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	target := openAgentContextFile(t, h, "models/score.R", "score <- function(x) {\n  x + 1\n}\n")
	note := openAgentContextFile(t, h, "notes.txt", "other document\n")
	h.settleChain()
	debugLocalFixture(d)
	d.activeSession().captureDebugScripts(p)
	d.vars.frame = 1
	d.frames[1].SourcePath, d.frames[1].Line, d.frames[1].Column = target.path, 2, 3
	entry := &debugWatchEntry{expression: "x", value: "41"}
	d.watch.input, d.watch.entries = "unsent", []*debugWatchEntry{entry}
	selection := d.vars.selection
	check := func() {
		t.Helper()
		if line, col := target.view.Caret(); a.selectedEditorDocument() != target || line != 1 || col != 2 ||
			a.focusedDocument(h.driver.Snapshot().Focused) != target.view {
			t.Fatalf("expected focus at the caller's source, got %d:%d in %q", line, col, h.focusedName())
		}
		if d.vars.frame != 1 || d.vars.selection != selection || d.watch.input != "unsent" ||
			len(d.watch.entries) != 1 || d.watch.entries[0] != entry || entry.value != "41" || len(k.inspections) != 0 {
			t.Fatal("returning to source reselected the frame, ran a watch or changed the draft")
		}
	}
	h.click(openDebugReturnMenu(t, h, note, 1))
	check()
	target.view.GoToNavigation(2, 0, false)
	p.scienceLayout.expanded = itemScience
	matches := matchCommands(a.commands(), debugReturnTitle(h, 1))
	if len(matches) != 1 || matches[0].id != "debug.frame.returnToSource" || !matches[0].runnable() {
		t.Fatalf("Find Action did not offer the selected frame: %+v", matches)
	}
	a.runCommand(matches[0], surfacePalette)
	h.settleChain()
	check()
	if p.scienceLayout.expanded != "" {
		t.Fatal("Find Action left the destination editor hidden")
	}
}

func TestDebugRReturnToSourceRejectsStalePressAndUnreliableLocations(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	target := openAgentContextFile(t, h, "target.R", "run()\n")
	note := openAgentContextFile(t, h, "inspect.R", "other()\n")
	h.settleChain()
	debugLocalFixture(d)
	d.activeSession().captureDebugScripts(p)
	ref := int64(2)
	for _, frame := range []core.DebugStackFrame{
		{SourcePath: filepath.Join(t.TempDir(), "external.R"), Line: 1},
		{SourcePath: target.path, Line: 1, SourceReference: &ref},
		{SourcePath: target.path, Line: 0}, {SourcePath: target.path, Line: 10},
		{SourcePath: filepath.Join(p.root, "notes.txt"), Line: 1},
	} {
		d.frames[0] = frame
		if a.debugRReturnToSource(p) != nil {
			t.Fatalf("offered an unreliable frame location: %+v", frame)
		}
	}
	d.frames[0] = core.DebugStackFrame{ID: 15, Name: "inner()", SourcePath: target.path, Line: 1}
	at := openDebugReturnMenu(t, h, note, 0)
	if err := h.driver.Press(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	d.vars.selection++
	a.invalidator.Invalidate()
	if err := h.driver.Release(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	h.settleChain()
	h.key(gfx.KeyEscape)
	h.key(gfx.KeyEscape)
	for _, change := range []string{"trust", "thread", "caret", "resume", "stack", "edit"} {
		link := a.debugRReturnToSource(p)
		if link == nil {
			t.Fatalf("missing source action before %s", change)
		}
		switch change {
		case "trust":
			p.trust.revision++
		case "thread":
			d.selectedThread++
		case "caret":
			_, column := note.view.Caret()
			note.view.GoToNavigation(0, (column+1)%5, false)
		case "resume":
			d.resumeID = "continue"
		case "stack":
			d.frames = append([]core.DebugStackFrame(nil), d.frames...)
		case "edit":
			s := d.activeSession()
			s.bindings.scripts[target.path] = debugScriptVersion{edited: true}
		}
		link.run(surfacePalette)
		if d.vars.source != nil || a.selectedEditorDocument() != note || len(k.inspections) != 0 {
			t.Fatalf("a stale source jump survived a change of %s", change)
		}
		d.resumeID = ""
	}
	if a.debugRReturnToSource(p) != nil {
		t.Fatal("offered a source that changed after launch")
	}
}

func TestDebugRReturnToSourceCannotOvertakeAResume(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	note := openAgentContextFile(t, h, "inspect.R", "other()\n")
	h.settleChain()
	gate := &delayedDebugSourceKernel{
		deferredInspectionKernel: k, editorKernel: k.Kernel.(editorKernel),
		decoding: make(chan context.Context, 1), release: make(chan struct{}),
	}
	a.kernel = gate
	release := sync.OnceFunc(func() { close(gate.release) })
	defer release()
	path := filepath.Join(p.root, "target.R")
	if err := os.WriteFile(path, encodeWhole(t, "目标 <- 1\n", "utf-16le", true), 0600); err != nil {
		t.Fatal(err)
	}
	debugLocalFixture(d)
	d.activeSession().captureDebugScripts(p)
	d.frames[0].SourcePath, d.frames[0].Line = path, 1
	link := a.debugRReturnToSource(p)
	if link == nil {
		t.Fatal("missing source action")
	}
	link.run(surfacePalette)
	awaitValueWithin(t, h, 10*time.Second, gate.decoding, "the requested R source decode")
	d.resumeID = "continue"
	release()
	h.settleChain()
	if a.selectedEditorDocument() != note || p.docs.byPath(path) != nil || len(k.inspections) != 0 {
		t.Fatal("the delayed source opened after requesting Continue")
	}
}
