package workbench

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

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
	link := a.debugRReturnToSource(p)
	if link == nil {
		t.Fatal("a closed project script should be checked off the window thread")
	}
	link.run(surfacePalette)
	h.settleChain()
	if a.selectedEditorDocument() != main || p.docs.byPath(draft) != nil {
		t.Fatal("returning to the source displaced a recoverable draft")
	}
	a.stepNavigation(p, true)
	h.settle()
	if doc := a.selectedEditorDocument(); doc == nil || doc.path != helper {
		t.Fatal("skipping a draft discarded Forward history")
	}
	a.activateDebugFrame(p, s, d.vars.selection, 0)
	h.settleChain()
	doc := p.docs.byPath(draft)
	if doc == nil || !doc.dirty() || doc.conflicted || documentText(doc) != unsaved {
		t.Fatal("manual open did not recover the draft")
	}
	if line, col := doc.view.Caret(); line != 1 || col != 4 {
		t.Fatalf("recovered caret %d:%d", line, col)
	}
	if !s.sourcePathEdited(p, draft) {
		t.Fatal("restoring a draft should invalidate the running script's location")
	}
}

type debugSourceDecodeFixture struct {
	Kernel
	editorKernel
	decoded core.DecodedFile
}

func (k *debugSourceDecodeFixture) DecodeFileBytes(context.Context, []byte, string) (core.DecodedFile, error) {
	return k.decoded, nil
}

func TestDebugRSourceAutoDecodesOnlyLosslessText(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	h.settleChain()
	a, p := h.app, h.app.project
	d := &p.debug
	s := &debugSession{id: "paused", adapterID: integrations.R.DebugAdapterID, generation: d.generation, ctx: p.ctx}
	s.captureDebugScripts(p)
	d.addSession(s)
	d.state = "paused"
	t.Cleanup(func() {
		d.clearStop()
		d.removeSession(s)
	})
	reveal := func(name string, data []byte) *document {
		t.Helper()
		path := filepath.Join(p.root, name)
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		d.frames = []core.DebugStackFrame{{ID: 1, SourcePath: path, Line: 2, Column: 3}}
		a.captureScienceDebugSource(p).open(a, p)
		h.settleChain()
		return p.docs.byPath(path)
	}
	const text = "# 调试\n  print('résumé')\n"
	data := encodeWhole(t, text, "utf-16le", true)
	doc := reveal("report.R", data)
	if doc == nil || a.selectedEditorDocument() != doc || !doc.hasBOM || documentText(doc) != text ||
		!bytes.Equal(doc.diskBytes, data) || doc.dirty() {
		t.Fatal("automatic reveal did not preserve a UTF-16 script and its disk baseline")
	}
	if line, col := doc.view.Caret(); line != 1 || col != 2 {
		t.Fatalf("decoded source caret %d:%d", line, col)
	}
	if reveal("binary.R", []byte{0, 0, 0, 0, 0, 0}) != nil {
		t.Fatal("automatically opened a binary file")
	}
	// A decoder can return text alongside a lossy result. A seemingly
	// usable position in it is not a position in the running script.
	codec := &debugSourceDecodeFixture{Kernel: a.kernel, editorKernel: a.kernel.(editorKernel)}
	a.kernel = codec
	codec.decoded = core.DecodedFile{Text: text, Lossy: true}
	if reveal("lossy.R", data) != nil {
		t.Fatal("lossy replacement text became executable source")
	}
	codec.decoded = core.DecodedFile{Text: "# header\n  \x00\n"}
	if reveal("control.R", data) != nil || a.selectedEditorDocument() != doc || len(p.docs.list) != 1 {
		t.Fatal("control bytes displaced the last valid source")
	}
}

type delayedDebugSourceKernel struct {
	*deferredInspectionKernel
	editorKernel
	first    sync.Once
	decoding chan context.Context
	release  chan struct{}
}

func (k *delayedDebugSourceKernel) DecodeFileBytes(ctx context.Context, data []byte, encoding string) (core.DecodedFile, error) {
	decoded, err := k.editorKernel.DecodeFileBytes(ctx, data, encoding)
	k.first.Do(func() {
		k.decoding <- ctx
		<-k.release // Deliver a successful read even if the user has moved on.
	})
	return decoded, err
}

