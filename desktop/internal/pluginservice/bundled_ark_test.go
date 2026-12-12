package pluginservice

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/plugininstall"
	"github.com/caovc/openide/desktop/internal/plugintrust"
	"github.com/caovc/openide/desktop/internal/store"
)

func arkFixture(t *testing.T, version, adapter, comment string) bundledPlugin {
	t.Helper()
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	manifest := fmt.Sprintf(`{"schemaVersion":0,"pluginAPIVersion":0,"id":"%s","version":"%s","displayName":"R (Posit Ark)",
		"requires":{"languages":0,"languageServers":0},
		"vendor":{"id":"io.github.caovc","displayName":"caovc","signatureRequirement":"none"},
		"permissions":["languageServer.launch"],"activationEvents":["onLanguage:r"],
		"languages":[{"id":"r","displayName":"R","fileExtensions":["r"]}],
		"languageServers":[{"languageID":"r","launch":{"kind":"packaged","path":"bin/openide-ark-lsp%s"}}]}`, bundledArkID, version, suffix)
	var archive bytes.Buffer
	w := zip.NewWriter(&archive)
	if err := w.SetComment(comment); err != nil {
		t.Fatal(err)
	}
	for _, file := range []struct{ name, content string }{
		{"plugin.json", manifest}, {"bin/openide-ark-lsp" + suffix, adapter}, {"bin/ark" + suffix, "upstream"},
	} {
		header := &zip.FileHeader{Name: bundledArkID + "/" + file.name}
		header.SetMode(0755)
		writer, err := w.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := writer.Write([]byte(file.content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return bundledPlugin{manifest: manifest, archive: archive.String()}
}

func TestBundledArkAdapterUpgrade(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	prefs, root := store.At(t.TempDir()), t.TempDir()
	s, err := Open(core.NewClient(), prefs, root)
	if err != nil {
		t.Fatal(err)
	}
	old := arkFixture(t, "0.2.1", "legacy", "")
	current := arkFixture(t, "0.2.2", "session", "")
	if err := s.seedPlugin(ctx, old); err != nil {
		t.Fatal(err)
	}
	if path, err := s.bundledArkAdapter(ctx, old); err != nil || path != "" {
		t.Fatalf("legacy package selected for session: %q %v", path, err)
	}
	s, err = Open(core.NewClient(), prefs, root)
	if err != nil {
		t.Fatal(err)
	}
	for _, pkg := range []bundledPlugin{current, old, current} {
		if err := s.seedPlugin(ctx, pkg); err != nil {
			t.Fatal(err)
		}
	}
	path, err := s.bundledArkAdapter(ctx, current)
	if err != nil || filepath.Dir(path) != filepath.Join(root, bundledArkID, "0.2.2", "bin") {
		t.Fatalf("session adapter missing after patch: %q %v", path, err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "session" {
		t.Fatalf("wrong adapter: %q %v", data, err)
	}
	preparing, preparation, err := s.beginRuntimePreparation(ctx, bundledArkID)
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := s.bundledArkAdapter(preparing, current)
	preparation.finish(nil)
	if err != nil || adapter != path {
		t.Fatalf("language server preparation blocked the adapter: %q %v", adapter, err)
	}
	// Different ZIP metadata may describe exactly the same approved files.
	repacked := arkFixture(t, "0.2.2", "session", "second build")
	other := arkFixture(t, "0.2.2", "different adapter", "")
	if path, err := s.bundledArkAdapter(ctx, other); err != nil || path != "" {
		t.Fatalf("different release with the same version accepted: %q %v", path, err)
	}
	if adapter, err := s.bundledArkAdapter(ctx, repacked); err != nil || adapter != path {
		t.Fatalf("matching release no longer accepted: %q %v", adapter, err)
	}
	if err := s.Disable(ctx, bundledArkID, nil); err != nil {
		t.Fatal(err)
	}
	if path, err := s.bundledArkAdapter(ctx, current); err != nil || path != "" {
		t.Fatalf("disabled adapter remained usable: %q %v", path, err)
	}
}

func TestBundledArkAdapterApproval(t *testing.T) {
	for _, tc := range []string{"disk", "impostor", "unlinked", "edited", "permissions", "programs", "archive", "busy", "removed"} {
		t.Run(tc, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
			defer cancel()
			prefs, root := store.At(t.TempDir()), t.TempDir()
			s, err := Open(core.NewClient(), prefs, root)
			if err != nil {
				t.Fatal(err)
			}
			current := arkFixture(t, "0.2.2", "session", "")
			if tc == "disk" || tc == "impostor" {
				archive := current.archive
				if tc == "impostor" {
					archive = arkFixture(t, "0.2.2", "other adapter", "").archive
				}
				file := filepath.Join(t.TempDir(), "plugin.zip")
				if err := os.WriteFile(file, []byte(archive), 0600); err != nil {
					t.Fatal(err)
				}
				plan, err := s.Installer.Prepare(ctx, plugininstall.Request{Root: root, Source: plugintrust.Disk, ArchivePath: file})
				if err != nil {
					t.Fatal(err)
				}
				out := s.CommitInstall(ctx, nil, plan, nil)
				if err := errors.Join(out.CommitErr, out.ApprovalErr, out.EnableErr, out.CleanupErr); err != nil {
					t.Fatal(err)
				}
			}
			if err := s.seedPlugin(ctx, current); err != nil {
				t.Fatal(err)
			}
			record, found, err := s.Manager.Approval(bundledArkID, "0.2.2")
			if err != nil || !found {
				t.Fatalf("approval %v %v", found, err)
			}
			switch tc {
			case "disk", "impostor":
				if record.Source != plugintrust.Disk || record.ArchiveSHA256 != "" {
					t.Fatalf("manual installation replaced: %+v", record)
				}
			case "unlinked":
				current = bundledPlugin{}
			case "edited":
				path, err := s.bundledArkAdapter(ctx, current)
				if err != nil || path == "" {
					t.Fatalf("missing initial adapter %q %v", path, err)
				}
				if err := os.WriteFile(path, []byte("modified"), 0755); err != nil {
					t.Fatal(err)
				}
			case "permissions", "programs", "archive":
				switch tc {
				case "permissions":
					record.Permissions = nil
				case "programs":
					record.ApprovedPrograms = nil
				case "archive":
					record.ArchiveSHA256 = ""
				}
				err = plugintrust.New(prefs).Approve(record)
			case "busy":
				ticket := s.ReserveLifecycle(bundledArkID)
				defer ticket.Release()
			case "removed":
				err = s.Uninstall(ctx, bundledArkID, nil)
			}
			if err != nil {
				t.Fatal(err)
			}
			path, err := s.bundledArkAdapter(ctx, current)
			if err != nil || (path != "") != (tc == "disk") {
				t.Fatalf("adapter path %q, error %v", path, err)
			}
		})
	}
}

func TestBundledArkAdapterBrokenNeighbor(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	root := t.TempDir()
	s, err := Open(core.NewClient(), store.At(t.TempDir()), root)
	if err != nil {
		t.Fatal(err)
	}
	const broken, earlier, later = "dev.lithe.test.broken", "dev.lithe.test.other", "org.example.other"
	installTxFixture(t, root, broken, earlier, later)
	for _, id := range []string{broken, earlier, later} {
		if err := s.Manager.SetEnabled(id, true); err != nil {
			t.Fatal(err)
		}
	}
	write := func(id, version, manifest string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, id, version, "plugin.json"), []byte(manifest), 0600); err != nil {
			t.Fatal(err)
		}
	}
	check := func(pkg bundledPlugin, want string) {
		t.Helper()
		if got, err := s.bundledArkAdapter(ctx, pkg); err != nil || got != want {
			t.Fatalf("resolved adapter %q, error %v, want %q", got, err, want)
		}
	}
	write(broken, "1.0.0", `{"id":`)
	if err := os.MkdirAll(filepath.Join(root, broken, "not-semver"), 0700); err != nil {
		t.Fatal(err)
	}
	// A stale, invalid version cannot override the service list of the
	// valid 1.0.0 version, even if the stale one once handled R.
	obsolete := filepath.Join(root, later, "not-semver")
	if err := os.MkdirAll(obsolete, 0700); err != nil {
		t.Fatal(err)
	}
	write(later, "not-semver", `{"languageServers":[{"languageID":"r"}]}`)
	// A damaged neighbor can predate both the first launch and a patch.
	// Exercise both checks under the install locks before resolving Ark.
	if err := s.seedPlugin(ctx, arkFixture(t, "0.2.1", "legacy", "")); err != nil {
		t.Fatal(err)
	}
	pkg := arkFixture(t, "0.2.2", "session", "")
	if err := s.seedPlugin(ctx, pkg); err != nil {
		t.Fatal(err)
	}
	path, err := s.bundledArkAdapter(ctx, pkg)
	if err != nil || path == "" {
		t.Fatalf("missing upgraded adapter: %q %v", path, err)
	}
	check(pkg, path)
	// Equivalent files in a different ZIP force a cold release lookup.
	check(arkFixture(t, "0.2.2", "session", "repacked"), path)
	badManifest := filepath.Join(root, broken, "1.0.0", "plugin.json")
	if err := os.Truncate(badManifest, MaxManifestBytes+1); err != nil {
		t.Fatal(err)
	}
	check(pkg, path)
	if err := os.Remove(badManifest); err != nil {
		t.Fatal(err)
	}
	check(pkg, path)

	// Core resolves simultaneous claims in ID order. Respect its winner.
	const provider = `{"languageServers":[{"languageID":"r"}]}`
	write(later, "1.0.0", provider)
	check(pkg, path)
	write(earlier, "1.0.0", provider)
	check(pkg, "")
	write(earlier, "1.0.0", `{}`)
	// With a damaged activation declaration the lifecycle cannot see this
	// competitor, but language service discovery still sees its R server.
	write(later, "1.0.0", `{"activationEvents":false,"languageServers":[{"languageID":"r"}]}`)
	check(pkg, "")
	if err := s.Manager.SetEnabled(later, false); err != nil {
		t.Fatal(err)
	}
	check(pkg, path)
	write(bundledArkID, "0.2.2", `{"id":`)
	check(pkg, "")
}

func TestBundledArkKeepsUserProvider(t *testing.T) {
	const other = "org.example.r"
	for _, version := range []string{"1.0.0", "not-semver"} {
		t.Run(version, func(t *testing.T) {
			root := t.TempDir()
			s, err := Open(core.NewClient(), store.At(t.TempDir()), root)
			if err != nil {
				t.Fatal(err)
			}
			dir := filepath.Join(root, other, version)
			if err := os.MkdirAll(dir, 0700); err != nil {
				t.Fatal(err)
			}
			badLaunch := `{"languageServers":[{"languageID":"r","launch":false}]}`
			if err := os.WriteFile(filepath.Join(dir, "plugin.json"), []byte(badLaunch), 0600); err != nil {
				t.Fatal(err)
			}
			if err := s.Manager.SetEnabled(other, true); err != nil {
				t.Fatal(err)
			}
			// The settings warning must survive a failed capabilities
			// projection, without presenting the broken plugin as usable.
			row := installedSummaryOf(installedManifest{manifest: []byte(badLaunch)}, core.PluginSummary{PluginID: other})
			if len(row.FallbackServerIDs) != 1 || row.FallbackServerIDs[0] != "r" || len(row.Summary.Capabilities) != 0 {
				t.Fatalf("lost lifecycle claim or restored a rejected capability: %+v", row)
			}
			if err := s.seedPlugin(t.Context(), arkFixture(t, "0.2.2", "session", "")); err != nil {
				t.Fatal(err)
			}
			entries, err := s.Manager.Installed()
			if err != nil || len(entries) != 1 || entries[0].Installed.ID != other || !entries[0].Enabled {
				t.Fatalf("seeding Ark displaced the selected R provider: %v, %v", entries, err)
			}
		})
	}
}

func TestBundledArkAdapterDistribution(t *testing.T) {
	if bundled.archive == "" {
		t.Skip("run with openide_bundled_plugin and the packaged R plugin")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	s, err := Open(core.NewClient(), store.At(t.TempDir()), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.InstallBundled(ctx); err != nil {
		t.Fatal(err)
	}
	path, err := s.BundledArkAdapter(ctx)
	if err != nil || path == "" {
		t.Fatalf("linked Ark adapter not available: %q %v", path, err)
	}
}
