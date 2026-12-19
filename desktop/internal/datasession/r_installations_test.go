package datasession

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"testing"
)

func TestInstalledRLaunchersReadOnly(t *testing.T) {
	root := t.TempDir()
	makeInstallation := func(name string) RInstallation {
		t.Helper()
		dir := filepath.Join(root, name)
		base := filepath.Join(dir, "library", "base")
		exe := filepath.Join(dir, "bin", "Rscript.exe")
		for _, path := range []string{base, filepath.Dir(exe)} {
			if err := os.MkdirAll(path, 0700); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(base, "DESCRIPTION"), []byte("Package: base\nVersion: 4.5.1\n"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(exe, []byte("not a runnable binary"), 0700); err != nil {
			t.Fatal(err)
		}
		return RInstallation{Launcher: exe, BasePackage: base}
	}
	first, second := makeInstallation("测试 A"), makeInstallation("B")
	candidates := []string{"relative/Rscript", first.Launcher, filepath.Join(root, "missing"), first.Launcher, second.Launcher}
	if runtime.GOOS != "windows" {
		link := filepath.Join(root, "linked")
		if err := os.Symlink(first.Launcher, link); err != nil {
			t.Fatal(err)
		}
		candidates = append(candidates, link)
	}
	got, err := installedRLaunchers(t.Context(), candidates)
	if err != nil || !slices.Equal(got, []RInstallation{first, second}) {
		t.Fatalf("installations = %#v, err %v", got, err)
	}
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	if got, err := installedRLaunchers(cancelled, candidates); !errors.Is(err, context.Canceled) || len(got) != 0 {
		t.Fatalf("cancelled query returned installations: %v %v", got, err)
	}
}

func TestRInstallationSearchNeverProbesPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the executable marker fixture is a POSIX shell script")
	}
	root := t.TempDir()
	bin := filepath.Join(root, "bin")
	if err := os.MkdirAll(bin, 0700); err != nil {
		t.Fatal(err)
	}
	launcher := filepath.Join(bin, "Rscript")
	marker := filepath.Join(root, "ran")
	t.Setenv("R_TEST_MARKER", marker)
	t.Setenv("PATH", "."+string(os.PathListSeparator)+bin)
	t.Setenv("R_HOME", root)
	// No DESCRIPTION means that resolving the version by executing the
	// shim would be tempting. It must remain an unversioned menu choice.
	if err := os.WriteFile(launcher, []byte("#!/bin/sh\n: > \"$R_TEST_MARKER\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	found, err := DiscoverRInstallations(t.Context(), nil)
	if len(found) == 0 || found[0] != (RInstallation{Launcher: launcher}) {
		t.Fatalf("expected the unversioned PATH entry, got %v (%v)", found, err)
	}
	if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("discovery executed the candidate")
	}
}

func TestRInstallationSearchLimits(t *testing.T) {
	root := t.TempDir()
	var candidates []string
	for i := range maxRVersionFolders + 1 {
		path := filepath.Join(root, "r-"+strconv.Itoa(i)+".exe")
		if err := os.WriteFile(path, []byte("fixture"), 0700); err != nil {
			t.Fatal(err)
		}
		candidates = append(candidates, path)
	}
	names, err := rVersionFolders(root)
	if err != nil || len(names) != maxRVersionFolders || !slices.IsSorted(names) {
		t.Fatalf("unbounded or unordered enumeration: %d names, %v", len(names), err)
	}
	got, err := installedRLaunchers(t.Context(), candidates)
	if err != nil || len(got) != maxRInstallations || got[0].Launcher != candidates[0] {
		t.Fatalf("did not bound the menu or retain the preferred choice: %d entries, %v", len(got), err)
	}
}
