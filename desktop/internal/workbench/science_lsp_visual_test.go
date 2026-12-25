//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
)

// Enter the R layout with no document or manual start, then open a script
// and require the same server to synchronize it.
func TestVisualScienceArkConsole(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") == "" {
		t.Skip("set OPENIDE_TEST_R with Rscript and jsonlite available")
	}
	h, window := scienceArkHarness(t, true)
	a, p := h.app, h.app.project
	if p.selectedDocument(p.docs.group) != nil || len(a.lspServers()) > 0 || a.languageServerStarting("r") {
		t.Fatal("a blank project must not run a language server")
	}
	click := func(pt gfx.Point) {
		t.Helper()
		if err := h.driver.Click(pt.X, pt.Y); err != nil {
			t.Fatal(err)
		}
	}
	a.switchScienceProfile(p, &integrations.R)
	if !p.scienceLayout.rStartQueued || p.science.client != nil {
		t.Fatal("expected an automatic R startup after layout initialization")
	}
	waitReady := func() *pluginServer {
		t.Helper()
		awaitStateWithin(t, h, 30*time.Second, "the R console and Ark without a script", func() bool {
			if failed := a.lspStatusFailedServer(); failed != nil {
				t.Fatalf("Ark startup failed: %s", failed.message)
			}
			if !p.scienceLayout.rStartQueued && !p.science.busy && p.science.client == nil {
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
	assertScienceArkKernel(t, h)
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

// Clear local candidates so an identifier absent from every document must
// come from the live Ark environment, not the desktop's completion cache.
func assertScienceArkKernel(t *testing.T, h *harness) {
	t.Helper()
	a, p := h.app, h.app.project
	s := &p.science
	if p.scienceArkDirectory() == "" || a.chrome.isOpen(catalogIndex[itemScienceLog]) {
		t.Fatal("expected an Ark console without an R log panel")
	}
	a.sendScience(p, datasession.Request{Op: "execute", Code: `openide_kernel_symbol_9246 <- 41L
methods::setClass("ArkSlotProbe", slots=c(records="list", count="integer", "净收入"="numeric","net amount"="numeric"))
openide_slots_9246 <- methods::new("ArkSlotProbe", records=list(), count=9L)
openide_records_9246 <- setNames(list(101L), "gross\\tUSD")
assign("oi_idx_9246\\t USD", 1L)
cat("interactive=", interactive(), "\n", sep="")
message("middle")
warning("last", call.=FALSE)
print(openide_kernel_symbol_9246 + 1L)`})
	awaitStateWithin(t, h, 30*time.Second, "interactive R with messages", func() bool { return !s.busy })
	if !strings.Contains(s.console, "interactive=TRUE\nmiddle\n") || !strings.Contains(s.console, "last\n[1] 42") {
		t.Fatalf("unexpected console transcript: %s", s.console)
	}
	objects, index := s.objects, s.consoleIndex
	s.objects, s.consoleIndex = nil, integrations.ConsoleIndex{}
	defer func() { s.objects, s.consoleIndex = objects, index }()
	for _, tc := range []struct{ draft, want, prefix string }{
		{"openide_kernel_sym", "openide_kernel_symbol_9246", ""},
		{"openide_slots_9246@re", "records", "openide_slots_9246@"},
		{"openide_slots_9246@ # member\nre", "records", "openide_slots_9246@ # member\n"},
		{"openide_slots_9246@净", "净收入", "openide_slots_9246@"},
		{"openide_slots_9246@ # 备注\n# more\n净", "净收入", "openide_slots_9246@ # 备注\n# more\n"},
		{"openide_slots_9246@ne", "`net amount`", "openide_slots_9246@"},
		{"openide_records_9246$\n\ngro", "`gross\\\\tUSD`", "openide_records_9246$\n\n"},
		{"openide_records_9246$gro", "`gross\\\\tUSD`", "openide_records_9246$"},
		{"openide_records_9246$ # name\ngro", "`gross\\\\tUSD`", "openide_records_9246$ # name\n"},
		{"openide_records_9246[[ # key\ngro", "\"gross\\\\tUSD\"", "openide_records_9246[[ # key\n"},
		{"openide_records_9246[[oi_idx_92", "`oi_idx_9246\\\\t USD`", "openide_records_9246[["},
		{"openide_records_9246[[", "\"gross\\\\tUSD\"", "openide_records_9246[["},
	} {
		assertScienceArkAnswer(t, h, tc.draft, tc.want)
		if tc.prefix != "" {
			kind := integrations.ConsoleColumn
			if strings.HasPrefix(tc.prefix, "openide_slots_9246@") {
				kind = integrations.ConsoleSlot
			}
			item := s.panels.suggestions.edits.Items[0]
			if strings.HasPrefix(tc.want, "`oi_idx_") {
				kind = integrations.ConsoleExport
			}
			if item.Kind != kind || kind != integrations.ConsoleExport && consoleSuggestionObjectName(item) != "" {
				t.Fatalf("incorrect Ark member preview for %q: %+v", tc.draft, item)
			}
			if err := h.driver.Key(gfx.KeyTab, 0); err != nil {
				t.Fatal(err)
			}
			if got := s.panels.prompt.Text(); got != tc.prefix+tc.want || s.busy {
				t.Fatalf("accepting %q changed the command: %q, busy=%v", tc.draft, got, s.busy)
			}
		} else if err := h.driver.Key(gfx.KeyEscape, 0); err != nil {
			t.Fatal(err)
		}
		s.panels.prompt.SetText("")
		h.app.invalidator.Invalidate()
		if err := h.driver.Pump(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestVisualScienceArkEditorFirst(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") == "" {
		t.Skip("requires R and the packaged Ark plugin")
	}
	h, _ := scienceArkHarness(t, true)
	a, p := h.app, h.app.project
	a.settings.Science.DisableRAutoStart = true
	a.ensureScienceLayout(p)
	d := openAgentContextFile(t, h, "analysis.R", "mean(iris$Sepal.Length)\n")
	wait := func(old *pluginServer) *pluginServer {
		t.Helper()
		awaitStateWithin(t, h, 45*time.Second, "R editor synchronization", func() bool {
			s, _ := a.languageSyncServer("r")
			return s != nil && s != old && s.isReady() && d.sync.opened && !p.science.busy
		})
		s, _ := a.languageSyncServer("r")
		return s
	}
	first := wait(nil)
	if p.science.client != nil || p.scienceLayout.rStartAttempted {
		t.Fatal("the opt-out must leave the console stopped")
	}
	a.openToolWindow(itemScience)
	a.sendScience(p, datasession.Request{Op: "start"})
	shared := wait(first)
	assertScienceArkKernel(t, h)
	client := p.science.client
	a.sendScience(p, datasession.Request{Op: "execute", Code: "print(openide_kernel_symbol_9246)"})
	a.restartLSPServer(shared)
	if p.science.arkRestart != shared {
		t.Fatal("a busy Ark session must defer language server restart")
	}
	rebound := wait(shared)
	awaitStateWithin(t, h, 20*time.Second, "reading the previous session", func() bool { return !p.science.busy })
	if client != p.science.client || !strings.Contains(p.science.console, "[1] 41") {
		t.Fatalf("LSP restart discarded live R objects: %s", p.science.console)
	}
	a.changeScience(p, &integrations.R, nil)
	yes := 1
	a.answerPrompt(&yes)
	editorOnly := wait(rebound)
	if p.science.client != nil || client.ArkDirectory() != "" {
		t.Fatal("stopping the console retained its live session")
	}
	a.sendScience(p, datasession.Request{Op: "start"})
	wait(editorOnly)
	client = p.science.client
	a.applyProjectTrust(p, false)
	if p.science.client != nil || client.ArkDirectory() != "" || a.scienceConsoleArkServer(p) != nil {
		t.Fatal("revoking trust left the R kernel accessible")
	}
}
