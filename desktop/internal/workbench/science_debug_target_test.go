package workbench

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/editorview"
	"github.com/caovc/openide/desktop/internal/pluginservice"
	"github.com/caovc/openide/integrations"
)

func TestScienceDebugScriptResolvesBothWorkspaceAndSource(t *testing.T) {
	scienceDebugScript := func(root, script string) bool { return resolveScienceDebugScript(root, script) != nil }
	root, outside := t.TempDir(), t.TempDir()
	write := func(dir, name string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("print(1)\n"), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	inside := write(root, "模型/fit.Rscript")
	external := write(outside, "fit.R")
	other := write(root, "data.txt")
	if !scienceDebugScript(root, inside) || scienceDebugScript(root, external) || scienceDebugScript(root, other) ||
		scienceDebugScript(root, filepath.Join(root, "missing.R")) || scienceDebugScript(root, "fit.R") {
		t.Fatal("only saved project scripts may start a debug session")
	}
	t.Run("symbolic links", func(t *testing.T) {
		link := func(target, path string) string {
			t.Helper()
			if err := os.Symlink(target, path); err != nil {
				t.Skipf("symbolic links unavailable: %v", err)
			}
			return path
		}
		project := link(root, filepath.Join(t.TempDir(), "project"))
		if !scienceDebugScript(project, filepath.Join(project, "模型/fit.Rscript")) ||
			!scienceDebugScript(root, link(inside, filepath.Join(root, "ok.R"))) ||
			scienceDebugScript(root, link(external, filepath.Join(root, "outside.R"))) ||
			scienceDebugScript(root, link(other, filepath.Join(root, "other.R"))) {
			t.Fatal("the R debugger must check the resolved project and script")
		}
	})
}

func TestScienceDebugRefusedRerunLeavesUnrelatedEditsAlone(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	script := filepath.Join(t.TempDir(), "outside.R")
	if err := os.WriteFile(script, []byte("print(1)\n"), 0600); err != nil {
		t.Fatal(err)
	}
	doc := openAgentContextFile(t, h, "notes.txt", "original\n")
	if !doc.view.ApplyEdit(editorview.Edit{Text: "unsaved\n"}, true) || !doc.dirty() {
		t.Fatal("expected an unsaved editor")
	}
	start := debugStart{
		request: "launch", targetPath: script,
		adapter: debugAdapter{Declaration: pluginservice.DebugAdapterDeclaration{AdapterID: integrations.R.DebugAdapterID}},
	}
	p.debug.rerun = func() { a.saveAndBeginDebug(p, start) }
	a.rerunDebug(p)
	h.settleChain()
	if p.debug.preparing || p.debug.activeSession() != nil || p.debug.failure != h.shared("desktop.science.debug.scriptRequired") {
		t.Fatal("rerunning an external script must stop before launching an adapter")
	}
	if raw, err := os.ReadFile(doc.path); err != nil || string(raw) != "original\n" || !doc.dirty() {
		t.Fatal("a refused launch saved unrelated changes")
	}
}

func TestScienceDebugKeepsOriginalRequestThroughPendingSave(t *testing.T) {
	for _, change := range []string{"closed", "replaced", "trust", "write failed", "project closing"} {
		t.Run(change, func(t *testing.T) {
			h := newHarness(t, &testKernel{Client: core.NewClient()})
			h.open(t.TempDir())
			a, p := h.app, h.app.project
			a.settings.DisableAutoSave = true
			note := openAgentContextFile(t, h, "notes.txt", "original\n")
			script := openAgentContextFile(t, h, "model.R", "print(1)\n")
			if !note.view.ApplyEdit(editorview.Edit{Text: "new\n"}, true) {
				t.Fatal("edit refused")
			}
			write := a.documentWriter
			started, blocked := make(chan struct{}), make(chan struct{})
			signal := sync.OnceFunc(func() { close(started) })
			release := sync.OnceFunc(func() { close(blocked) })
			defer release()
			a.documentWriter = func(path string, data, expected []byte) error {
				signal()
				<-blocked
				if change == "write failed" {
					return os.ErrPermission
				}
				return write(path, data, expected)
			}
			start := debugStart{
				request: "launch", targetPath: script.path,
				adapter: debugAdapter{Declaration: pluginservice.DebugAdapterDeclaration{AdapterID: integrations.R.DebugAdapterID}},
			}
			previous, reruns := p.debug.generation, 0
			p.debug.rerun = func() { reruns++ }
			a.saveAndBeginDebug(p, start)
			awaitValueWithin(t, h, 10*time.Second, started, "the pending document write")
			a.rerunDebug(p)
			if !p.debug.preparing || !note.saving || reruns != 0 || p.debug.activeSession() != nil {
				t.Fatal("a second launch became available before the project was saved")
			}
			closed := false
			switch change {
			case "closed", "replaced":
				a.removeDocument(p, script)
				if change == "replaced" {
					a.placeDocument(p, script.path, script.name, editorview.Prepare([]byte("print(1)\n")), nil, "r")
					if tab := p.docs.byPath(script.path); tab == nil || tab == script {
						t.Fatal("expected a replacement tab")
					}
				}
			case "trust":
				a.applyProjectTrust(p, false)
				a.applyProjectTrust(p, true)
			case "project closing":
				// Keep the close request waiting on a tree write so cleanup
				// cannot reset the generation and conceal a stray launch.
				p.tree.beginWrite()
				a.requestCloseProject(func() { closed = true })
			}
			release()
			h.settleChain()
			if p.debug.preparing || p.debug.activeSession() != nil || p.debug.generation != previous {
				t.Fatal("a canceled launch started or kept the debugger busy")
			}
			if note.dirty() != (change == "write failed") {
				t.Fatal("unexpected save result")
			}
			if change == "project closing" {
				if !a.closingProject || closed || a.project != p {
					t.Fatal("the project did not wait for its tree write")
				}
				a.saveAndBeginDebug(p, start)
				if p.debug.preparing {
					t.Fatal("a closing project accepted a fresh launch")
				}
				p.tree.endWrite()
				h.settleChain()
				if !closed || a.project != nil || a.closingProject {
					t.Fatal("the pending launch prevented a normal project close")
				}
				return
			}
			a.rerunDebug(p)
			if reruns != 1 {
				t.Fatal("the next rerun was not available")
			}
		})
	}
}

// A rerun can have a closed script and wait on a completely different
// document. Neither a workspace link nor the script link can redirect it.
func TestScienceDebugRechecksLinksAfterPendingSave(t *testing.T) {
	for _, change := range []string{"workspace", "script"} {
		t.Run(change, func(t *testing.T) {
			workspace, other := t.TempDir(), t.TempDir()
			alias := filepath.Join(t.TempDir(), "linked")
			if err := os.Symlink(workspace, alias); err != nil {
				t.Skipf("directory links unavailable: %v", err)
			}
			for _, dir := range []string{workspace, other} {
				for _, name := range []string{"one.R", "two.R"} {
					if err := os.WriteFile(filepath.Join(dir, name), []byte("print(1)\n"), 0600); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.Symlink("one.R", filepath.Join(dir, "main.R")); err != nil {
					t.Skipf("file links unavailable: %v", err)
				}
			}
			h := newHarness(t, &testKernel{Client: core.NewClient()})
			h.open(alias)
			a, p := h.app, h.app.project
			a.settings.DisableAutoSave = true
			note := openAgentContextFile(t, h, "notes.txt", "original\n")
			if !note.view.ApplyEdit(editorview.Edit{Text: "new\n"}, true) {
				t.Fatal("edit refused")
			}
			// Keep the edited note identical in both places so the normal
			// post-save content check cannot mask a launch against the wrong root.
			if err := os.WriteFile(filepath.Join(other, "notes.txt"), []byte(documentText(note)), 0600); err != nil {
				t.Fatal(err)
			}
			written, blocked := make(chan struct{}), make(chan struct{})
			release := sync.OnceFunc(func() { close(blocked) })
			defer release()
			write := a.documentWriter
			a.documentWriter = func(path string, data, expected []byte) error {
				err := write(path, data, expected)
				close(written)
				<-blocked
				return err
			}
			start := debugStart{request: "launch", targetPath: filepath.Join(alias, "main.R"),
				adapter: debugAdapter{Declaration: pluginservice.DebugAdapterDeclaration{AdapterID: integrations.R.DebugAdapterID}}}
			previous := p.debug.generation
			a.saveAndBeginDebug(p, start)
			awaitValueWithin(t, h, 10*time.Second, written, "the pending save callback")
			link, target := alias, other
			if change == "script" {
				link, target = start.targetPath, "two.R"
			}
			if err := os.Rename(link, link+".old"); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, link); err != nil {
				t.Fatal(err)
			}
			release()
			h.settleChain()
			if note.dirty() || p.debug.preparing || p.debug.generation != previous || p.debug.activeSession() != nil ||
				p.debug.failure != h.shared("desktop.science.debug.scriptRequired") {
				t.Fatalf("a pending save allowed a different %s or left the debugger busy: %q", change, p.debug.failure)
			}
		})
	}
}
