//go:build vivahead && lithevisual && (linux || darwin)

package workbench

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVisualScienceInterrupt(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []struct{ theme, lang string }{{"light", "en"}, {"dark", "zh-Hans"}} {
		t.Run(mode.theme+"-"+mode.lang, func(t *testing.T) {
			h, window := scienceHarness(t, mode.theme, mode.lang)
			h.app.echoScienceCode(h.app.project, "demo <- iris", "")
			h.app.echoScienceCode(h.app.project, "Sys.sleep(15)", "")
			s := prepareScienceInterrupt(t, h)
			shot := func(name string) {
				t.Helper()
				if err := window.Screenshot(filepath.Join(dir, "science-interrupt-"+name+"-"+mode.theme+"-"+mode.lang+".png")); err != nil {
					t.Fatal(err)
				}
			}
			shot("busy")
			h.sendNamed(h.shared("desktop.science.interrupt"))
			if !s.interrupting {
				t.Fatal("toolbar did not request an interrupt")
			}
			shot("pending")
		})
	}
}
