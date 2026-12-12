//go:build vivahead && lithevisual && !darwin

package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/store"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"
)

func TestVisualDesktopMenusCompact(t *testing.T) {
	out := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if out == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, look := range []struct{ theme, language string }{{"dark", "zh-Hans"}, {"light", "en-US"}} {
		t.Run(look.theme, func(t *testing.T) {
			prefs := store.At(t.TempDir())
			if err := prefs.Save(settingsFile, map[string]string{"theme": look.theme}); err != nil {
				t.Fatal(err)
			}
			var session *headless.Session
			h := newHarnessWithDriver(t, Options{Kernel: core.NewClient(), Store: prefs, Languages: []string{look.language}}, func(config app.Config) (*app.Driver, func(), error) {
				var err error
				session, err = headless.Open(config, nil, headless.Options{})
				if err != nil {
					return nil, nil, err
				}
				return session.Driver(), session.Close, nil
			})
			h.open(t.TempDir())
			openSyncDocumentText(t, h, h.app.project.root, "analysis.R", "mean(1:10)\n")
			if err := h.driver.Resize(640, 520); err != nil {
				t.Fatal(err)
			}
			h.settleChain()
			h.clickNamed(h.shared("desktop.menu.open"))
			h.popupClick(h.shared("desktop.science.title"))
			h.popupHit(desktopMenuCommand(t, h.app, "science.settingsR").title)
			if err := session.Screenshot(filepath.Join(out, "compact-science-menu-"+look.theme+".png")); err != nil {
				t.Fatal(err)
			}
		})
	}
}
