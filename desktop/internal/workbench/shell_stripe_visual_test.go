//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVisualChromeStripeSASLibrariesAndGit(t *testing.T) {
	out := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if out == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(out, 0755); err != nil {
		t.Fatal(err)
	}
	for _, theme := range []string{"light", "dark"} {
		t.Run(theme, func(t *testing.T) {
			h, window := scienceHarness(t, theme, "zh-Hans")
			openSASLibrariesAndGit(t, h)
			for _, size := range []struct {
				name string
				w, h int
			}{{"wide", 1440, 900}, {"compact", 900, 510}} {
				if err := h.driver.Resize(size.w, size.h); err != nil {
					t.Fatal(err)
				}
				h.settleChain()
				checkSASStripeButtons(t, h)
				if err := window.Screenshot(filepath.Join(out, "chrome-stripe-sas-git-"+theme+"-"+size.name+".png")); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
