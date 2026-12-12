//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/caovc/openide/integrations"
)

func TestVisualScienceProfileOptions(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, style := range []struct{ theme, language string }{{"light", "zh-Hans"}, {"dark", "en"}} {
		t.Run(style.theme+"-"+style.language, func(t *testing.T) {
			h, window := scienceHarness(t, style.theme, style.language)
			a, p := h.app, h.app.project
			if style.theme == "dark" {
				if err := h.driver.Resize(minWindowWidth, minWindowHeight); err != nil {
					t.Fatal(err)
				}
				h.settleChain()
			}
			for _, provider := range []*integrations.Provider{&integrations.R, &integrations.SAS} {
				a.switchScienceProfile(p, provider)
				h.redraw()
				h.settleChain()
				h.sendNamed(h.shared("desktop.science.profile.options"))
				h.settleChain()
				h.sendClick(center(h.sciencePanelCheck(itemSciencePackages).Bounds))
				h.settleChain()
				h.frames()
				if p.scienceProfile() != provider || h.sciencePanelCheck(itemSciencePackages).Checked || p.science.client != nil {
					t.Fatal("profile selection did not settle")
				}
				name := "science-profile-options-" + scienceProfileKey(provider) + "-" + style.theme + "-" + style.language
				if err := window.Screenshot(filepath.Join(dir, name+".png")); err != nil {
					t.Fatal(err)
				}
				h.sendNamed(h.shared("desktop.science.profile.done"))
				h.settleChain()
			}
		})
	}
}
