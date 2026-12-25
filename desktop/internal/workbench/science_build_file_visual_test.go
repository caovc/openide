//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVisualScienceBuildFile(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR to capture R test actions")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []struct{ theme, language string }{{"light", "en"}, {"dark", "zh-Hans"}} {
		h, window := scienceHarness(t, mode.theme, mode.language)
		p, d, f := openScienceBuildFileFixture(t, h)
		showScienceBuild(t, h)
		test, peer := f.actions(h.app.language())
		if mode.theme == "dark" {
			h.clickLabeled(peer.title)
			h.settleChain()
			d = p.selectedDocument(p.docs.group)
			f = h.app.scienceBuildFileFor(p, d)
			if f.current != incrementTest {
				t.Fatal("Build did not switch from the source to its test")
			}
			test, peer = f.actions(h.app.language())
		}
		h.hitLabeled(test.title)
		h.hitLabeled(peer.title)
		focusRScript(t, h, d, 0)
		h.redraw()
		h.clickLabeled(h.shared("desktop.science.rScript.actions"))
		h.popupHit(test.title)
		h.popupHit(peer.title)
		if err := window.Screenshot(filepath.Join(dir, "science-build-file-"+mode.theme+"-"+mode.language+".png")); err != nil {
			t.Fatal(err)
		}
	}
}
