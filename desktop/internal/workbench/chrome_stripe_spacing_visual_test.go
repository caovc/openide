//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVisualChromeStripeSpacing(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, look := range []struct{ theme, language string }{{"light", "zh-Hans"}, {"dark", "en"}} {
		t.Run(look.theme+"-"+look.language, func(t *testing.T) {
			h, window := scienceHarness(t, look.theme, look.language)
			for _, size := range []struct {
				name          string
				width, height int
			}{{"normal", 1440, 900}, {"compact", 1120, 510}} {
				if err := h.driver.Resize(size.width, size.height); err != nil {
					t.Fatal(err)
				}
				h.settleChain()
				openStripeHelpAndBackground(t, h)
				name := "chrome-stripe-help-background-" + size.name + "-" + look.theme + "-" + look.language + ".png"
				if err := window.Screenshot(filepath.Join(dir, name)); err != nil {
					t.Fatal(err)
				}
				h.click(center(h.frontLabeled(h.shared("desktop.workbenchBackground.close"))))
				h.settleChain()
				h.click(center(h.button(itemScienceHelp)))
				h.settleChain()
			}
		})
	}
}
