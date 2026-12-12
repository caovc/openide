//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/vivaui/viva/gfx"
)

// Follow the actual console toolbar entry point without creating a source
// file, then open a script and require the same server to synchronize it.
func TestVisualScienceArkConsole(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") == "" {
		t.Skip("set OPENIDE_TEST_R with Rscript and jsonlite available")
	}
	h, window := scienceArkHarness(t, os.Getenv("OPENIDE_TEST_BUNDLED_R") == "1")
	a, p := h.app, h.app.project
	a.ensureScienceLayout(p)
	a.openToolWindow(itemScience)
	h.redraw()
	if p.selectedDocument(p.docs.group) != nil || len(a.lspServers()) > 0 || a.languageServerStarting("r") {
		t.Fatal("a blank project must not run a language server")
	}
	click := func(pt gfx.Point) {
		t.Helper()
		if err := h.driver.Click(pt.X, pt.Y); err != nil {
			t.Fatal(err)
		}
	}
	click(center(h.pageHit(h.shared("desktop.science.start")).Bounds))
	waitReady := func() *pluginServer {
		t.Helper()
		awaitStateWithin(t, h, 30*time.Second, "the R console and Ark without a script", func() bool {
			if failed := a.lspStatusFailedServer(); failed != nil {
				t.Fatalf("Ark startup failed: %s", failed.message)
			}
			if !p.science.busy && p.science.client == nil {
				t.Fatalf("R session did not start: %s", p.science.console)
			}
			if state := a.scienceArkStatus(); state == arkMissing || state == arkDisabled {
				t.Fatalf("Ark unavailable: %s", a.lspStatusText())
			}
			s := a.lspStatusServer()
			return p.science.rStarted && !p.science.busy && s != nil && s.isReady()
		})
		s := a.lspStatusServer()
		if s.session.PluginID != scienceArkID || a.lspStatusText() != h.shared("desktop.status.lspReady") || p.selectedDocument(p.docs.group) != nil {
			t.Fatalf("wrong R-only status: %s, plugin %s", a.lspStatusText(), s.session.PluginID)
		}
		return s
	}
	server := waitReady()
	click(center(h.button(itemLSP)))
	awaitStateWithin(t, h, 5*time.Second, "the running Ark menu", func() bool { return h.shows(scienceArkID) })
	if h.shows(h.shared("native.noRegisteredLanguageServers")) {
		t.Fatal("the console menu still reports no registered servers")
	}
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-console-ark.png")); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	awaitStateWithin(t, h, 5*time.Second, "the menu to close", func() bool { return !a.editor.lsp.menu })
	assertScienceConsoleArk(t, h)
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := window.Screenshot(filepath.Join(dir, "openide-r-ark-completion.png")); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	a.sendScience(p, datasession.Request{Op: "execute", Code: "console_sample <- 42"})
	awaitStateWithin(t, h, 20*time.Second, "R evaluation", func() bool { return !p.science.busy })
	if a.lspStatusServer() != server || a.languageServerStarting("r") {
		t.Fatal("executing a command replaced the language server")
	}
	d := openAgentContextFile(t, h, "script.R", "mean(1:5)\n")
	awaitStateWithin(t, h, 20*time.Second, "didOpen on the existing Ark connection", func() bool { return d.sync.opened })
	if a.lspStatusServer() != server || len(a.lspServers()) != 1 {
		t.Fatal("opening an R editor launched another server")
	}
}