func TestDebugRSourceClickKeepsLatestFrame(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	main := openAgentContextFile(t, h, "main.R", "run()\n")
	h.settleChain()
	gate := &delayedDebugSourceKernel{
		deferredInspectionKernel: k, editorKernel: k.Kernel.(editorKernel),
		decoding: make(chan context.Context, 2), release: make(chan struct{}),
	}
	a.kernel = gate
	release := sync.OnceFunc(func() { close(gate.release) })
	defer release()
	s := d.activeSession()
	s.adapterID = integrations.R.DebugAdapterID
	s.captureDebugScripts(p)
	late, next := filepath.Join(p.root, "late.R"), filepath.Join(p.root, "next.R")
	const text = "# 注释\n  run()\n"
	if err := os.WriteFile(late, encodeWhole(t, text, "utf-16le", true), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(next, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	d.frames = []core.DebugStackFrame{
		{ID: 1, SourcePath: late, Line: 2, Column: 3},
		{ID: 2, SourcePath: next, Line: 2, Column: 4},
	}
	// Deliver the auto-reveal after the first click on that same frame.
	// Its more restrictive read must not supersede an explicit request.
	original := d.vars.selection
	a.captureScienceDebugSource(p).follow(a, p)
	a.activateDebugFrame(p, s, original, 0)
	reading := awaitValueWithin(t, h, 10*time.Second, gate.decoding, "the first source decode")
	if reading.Err() != nil || a.selectedEditorDocument() != main {
		t.Fatal("automatic navigation displaced an explicit click")
	}
	a.activateDebugFrame(p, s, original, 1)
	if reading.Err() == nil {
		t.Fatal("switching frames left the previous read active")
	}
	awaitStateWithin(t, h, 10*time.Second, "the second frame before the first read returns", func() bool {
		doc := a.selectedEditorDocument()
		return doc != nil && doc.path == next && d.vars.source == nil
	})
	release()
	if scopes := k.request(t, h, "scopes"); scopes.FrameID == nil || *scopes.FrameID != 2 {
		t.Fatalf("wrong frame requested: %+v", scopes)
	}
	a.activateDebugFrame(p, s, original, 0) // A click queued by the old paint.
	h.settle()
	doc := a.selectedEditorDocument()
	if doc == nil || doc.path != next || p.docs.byPath(late) != nil || d.vars.frame != 1 {
		t.Fatal("late result selected the previous frame or opened its tab")
	}
	if line, col := doc.view.Caret(); line != 1 || col != 3 {
		t.Fatalf("second source caret %d:%d", line, col)
	}
	a.activateDebugFrame(p, s, d.vars.selection, 0)
	h.settleChain()
	doc = a.selectedEditorDocument()
	if doc == nil || doc.path != late || !doc.hasBOM || documentText(doc) != text {
		t.Fatal("a fresh click could not open the older frame with its original encoding")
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
	// A round trip through another session does not change the visible
	// document, caret or original session pointer.
	a.inspectDebugStack(p, d.selectedThread)
	req = k.request(t, h, "stackTrace")
	child := &debugSession{parent: s}
	d.addSession(child)
	d.removeSession(child)
	deliverInspection(h, p, req, core.DebugOperationResult{Kind: "stackTrace", StackFrames: frames})
	k.request(t, h, "scopes")
	h.settle()
	if a.selectedEditorDocument() != main || p.docs.byPath(path) != nil {
		t.Fatal("an earlier session visit still owned navigation")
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

func TestDebugRSourceUsesOnlyTheLaunchRoot(t *testing.T) {
	parent := t.TempDir()
	alias, physical := filepath.Join(parent, "project"), filepath.Join(parent, "files")
	if err := os.Mkdir(physical, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(physical, alias); err != nil {
		t.Skipf("directory links unavailable: %v", err)
	}
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(alias)
	a, p := h.app, h.app.project
	main := openAgentContextFile(t, h, "main.R", "run()\n")
	root := resolveScienceDebugScript(p.root, main.path)
	if root == nil || root.path != alias || !root.unchanged(alias) {
		t.Fatal("the linked project was not identified")
	}
	write := func(dir, name string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("run <- function() 1\n"), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	helper := write(root.resolved, "计算.R")
	s := &debugSession{id: "manual", adapterID: integrations.R.DebugAdapterID, scienceRoot: root,
		generation: p.debug.generation, ctx: p.ctx}
	s.captureDebugScripts(p)
	d := &p.debug
	d.addSession(s)
	d.state = "paused"
	t.Cleanup(func() {
		d.clearStop()
		d.removeSession(s)
	})
	follow := func(path string) {
		t.Helper()
		source := a.captureScienceDebugSource(p)
		if source == nil {
			t.Fatal("missing project source")
		}
		raw := []core.DebugStackFrame{{ID: 1, SourcePath: path, Line: 1}}
		d.frames = source.projectFrames(raw)
		if raw[0].SourcePath != path {
			t.Fatal("changed the adapter's result")
		}
		source.open(a, p)
		h.settleChain()
	}
	follow(helper)
	doc := p.docs.byPath(filepath.Join(alias, "计算.R"))
	if doc == nil || a.selectedEditorDocument() != doc || p.docs.byPath(helper) != nil {
		t.Fatal("the physical helper did not open under the project path")
	}
	follow(main.path)
	if a.selectedEditorDocument() != main {
		t.Fatal("the launch script lost its original path")
	}
	ref := int64(3)
	frames := []core.DebugStackFrame{
		{SourcePath: helper, SourceReference: &ref, Line: 1},
		{SourcePath: filepath.Join(root.resolved, "other.txt"), Line: 1},
		{SourcePath: filepath.Join(root.resolved+"-other", "external.R"), Line: 1},
		{SourcePath: root.resolved + "/tmp/../invalid.R", Line: 1},
	}
	for i, frame := range a.captureScienceDebugSource(p).projectFrames(frames) {
		if frames[i].SourcePath != frame.SourcePath {
			t.Fatalf("unrelated frame mapped into this project: %s", frame.SourcePath)
		}
	}
	refuse := func(name string) {
		t.Helper()
		follow(filepath.Join(root.resolved, name))
		if a.selectedEditorDocument() != main || len(p.docs.list) != 2 {
			t.Fatalf("opened %s after its identity changed", name)
		}
	}
	if err := os.Symlink(helper, filepath.Join(physical, "linked.R")); err != nil {
		t.Fatal(err)
	}
	refuse("linked.R")
	if err := os.Rename(physical, filepath.Join(parent, "previous")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(physical, 0700); err != nil {
		t.Fatal(err)
	}
	write(physical, "replaced.R")
	refuse("replaced.R")
	if err := os.Rename(alias, filepath.Join(parent, "previous-link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(alias, alias); err != nil {
		t.Fatal(err)
	}
	if resolveScienceDebugScript(alias, main.path) != nil || root.unchanged(alias) {
		t.Fatal("a link loop cannot identify a workspace")
	}
	refuse("replaced.R")
}
