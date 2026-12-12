package pluginservice

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/plugininstall"
	"github.com/caovc/openide/desktop/internal/plugintrust"
	"github.com/caovc/openide/desktop/internal/store"
)

func TestBundledPluginFirstRun(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	prefs, root := store.At(t.TempDir()), t.TempDir()
	s, err := Open(core.NewClient(), prefs, root)
	if err != nil {
		t.Fatal(err)
	}
	const id = "io.github.example.test"
	path := writeTxArchive(t, id, "1.0.0")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	pkg := bundledPlugin{manifest: `{"id":"io.github.example.test","version":"1.0.0"}`, archive: string(raw)}
	if _, err := s.Installer.Prepare(ctx, plugininstall.Request{ArchivePath: path, Source: plugintrust.Bundled, Root: root}); !errors.Is(err, plugininstall.ErrRequest) {
		t.Fatalf("external archive accepted as bundled: %v", err)
	}
	if err := s.seedPlugin(ctx, bundledPlugin{manifest: pkg.manifest, archive: "bad"}); err == nil {
		t.Fatal("bad zip accepted")
	}
	if err := s.seedPlugin(ctx, pkg); err != nil {
		t.Fatal(err)
	}
	entries, err := s.CurrentInstalled(ctx)
	if err != nil || len(entries) != 1 || !entries[0].Enabled || entries[0].Installed.ID != id {
		t.Fatalf("built-in is not active: %+v, %v", entries, err)
	}
	rec, found, err := s.Manager.Approval(id, "1.0.0")
	if err != nil || !found || rec.Source != plugintrust.Bundled || len(rec.ArchiveSHA256) != 64 {
		t.Fatalf("missing built-in provenance: %+v %v", rec, err)
	}
	if err := s.Manager.SetEnabled(id, false); err != nil {
		t.Fatal(err)
	}
	if err := s.seedPlugin(ctx, pkg); err != nil {
		t.Fatal(err)
	}
	entries, err = s.CurrentInstalled(ctx)
	if err != nil || len(entries) != 1 || entries[0].Enabled {
		t.Fatalf("re-enabled manually disabled plugin: %+v %v", entries, err)
	}
	if err := s.Uninstall(ctx, id, nil); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(core.NewClient(), prefs, root)
	if err != nil {
		t.Fatal(err)
	}
	if err := reopened.seedPlugin(ctx, pkg); err != nil {
		t.Fatal(err)
	}
	if entries, err := reopened.CurrentInstalled(ctx); err != nil || len(entries) != 0 {
		t.Fatalf("reinstalled after removal: %+v %v", entries, err)
	}
}

