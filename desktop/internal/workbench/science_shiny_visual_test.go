//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/datasession"
)

func TestVisualScienceShinyArk(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_SHINY") != "1" || os.Getenv("OPENIDE_TEST_ARK_ADAPTER") == "" {
		t.Skip("requires Ark and shiny")
	}
	h, w := scienceHarness(t, "dark", "zh-Hans")
	a := h.app
	p, _ := openSyncDocumentText(t, h, a.project.root, "app.R", "shiny::shinyApp(shiny::fluidPage('OpenIDE'),function(input,output,session){})")
	s := &p.science
	t.Cleanup(func() { a.closeScience(p) })
	a.sendScience(p, datasession.Request{Op: "execute", Code: "saved_pid <- Sys.getpid(); answer <- 42L"})
	h.settleChain()
	client := s.client
	if client == nil || !s.rStarted {
		t.Fatal(s.console)
	}
	a.openToolWindow(itemScienceViewer)
	h.redraw()
	h.sendClick(center(h.hitLabeled(h.shared("desktop.science.shiny.run"))))
	awaitStateWithin(t, h, 40*time.Second, "Shiny listener", func() bool { return s.live != nil && s.live.shiny != nil && s.live.shiny.address != "" })
	addr := s.live.shiny.address
	if s.interrupt == nil || len(s.widgetPaths) != 0 {
		t.Fatal("not an interruptible app")
	}
	// The submission intentionally stays live while the page is open.
	h.frames()
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := w.Screenshot(filepath.Join(dir, "openide-shiny-running.png")); err != nil {
			t.Fatal(err)
		}
	}
	old := openURL
	defer func() { openURL = old }()
	var opened string
	openURL = func(address string) error { opened = address; return nil }
	h.sendClick(center(h.hitLabeled(h.shared("desktop.science.shiny.open"))))
	h.frames()
	if opened != addr {
		t.Fatal("browser did not receive current app URL")
	}
	h.clickLabeled(h.shared("desktop.science.shiny.stop"))
	h.settleChain()
	if s.busy || s.live != nil || s.client != client {
		t.Fatal("stopping Shiny stopped the console")
	}
	a.sendScience(p, datasession.Request{Op: "execute", Code: "stopifnot(saved_pid == Sys.getpid(),answer==42L);cat(6*7)"})
	h.settleChain()
	if !strings.HasSuffix(strings.TrimSpace(s.console), "42") {
		t.Fatalf("session lost: %.380s", s.console)
	}
}
