package pluginservice

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/plugininstall"
	"github.com/caovc/openide/desktop/internal/pluginmanager"
	"github.com/caovc/openide/desktop/internal/pluginpkg"
	"github.com/caovc/openide/desktop/internal/pluginprofile"
	"github.com/caovc/openide/desktop/internal/plugintrust"
	"github.com/caovc/openide/desktop/internal/store"
)

func TestProfileInstalledInventory(t *testing.T) {
	root := t.TempDir()
	service, err := Open(&fakeKernel{}, store.At(t.TempDir()), root)
	if err != nil {
		t.Fatal(err)
	}
	const hidden, mixed = "dev.lithe.test.single", "dev.lithe.test.mixed"
	installTxFixture(t, root, hidden, mixed)
	manifest := func(id string) string { return filepath.Join(root, id, "1.0.0", pluginpkg.ManifestFile) }
	for id, decl := range map[string]string{
		hidden: `{"languages":[{"id":"java"}],"activationEvents":["onWorkspaceOpen"]}`,
		mixed:  `{"languageServers":[{"languageID":"java"},{"languageID":"kotlin"}]}`,
	} {
		if err := os.WriteFile(manifest(id), []byte(decl), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := service.Manager.Installed()
	if err != nil || len(entries) != 1 || entries[0].Installed.ID != mixed {
		t.Fatalf("inventory: %+v, %v", entries, err)
	}
	if err := service.Manager.SetEnabled(hidden, true); !errors.Is(err, pluginmanager.ErrUnknownPlugin) {
		t.Fatalf("enable hidden: %v", err)
	}
	if _, err := os.Stat(manifest(hidden)); err != nil {
		t.Fatalf("hidden package changed: %v", err)
	}
	if err := service.Manager.SetEnabled(mixed, true); err != nil {
		t.Fatal(err)
	}
	entries, err = service.Manager.Installed()
	if err != nil || len(entries) != 1 || !entries[0].Enabled {
		t.Fatalf("enabled inventory: %+v, %v", entries, err)
	}
	if _, ok, err := service.LanguageServerProvider(t.Context(), entries, "kotlin"); !ok || err != nil {
		t.Fatalf("mixed provider %v, %v", ok, err)
	}
	if session, err := service.StartLanguageServer(t.Context(), entries, "java", BackendRequest{}); session != nil || err != nil {
		t.Fatalf("syntax-only server %v, %v", session, err)
	}
	if _, err := service.Manager.Apply(t.Context(), core.PluginUninstall, hidden, nil); err != nil {
		t.Fatalf("explicit uninstall: %v", err)
	}
	if _, err := os.Stat(manifest(hidden)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("explicit uninstall left hidden package: %v", err)
	}
}

type profileKernel struct {
	fakeKernel
	normalized json.RawMessage
}

func TestProfilePendingUpdatesPreserveHiddenBaseOnly(t *testing.T) {
	root := t.TempDir()
	s, err := Open(&fakeKernel{}, store.At(t.TempDir()), root)
	if err != nil {
		t.Fatal(err)
	}
	const hidden, disabled, gone = "dev.lithe.test.hidden", "dev.lithe.test.disabled", "dev.lithe.test.gone"
	const index = "https://example.test/plugins.json"
	installTxFixture(t, root, hidden, disabled)
	manifest := []byte(`{"languages":[{"id":"java"}]}`)
	if err := os.WriteFile(filepath.Join(root, hidden, "1.0.0", pluginpkg.ManifestFile), manifest, 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.Manager.SetEnabled(disabled, false); err != nil {
		t.Fatal(err)
	}
	ids := []string{hidden, disabled, gone}
	for _, id := range ids {
		stage, err := pluginpkg.NewStaging(root)
		if err != nil {
			t.Fatal(err)
		}
		// All staged manifests look excluded. Only the installed base counts.
		if err := os.WriteFile(filepath.Join(stage, pluginpkg.ManifestFile), manifest, 0600); err != nil {
			t.Fatal(err)
		}
		previous := plugintrust.Record{PluginID: id, Version: "1.0.0", Source: plugintrust.Marketplace, MarketplaceIndexURL: index}
		if err := s.Installer.StageAutomatic(plugininstall.Plan{Root: root, Staging: stage, ID: id, Version: "2.0.0",
			Source: plugintrust.Marketplace, MarketplaceIndexURL: index}, previous); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.ActivatePendingUpdates(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		if pending, err := s.Installer.HasPending(root, id); err != nil || pending != (id == hidden) {
			t.Fatalf("pending %s = %v, %v", id, pending, err)
		}
	}
	if _, found, err := s.Manager.Approval(hidden, "2.0.0"); found || err != nil {
		t.Fatalf("approval created for hidden update: %v, %v", found, err)
	}
	if entries, err := s.CurrentInstalled(t.Context()); err != nil || len(entries) != 1 || entries[0].Installed.ID != disabled || entries[0].Enabled {
		t.Fatalf("inventory changed: %+v, %v", entries, err)
	}
}

func (k *profileKernel) ValidatePluginManifest(context.Context, json.RawMessage, map[string][]int) (json.RawMessage, error) {
	return k.normalized, nil
}

func TestProfileInstallationUsesValidatedManifest(t *testing.T) {
	kernel := &profileKernel{normalized: json.RawMessage(`{"languages":[{"id":"java"}]}`)}
	service, err := Open(kernel, store.At(t.TempDir()), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	request := plugininstall.Request{Root: service.Root, ArchivePath: writeTxArchive(t, "dev.lithe.test.single", "1.0.0"), Source: plugintrust.Disk}
	if _, err := service.Installer.Prepare(t.Context(), request); !errors.Is(err, pluginprofile.ErrUnavailable) || kernel.reviewManifest != nil {
		t.Fatalf("unsupported manifest got to review: %v, %s", err, kernel.reviewManifest)
	}
	kernel.normalized = json.RawMessage(`{ "languages": [{"id":"java"},{"id":"kotlin"}] }`)
	normalized, err := (installValidator{kernel}).ValidatePluginManifest(t.Context(), nil, nil)
	if err != nil || !bytes.Equal(normalized, kernel.normalized) {
		t.Fatalf("changed normalized bytes: %q, %v", normalized, err)
	}
}