func TestBundledPluginDistribution(t *testing.T) {
	if bundled.archive == "" {
		t.Skip("run with the packaged plugin linked in")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	s, err := Open(core.NewClient(), store.At(t.TempDir()), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.InstallBundled(ctx); err != nil {
		t.Fatal(err)
	}
	entries, err := s.CurrentInstalled(ctx)
	if err != nil || len(entries) != 1 || !entries[0].Enabled {
		t.Fatalf("installer did not seed a single active extension: %+v %v", entries, err)
	}
	record, found, err := s.Manager.Approval(entries[0].Installed.ID, entries[0].Installed.Version)
	if err != nil || !found || record.Source != plugintrust.Bundled || len(record.ApprovedPrograms) == 0 {
		t.Fatalf("expected reviewed bundled programs: %+v %v", record, err)
	}
}

const bundledFixtureID = "io.github.example.seed"

func bundledFixture(t *testing.T, version, program string, extraPermission bool) bundledPlugin {
	t.Helper()
	permissions := `"languageServer.launch","backend.launch"`
	if extraPermission {
		permissions += `,"workspace.metadata"`
	}
	manifest := fmt.Sprintf(`{"schemaVersion":0,"pluginAPIVersion":0,"id":"%s","version":"%s","displayName":"Test provider",
		"requires":{"languages":0,"languageServers":0,"backend":0},
		"backend":{"launch":{"kind":"packaged","path":"bin/backend"}},
		"vendor":{"id":"org.example","displayName":"Example","signatureRequirement":"publisherPackage"},
		"permissions":[%s],"activationEvents":["onLanguage:r","onWorkspaceOpen"],
		"languages":[{"id":"r","displayName":"Example language","fileExtensions":["fixture"]}],
		"languageServers":[{"languageID":"r","launch":{"kind":"packaged","path":"bin/%s"}}]}`, bundledFixtureID, version, permissions, program)
	var archive bytes.Buffer
	w := zip.NewWriter(&archive)
	for _, file := range []struct{ path, content string }{{"plugin.json", manifest}, {"bin/backend", "test backend"}, {"bin/" + program, "test payload " + version}} {
		entry, err := w.Create(bundledFixtureID + "/" + file.path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = entry.Write([]byte(file.content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return bundledPlugin{manifest: manifest, archive: archive.String()}
}

func TestBundledPluginPatch(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	root, prefs := t.TempDir(), store.At(t.TempDir())
	s, err := Open(core.NewClient(), prefs, root)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.seedPlugin(ctx, bundledFixture(t, "0.2.0", "server", false)); err != nil {
		t.Fatal(err)
	}
	// The old choice file contains only the ID and version. Its approval
	// record holds the verified archive and installed-content digests.
	reopened, err := Open(core.NewClient(), prefs, root)
	if err != nil {
		t.Fatal(err)
	}
	for _, version := range []string{"0.2.1", "0.2.1", "0.2.10", "0.2.9", "0.3.0", "1.2.12"} {
		if err := reopened.seedPlugin(ctx, bundledFixture(t, version, "server", false)); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := reopened.CurrentInstalled(ctx)
	if err != nil || len(entries) != 1 || !entries[0].Enabled || entries[0].Installed.Version != "0.2.10" {
		t.Fatalf("current versions %+v, error %v", entries, err)
	}
	var choice bundledChoice
	if ok, err := prefs.Load(bundledChoices, &choice); err != nil || !ok || choice.ID != bundledFixtureID || choice.Version != "0.2.10" {
		t.Fatalf("choice %+v: %v", choice, err)
	}
	for _, version := range []string{"0.2.0", "0.2.1", "0.2.10"} {
		record, found, err := reopened.Manager.Approval(bundledFixtureID, version)
		if err != nil || !found || record.Source != plugintrust.Bundled || len(record.ApprovedPrograms) == 0 || record.ContentDigest == "" {
			t.Fatalf("approval %s: %+v %v", version, record, err)
		}
	}
	if all, err := reopened.Manager.Installed(); err != nil || len(all) != 3 {
		t.Fatalf("unexpected versions: %+v %v", all, err)
	}
}

func TestBundledPluginPatchPreservesUserChoices(t *testing.T) {
	for _, tc := range []string{"disabled", "uninstalled", "disk", "marketplace", "edited", "unknown", "version", "provider", "program", "permission"} {
		t.Run(tc, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
			defer cancel()
			prefs, root := store.At(t.TempDir()), t.TempDir()
			s, err := Open(core.NewClient(), prefs, root)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.seedPlugin(ctx, bundledFixture(t, "0.2.0", "server", false)); err != nil {
				t.Fatal(err)
			}
			target := bundledFixture(t, "0.2.2", "server", false)
			switch tc {
			case "disabled":
				err = s.Manager.SetEnabled(bundledFixtureID, false)
			case "uninstalled":
				err = s.Uninstall(ctx, bundledFixtureID, nil)
			case "disk", "marketplace", "unknown":
				rec, ok, readErr := s.Manager.Approval(bundledFixtureID, "0.2.0")
				if readErr != nil || !ok {
					t.Fatal("missing base approval")
				}
				switch tc {
				case "disk":
					rec.Source = plugintrust.Disk
				case "marketplace":
					rec.Source = plugintrust.Marketplace
				case "unknown":
					rec.ContentDigest = ""
				}
				err = plugintrust.New(prefs).Approve(rec)
			case "edited":
				err = os.WriteFile(filepath.Join(root, bundledFixtureID, "0.2.0", "bin", "server"), []byte("local override"), 0600)
			case "version":
				plan := prepareTxPlan(t, s, bundledFixtureID, "0.2.1")
				out := s.CommitInstall(ctx, nil, plan, nil)
				err = errors.Join(out.CommitErr, out.ApprovalErr, out.EnableErr, out.CleanupErr)
			case "provider":
				const other = "dev.lithe.test.other"
				installTxFixture(t, root, other)
				err = os.WriteFile(filepath.Join(root, other, "1.0.0", "plugin.json"), []byte(`{"id":"dev.lithe.test.other","version":"1.0.0","languageServers":[{"languageID":"r"}]}`), 0600)
				if err == nil {
					err = s.Manager.SetEnabled(other, true)
				}
			case "program":
				target = bundledFixture(t, "0.2.2", "new-server", false)
			case "permission":
				target = bundledFixture(t, "0.2.2", "server", true)
			}
			if err != nil {
				t.Fatal(err)
			}
			before, err := s.CurrentInstalled(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if err = s.seedPlugin(ctx, target); err != nil {
				t.Fatal(err)
			}
			after, err := s.CurrentInstalled(ctx)
			if err != nil || !slices.Equal(before, after) {
				t.Fatalf("user state changed: before %+v, after %+v (%v)", before, after, err)
			}
			if _, ok, err := s.Manager.Approval(bundledFixtureID, "0.2.2"); err != nil || ok {
				t.Fatalf("unexpected approval: %v %v", ok, err)
			}
			var choice bundledChoice
			if ok, err := prefs.Load(bundledChoices, &choice); err != nil || !ok || choice.Version != "0.2.0" {
				t.Fatalf("skipped upgrade changed choice: %+v %v", choice, err)
			}
		})
	}
}

type bundledReviewKernel struct {
	*core.Client
	duringReview func()
}

func (k *bundledReviewKernel) ReviewMarketplaceInstall(ctx context.Context, manifest json.RawMessage, id, version string, programs []json.RawMessage, capabilities map[string][]int) (core.MarketplaceReview, error) {
	if change := k.duringReview; change != nil {
		k.duringReview = nil
		change()
	}
	return k.Client.ReviewMarketplaceInstall(ctx, manifest, id, version, programs, capabilities)
}

func TestBundledPluginPatchRechecksAfterPreparation(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	kernel := &bundledReviewKernel{Client: core.NewClient()}
	s, err := Open(kernel, store.At(t.TempDir()), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err = s.seedPlugin(ctx, bundledFixture(t, "0.2.0", "server", false)); err != nil {
		t.Fatal(err)
	}
	kernel.duringReview = func() {
		if err := s.Manager.SetEnabled(bundledFixtureID, false); err != nil {
			t.Fatal(err)
		}
	}
	if err = s.seedPlugin(ctx, bundledFixture(t, "0.2.1", "server", false)); err != nil {
		t.Fatal(err)
	}
	all, err := s.Manager.Installed()
	if err != nil || len(all) != 1 || all[0].Enabled || all[0].Installed.Version != "0.2.0" {
		t.Fatalf("disabled during archive validation: %+v %v", all, err)
	}
}

func TestBundledPluginPatchVersions(t *testing.T) {
	if !bundledPatch("1.2.9", "1.2.10") {
		t.Fatal("numeric patch increase rejected")
	}
	for _, invalid := range []string{"", "1.2", "1.2.3.1", "1.2.03", "1.2.3-beta", "1.2.3+dev", "1.2.-2", "1.2.+3", "1.2.4294967296", "1.02.3", "v1.2.3"} {
		if bundledPatch("1.2.1", invalid) || bundledPatch(invalid, "1.2.4") {
			t.Errorf("unexpected patch version %q", invalid)
		}
	}
}
