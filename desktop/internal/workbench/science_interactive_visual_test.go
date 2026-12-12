//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/caovc/openide/integrations"
)

func TestVisualScienceArkInteractive(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") == "" {
		t.Skip("set OPENIDE_TEST_R with Rscript and jsonlite available")
	}
	h, window := scienceArkHarness(t, true)
	a, p := h.app, h.app.project
	a.switchScienceProfile(p, &integrations.R)
	awaitStateWithin(t, h, 30*time.Second, "R console with the bundled Ark language server", func() bool {
		if failed := a.lspStatusFailedServer(); failed != nil {
			t.Fatalf("Ark startup failed: %s", failed.message)
		}
		server := a.lspStatusServer()
		return p.science.rStarted && !p.science.busy && server != nil && server.isReady()
	})
	server := a.lspStatusServer()
	if server.session.PluginID != scienceArkID {
		t.Fatalf("unexpected R server %s", server.session.PluginID)
	}
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	exerciseScienceInteractiveArk(t, h, func(stage string) {
		t.Helper()
		if dir != "" {
			if err := window.Screenshot(filepath.Join(dir, "openide-r-interactive-"+stage+".png")); err != nil {
				t.Fatal(err)
			}
		}
	})
	if a.lspStatusServer() != server || !server.isReady() {
		t.Fatal("interactive input or cancellation replaced the shared Ark language server")
	}
}
