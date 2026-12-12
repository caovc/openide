package workbench

import (
	"testing"

	"github.com/1lck/Lithe-IDEA/desktop/internal/core"
	"github.com/1lck/Lithe-IDEA/desktop/internal/pluginmanager"
	"github.com/1lck/Lithe-IDEA/desktop/internal/pluginpkg"
	"github.com/1lck/Lithe-IDEA/desktop/internal/settingswindow"
	"github.com/1lck/Lithe-IDEA/desktop/internal/store"
)

func TestScienceArkStatus(t *testing.T) {
	h := newHarnessWithOptions(t, Options{
		Kernel: &testKernel{Client: core.NewClient()}, PluginKernel: &testKernel{Client: core.NewClient()},
		PluginRoot: t.TempDir(), Store: store.At(t.TempDir()), Languages: []string{"en-US"},
	})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	d := openAgentContextFile(t, h, "analysis.R", "mea\n")
	h.settleChain()
	if d.languageID != "r" || a.editor.lsp.ark != arkMissing || a.lspStatusText() != h.shared("desktop.science.lsp.missing") {
		t.Fatalf("missing plugin not diagnosed: language %q, state %d, status %q", d.languageID, a.editor.lsp.ark, a.lspStatusText())
	}
	a.pluginState.Store(&map[string]settingswindow.PluginState{scienceArkID: {Installed: true}})
	if a.lspStatusText() != h.shared("desktop.science.lsp.disabled") {
		t.Fatal("disabled plugin was mistaken for a missing server")
	}
	a.pluginState.Store(&map[string]settingswindow.PluginState{scienceArkID: {Installed: true, Enabled: true}})
	if a.lspStatusText() != h.shared("desktop.science.lsp.stopped") {
		t.Fatal("enabled but stopped server was not identified")
	}
	p.trust.codeAllowed.Store(false)
	if a.lspStatusText() != h.shared("desktop.status.lspSafeMode") {
		t.Fatal("stopped state masked project trust")
	}
	h.redraw()
	h.click(center(h.button(itemLSP)))
	h.settle()
	h.clickShared("desktop.science.lsp.start")
	h.settle()
	if !p.trust.asking || a.languageServerStarting("r") {
		t.Fatal("an explicit start must wait for project trust")
	}
	h.clickShared("desktop.trust.stayInSafeMode")
	h.settle()
	openAgentContextFile(t, h, "notes.txt", "other text")
	h.settleChain()
	if a.scienceArkStatus() != arkUnknown {
		t.Fatal("unrelated file reported an R plugin status")
	}
}

func TestScienceArkInstallation(t *testing.T) {
	entries := []pluginmanager.Entry{{Installed: pluginpkg.Installed{ID: "another.plugin"}, Enabled: true}}
	if scienceArkInstallation(entries) != arkMissing {
		t.Fatal("an unrelated server was mistaken for Ark")
	}
	entries = append(entries, pluginmanager.Entry{Installed: pluginpkg.Installed{ID: scienceArkID}})
	if scienceArkInstallation(entries) != arkDisabled {
		t.Fatal("disabled installation was treated as available")
	}
	entries[1].Enabled = true
	if scienceArkInstallation(entries) != arkStopped {
		t.Fatal("an installed, enabled plugin can be started")
	}
}
