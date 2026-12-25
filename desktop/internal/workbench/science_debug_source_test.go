package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/draftstore"
	"github.com/caovc/openide/desktop/internal/editorview"
	"github.com/caovc/openide/integrations"
)

func TestDebugRStackOpensOnlyTheSelectedProjectScript(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	main := openAgentContextFile(t, h, "main.R", "source('辅助.Rscript')\nrun()\n")
	s := d.activeSession()
	s.adapterID = integrations.R.DebugAdapterID
	s.captureDebugScripts(p)
	file := func(dir, name string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("run <- function() {\n  stop('error')\n}\n"), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	helper := file(p.root, "辅助.Rscript")
	external := file(t.TempDir(), "other.R")
	stack := func(frames ...core.DebugStackFrame) {
		t.Helper()
		a.inspectDebugStack(p, d.selectedThread)
		request := k.request(t, h, "stackTrace")
		deliverInspection(h, p, request, core.DebugOperationResult{Kind: "stackTrace", StackFrames: frames})
		k.request(t, h, "scopes")
		h.settle()
	}
	d.exceptionStop = &core.DebugEvent{Type: "stopped", Reason: "exception"}
	stack(core.DebugStackFrame{ID: 1, SourcePath: external, Line: 1},
		core.DebugStackFrame{ID: 2, SourcePath: helper, Line: 2, Column: 3},
		core.DebugStackFrame{ID: 3, SourcePath: main.path, Line: 2})
	doc := a.selectedEditorDocument()
	if d.vars.frame != 1 || doc == nil || doc.path != helper || p.docs.byPath(external) != nil {
		t.Fatal("the selected project frame did not open its script")
	}
	if line, column := doc.view.Caret(); line != 1 || column != 2 || doc.debugGutter.execution != 1 {
		t.Fatalf("caret %d:%d, execution %d", line, column, doc.debugGutter.execution)
	}
	if !doc.view.ApplyEdit(editorview.Edit{Text: "# moved\n"}, true) {
		t.Fatal("edit refused")
	}
	stack(core.DebugStackFrame{ID: 1, SourcePath: main.path, Line: 2})
	if line, _ := main.view.Caret(); a.selectedEditorDocument() != main || line != 1 {
		t.Fatal("the next stop did not return to the caller's open tab")
	}
	ref := int64(1)
	for _, f := range []core.DebugStackFrame{
		{SourcePath: helper, Line: 2}, // The edited copy no longer matches Ark.
		{SourcePath: external, Line: 1},
		{SourcePath: file(p.root, "data.txt"), Line: 1},
		{SourcePath: file(p.root, "generated.R"), Line: 1, SourceReference: &ref},
		{SourcePath: file(p.root, "missing-line.R"), Line: 9},
	} {
		stack(f)
		if a.selectedEditorDocument() != main || len(p.docs.list) != 2 {
			t.Fatalf("automatically opened an unavailable source: %+v", f)
		}
	}
}

func TestDebugRSourcePreservesNavigationAndRecovery(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	a := h.app
	a.settings.DisableAutoSave = true
	h.open(t.TempDir())
	h.settleChain()
	p := a.project
	main := openAgentContextFile(t, h, "main.R", "source('other.R')\nrun()\n")
	main.view.GoToNavigation(1, 3, false)
	s := &debugSession{id: "manual", adapterID: integrations.R.DebugAdapterID, generation: p.debug.generation, ctx: p.ctx}
	s.captureDebugScripts(p)
	d := &p.debug
	d.addSession(s)
	d.state = "paused"
	t.Cleanup(func() {
		d.clearStop()
		d.removeSession(s)
	})
	follow := func(path string, line int64) {
		t.Helper()
		d.frames = []core.DebugStackFrame{{ID: 1, SourcePath: path, Line: line}}
		lookup := a.captureScienceDebugSource(p)
		if lookup == nil {
			t.Fatal("could not follow a local frame")
		}
		lookup.open(a, p)
		h.settleChain()
	}
	onDisk := []byte("run <- function() {\n  value <- 42\n  value\n}\n")
	helper, draft := filepath.Join(p.root, "other.R"), filepath.Join(p.root, "draft.R")
	for _, path := range []string{helper, draft} {
		if err := os.WriteFile(path, onDisk, 0600); err != nil {
			t.Fatal(err)
		}
	}
	follow(helper, 2)
	follow(helper, 3)
	if doc := a.selectedEditorDocument(); doc == nil || doc.path != helper {
		t.Fatal("did not stop in the helper")
	} else if line, _ := doc.view.Caret(); line != 2 {
		t.Fatalf("did not step to the next line: %d", line)
	}
	a.stepNavigation(p, false)
	h.settle()
	if line, col := main.view.Caret(); a.selectedEditorDocument() != main || line != 1 || col != 3 {
		t.Fatal("Back did not restore the caller's caret")
	}

	// A pending local edit belongs to recovery. A stack frame must not
	// reopen the disk version over it or create a spurious Back entry.
	const unsaved = "# unsaved\nrun <- function() 123\n"
	if err := a.recovery.store.Save(draftstore.Entry{
		Root: p.root, Path: draft, Name: "draft.R", BaseHash: draftstore.Hash(onDisk),
		Text: unsaved, Line: 1, Column: 4,
	}); err != nil {
		t.Fatal(err)
	}
	follow(draft, 2)
	if a.selectedEditorDocument() != main || p.docs.byPath(draft) != nil {
		t.Fatal("a paused frame displaced a pending recovery")
	}
	a.stepNavigation(p, true)
	h.settle()
	if doc := a.selectedEditorDocument(); doc == nil || doc.path != helper {
		t.Fatal("skipping a draft discarded Forward history")
	}
	a.openFile(p, draft)
	h.settleChain()
	doc := p.docs.byPath(draft)
	if doc == nil || !doc.dirty() || doc.conflicted || documentText(doc) != unsaved {
		t.Fatal("manual open did not recover the draft")
	}
	if line, col := doc.view.Caret(); line != 1 || col != 4 {
		t.Fatalf("recovered caret %d:%d", line, col)
	}
}

func TestDebugRStackDoesNotFollowSymlinks(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	main := openAgentContextFile(t, h, "main.R", "run()\n")
	s := d.activeSession()
	s.adapterID = integrations.R.DebugAdapterID
	s.captureDebugScripts(p)
	outside := t.TempDir()
	other := filepath.Join(outside, "external.R")
	if err := os.WriteFile(other, []byte("run()\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, link := range []struct{ target, name, path string }{
		{other, "link.R", "link.R"}, {outside, "lib", "lib/external.R"},
	} {
		if err := os.Symlink(link.target, filepath.Join(p.root, link.name)); err != nil {
			t.Skipf("links unavailable: %v", err)
		}
		a.inspectDebugStack(p, d.selectedThread)
		request := k.request(t, h, "stackTrace")
		deliverInspection(h, p, request, core.DebugOperationResult{Kind: "stackTrace", StackFrames: []core.DebugStackFrame{{
			ID: 1, SourcePath: filepath.Join(p.root, link.path), Line: 1,
		}}})
		k.request(t, h, "scopes")
		h.settle()
		if a.selectedEditorDocument() != main || len(p.docs.list) != 1 {
			t.Fatalf("opened the external file through %s", link.name)
		}
	}
}

func TestDebugRSourceLookupCannotOvertakeUserNavigation(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	main := openAgentContextFile(t, h, "main.R", "run()\n")
	s := d.activeSession()
	s.adapterID = integrations.R.DebugAdapterID
	s.captureDebugScripts(p)
	path := filepath.Join(p.root, "late.R")
	if err := os.WriteFile(path, []byte("run()\n"), 0600); err != nil {
		t.Fatal(err)
	}
	frames := []core.DebugStackFrame{{ID: 1, SourcePath: path, Line: 1}}
	// The user can move while the stack itself is still outstanding.
	a.inspectDebugStack(p, d.selectedThread)
	req := k.request(t, h, "stackTrace")
	main.view.GoToNavigation(0, 2, false)
	deliverInspection(h, p, req, core.DebugOperationResult{Kind: "stackTrace", StackFrames: frames})
	k.request(t, h, "scopes")
	h.settle()
	if a.selectedEditorDocument() != main || p.docs.byPath(path) != nil {
		t.Fatal("a late stack displaced the user's caret")
	}
	for _, cause := range []string{"move caret", "frame", "session", "resume", "trust"} {
		t.Run(cause, func(t *testing.T) {
			d.state, d.frames = "paused", frames
			lookup := a.captureScienceDebugSource(p)
			if lookup == nil {
				t.Fatal("could not follow a local frame")
			}
			lookup.open(a, p)
			if d.vars.source != lookup {
				t.Fatal("the read was not queued")
			}
			// Do not pump the window between starting the read and invalidating
			// it. This covers results already posted as well as in-flight reads.
			switch cause {
			case "move caret":
				main.view.GoToNavigation(0, 4, false)
			case "frame":
				d.vars.reset()
			case "session":
				child := &debugSession{parent: s}
				d.addSession(child)
				d.removeSession(child)
			case "resume":
				d.state = "running"
				d.clearStop()
			case "trust":
				p.trust.codeAllowed.Store(false)
				p.trust.revision++
				p.trust.codeAllowed.Store(true)
				p.trust.revision++
			}
			h.settle()
			if a.selectedEditorDocument() != main || p.docs.byPath(path) != nil || d.vars.source != nil {
				t.Fatal("a discarded read opened the script or remained pending")
			}
		})
	}
}
