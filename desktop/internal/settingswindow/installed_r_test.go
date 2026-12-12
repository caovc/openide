package settingswindow

import (
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/plugintrust"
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

func TestInstalledEnableRReplacement(t *testing.T) {
	const ark = "io.github.caovc.r"
	for _, tc := range []struct {
		id, kind, language string
		confirm            bool
	}{
		{"example.r", CapabilityLanguageServer, "r", true},
		{ark, CapabilityLanguageServer, "r", false},
		{"example.sas", CapabilityLanguageServer, "sas", false},
		{"example.other", CapabilityToolWindow, "r", false},
	} {
		t.Run(tc.id, func(t *testing.T) {
			f := &installedFixture{enabled: map[string]bool{}}
			w := f.window()
			w.ctrl.opts.RSessionPluginID = ark
			w.ctrl.opts.InstalledPlugins = func() []PluginFacts {
				return []PluginFacts{{ID: tc.id, Name: "Example", Version: "1.0.0",
					Capabilities: []PluginCapability{{Kind: tc.kind, ID: tc.language}}}}
			}
			w.ctrl.opts.PluginState = func(key string) PluginState {
				return PluginState{Installed: key == tc.id, Enabled: f.enabled[key], Version: "1.0.0"}
			}
			w.sess.page = pagePlugins
			d := openWindow(t, w)
			d.until("the marketplace index", func() bool { return w.market.status == marketReady })
			word := func(key string) string { return i18n.Shared(i18n.English, key) }
			d.click(word("desktop.marketplace.enable"))
			d.pump()
			if tc.confirm {
				if !d.wrapped(word("desktop.marketplace.replaceArkWarning")) || len(f.toggles) != 0 {
					t.Fatal("R language server enabled without warning about workspace loss")
				}
				d.click(word("ui.cancel"))
				d.pump()
				if len(f.toggles) != 0 {
					t.Fatal("cancel enabled the plugin")
				}
				d.click(word("desktop.marketplace.enable"))
				d.pump()
				d.click(word("desktop.marketplace.replaceArk"))
			}
			if !f.enabled[tc.id] || len(f.toggles) != 1 || len(f.uninstalled) != 0 {
				t.Fatal("the selected plugin should be enabled once")
			}
		})
	}
}

func TestPluginInstallRReplacement(t *testing.T) {
	for _, source := range []string{"marketplace", "disk", "update all"} {
		t.Run(source, func(t *testing.T) {
			var feedback PluginInstallFeedback
			w := newWindow(NewController(Options{
				InstallPlugin:         func(_ core.MarketplacePlugin, f PluginInstallFeedback) { feedback = f },
				InstallPluginFromFile: func(_ string, f PluginInstallFeedback) { feedback = f },
			}), Values{})
			plugin := core.MarketplacePlugin{ID: "example.r", Name: "Example", Availability: core.MarketplaceAvailability{Version: "2.0.0"}}
			switch source {
			case "marketplace":
				w.startMarketplaceInstall(plugin)
			case "disk":
				w.startLocalPluginInstall("example.zip")
			case "update all":
				w.startMarketplaceUpdateAll([]updateAllItem{{plugin: plugin}})
			}
			d := openWindow(t, w)
			word := func(key string) string { return i18n.Shared(i18n.English, key) }
			switch source {
			case "marketplace":
				d.click(word("native.download"))
			case "update all":
				d.click(word("desktop.marketplace.updateAllStart"))
			}
			if feedback.WarnArkReplacement == nil {
				t.Fatal("missing warning callback")
			}
			feedback.WarnArkReplacement()
			decision := pluginReviewDecision(t, w, feedback, plugintrust.Review{Permissions: []string{"example.read"}}, true)
			d.until("Ark warning and verified permissions", func() bool {
				select {
				case <-decision:
					t.Fatal("a reusable approval skipped workspace consent")
				default:
				}
				return d.wrapped(word("desktop.marketplace.replaceArkWarning")) && d.text("example.read")
			})
			switch source {
			case "marketplace":
				d.click(word("desktop.marketplace.installRServer"))
			case "disk":
				d.click(word("desktop.marketplace.cancel"))
			case "update all":
				d.click(word("desktop.marketplace.updateAllSkip"))
			}
			expectPluginDecision(t, decision, source == "marketplace")
		})
	}
}
