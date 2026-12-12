package workbench

import (
	"encoding/json"
	"testing"

	"github.com/caovc/openide/desktop/internal/plugininstall"
	"github.com/caovc/openide/desktop/internal/settingswindow"
)

func TestPluginRGeneratorDependency(t *testing.T) {
	a := &App{}
	server := []settingswindow.PluginCapability{{Kind: settingswindow.CapabilityLanguageServer, ID: "r"}}
	a.pluginFacts.Store(&[]settingswindow.PluginFacts{
		{ID: scienceArkID, Capabilities: server},
		{ID: "example.other", Capabilities: []settingswindow.PluginCapability{{Kind: settingswindow.CapabilityToolWindow, ID: "r"}}},
		{ID: "example.r", Capabilities: server},
		{ID: "example.incomplete", FallbackRServer: true},
	})
	if a.knownArkReplacement(scienceArkID) || a.knownArkReplacement("example.other") || !a.knownArkReplacement("example.r") || !a.knownArkReplacement("example.incomplete") {
		t.Fatal("only a competing R server should redirect to the installed plugin page")
	}
}

func TestPluginReplacesArk(t *testing.T) {
	const rServer = `{"languageServers":[{"languageID":"sas"},{"languageID":"r"}]}`
	for _, tc := range []struct {
		name, id, manifest string
		want, invalid      bool
	}{
		{"another server", "example.r", rServer, true, false},
		{"Ark itself", scienceArkID, rServer, false, false},
		{"syntax only", "example.r", `{"languages":[{"id":"r"}]}`, false, false},
		{"another language", "example.r", `{"languageServers":[{"languageID":"sas"}]}`, false, false},
		{"invalid manifest", "example.r", `{`, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			replace, err := pluginReplacesArk(plugininstall.Plan{ID: tc.id, Manifest: json.RawMessage(tc.manifest)})
			if replace != tc.want || (err != nil) != tc.invalid {
				t.Fatalf("replace=%v, error=%v", replace, err)
			}
		})
	}
}
