package pluginservice

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/1lck/Lithe-IDEA/desktop/internal/core"
	"github.com/1lck/Lithe-IDEA/desktop/internal/plugininstall"
	"github.com/1lck/Lithe-IDEA/desktop/internal/plugintrust"
	"github.com/1lck/Lithe-IDEA/desktop/internal/store"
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
