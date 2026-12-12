package settingswindow

import (
	"testing"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/gfx"
)

func TestInstalledRSessionPluginConfirmation(t *testing.T) {
	const id = "io.github.caovc.r"
	for _, tc := range []struct {
		name, request, confirm string
		disable                bool
	}{
		{"disable", "native.disable", "desktop.marketplace.disableR", true},
		{"uninstall", "desktop.marketplace.uninstall", "desktop.marketplace.uninstallR", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &installedFixture{enabled: map[string]bool{id: true}}
			w := f.window()
			w.ctrl.opts.RSessionPluginID = id
			w.ctrl.opts.InstalledPlugins = func() []PluginFacts {
				return []PluginFacts{{ID: id, Name: "R", Version: "1.0.0"}}
			}
			w.ctrl.opts.PluginState = func(key string) PluginState {
				return PluginState{Installed: key == id, Enabled: f.enabled[key], Version: "1.0.0"}
			}
			w.sess.page = pagePlugins
			d := openWindow(t, w)
			d.until("the marketplace index", func() bool { return w.market.status == marketReady })
			word := func(key string) string { return i18n.Shared(i18n.English, key) }
			ask := func() {
				t.Helper()
				d.click(word(tc.request))
				d.pump()
				if !d.wrapped(word("desktop.marketplace.stopRSessions")) || !d.has(word(tc.confirm)) {
					t.Fatal("missing R session warning in the settings window")
				}
				if len(f.toggles)+len(f.uninstalled) != 0 || !f.enabled[id] {
					t.Fatal("a pending or cancelled operation changed plugin state")
				}
			}
			ask()
			d.click(word("ui.cancel"))
			d.pump()
			ask()
			d.key(gfx.KeyEscape)
			d.pump()
			ask()
			// Repeated input cannot retarget a pending confirmation.
			w.askUninstall("other", "Other")
			d.click(word(tc.confirm))
			d.pump()
			if w.installed.uninstallOpen || len(f.toggles)+len(f.uninstalled) != 1 {
				t.Fatal("confirmation should dispatch once")
			}
			if tc.disable {
				if len(f.toggles) != 1 || f.toggles[0] != id || f.enabled[id] {
					t.Fatal("confirmation failed to disable R")
				}
			} else if len(f.uninstalled) != 1 || f.uninstalled[0] != id {
				t.Fatal("confirmation failed to uninstall R")
			}
		})
	}
}
