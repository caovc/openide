//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/caovc/openide/integrations"
)

func TestVisualScienceProfilePreview(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("SAS is available on Windows")
	}
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	h, window := scienceHarness(t, "light", "zh-Hans")
	p := h.app.project
	h.app.switchScienceProfile(p, &integrations.SAS)
	h.redraw()
	h.settleChain()
	if p.science.client != nil || !h.shows(h.shared("desktop.science.profilePreview.windowsOnly")) {
		t.Fatal("SAS layout did not show a preview")
	}
	h.pageHit(h.shared("desktop.science.profilePreview.backToR"))
	for _, key := range []string{"desktop.science.profilePreview.libraries", "desktop.science.profilePreview.flow", "desktop.science.profilePreview.results"} {
		if !h.showsWrapped(h.shared(key)) {
			t.Fatalf("missing preview hint %q", key)
		}
	}
	if err := window.Screenshot(filepath.Join(dir, "science-profile-preview-light-zh-Hans.png")); err != nil {
		t.Fatal(err)
	}
}
