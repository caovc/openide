package pluginservice

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/1lck/Lithe-IDEA/desktop/internal/core"
	"github.com/1lck/Lithe-IDEA/desktop/internal/plugininstall"
	"github.com/1lck/Lithe-IDEA/desktop/internal/pluginmanager"
	"github.com/1lck/Lithe-IDEA/desktop/internal/pluginpkg"
	"github.com/1lck/Lithe-IDEA/desktop/internal/pluginprofile"
	"github.com/1lck/Lithe-IDEA/desktop/internal/plugintrust"
	"github.com/1lck/Lithe-IDEA/desktop/internal/store"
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
