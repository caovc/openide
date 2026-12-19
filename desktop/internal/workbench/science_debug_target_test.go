package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/editorview"
	"github.com/caovc/openide/desktop/internal/pluginservice"
	"github.com/caovc/openide/integrations"
)

func TestScienceDebugScriptResolvesBothWorkspaceAndSource(t *testing.T) {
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
