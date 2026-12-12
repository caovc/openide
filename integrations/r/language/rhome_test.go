package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func makeMacRHome(t *testing.T, home string) {
	t.Helper()
	for _, rel := range []string{"lib/libR.dylib", "library/base/DESCRIPTION"} {
		path := filepath.Join(home, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestFindMacRHome(t *testing.T) {
	framework := filepath.Join(t.TempDir(), "R.framework", "Resources")
	selected := filepath.Join(t.TempDir(), "R 4.5")
	makeMacRHome(t, framework)
	makeMacRHome(t, selected)
	t.Setenv("PATH", t.TempDir())
	t.Setenv("R_HOME", "")
	defaults := []string{t.TempDir(), framework}
	check := func(want string) {
		t.Helper()
		home, err := findMacRHome(t.Context(), defaults)
		if err != nil || home != want {
			t.Fatalf("R home = %q, %v, want %q", home, err, want)
		}
	}
	check(framework)
	t.Setenv("R_HOME", selected)
	check(selected)
	t.Setenv("R_HOME", t.TempDir())
	if _, err := findMacRHome(t.Context(), defaults); err == nil || !strings.Contains(err.Error(), "libR.dylib") {
		t.Fatalf("invalid explicit R_HOME did not diagnose the missing library: %v", err)
	}
	t.Setenv("R_HOME", "")
	if _, err := findMacRHome(t.Context(), nil); err == nil || !strings.Contains(err.Error(), "R RHOME") {
		t.Fatalf("missing runtime did not suggest a recovery: %v", err)
	}
	if runtime.GOOS == "windows" {
		return
	}
	// A PATH launcher that selects a non-default R comes before the framework.
	bin := t.TempDir()
	t.Setenv("SELECTED_R_HOME", selected)
	t.Setenv("PATH", bin)
	if err := os.WriteFile(filepath.Join(bin, "R"), []byte("#!/bin/sh\n[ \"$1\" = RHOME ] && printf '%s\\n' \"$SELECTED_R_HOME\"\n"), 0755); err != nil {
		t.Fatal(err)
	}
	check(selected)
	if err := os.Mkdir(filepath.Join(selected, "bin"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(selected, "bin", "Rscript"), nil, 0755); err != nil {
		t.Fatal(err)
	}
	links := t.TempDir()
	if err := os.Symlink(filepath.Join(selected, "bin", "Rscript"), filepath.Join(links, "Rscript")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", links)
	check(selected)
}

func TestMacHomebrewPrefixIsNotRHome(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX launchers and symlinks")
	}
	prefix := filepath.Join(t.TempDir(), "Cellar", "r", "4.6.2")
	home := filepath.Join(prefix, "lib", "R")
	makeMacRHome(t, home)
	if err := os.Symlink(filepath.Join(home, "lib", "libR.dylib"), filepath.Join(prefix, "lib", "libR.dylib")); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(prefix, "bin")
	if err := os.MkdirAll(bin, 0755); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(t.TempDir(), "R.framework", "Resources")
	makeMacRHome(t, other)
	t.Setenv("R_HOME", "")
	t.Setenv("REAL_R_HOME", home)
	for _, name := range []string{"R", "Rscript"} {
		links := t.TempDir()
		t.Setenv("PATH", links)
		path := filepath.Join(bin, name)
		if err := os.WriteFile(path, []byte("#!/bin/sh\n[ \"$1\" = RHOME ] && echo \"$REAL_R_HOME\"\n"), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(path, filepath.Join(links, name)); err != nil {
			t.Fatal(err)
		}
		got, err := findMacRHome(t.Context(), []string{other})
		real, _ := filepath.EvalSymlinks(home)
		if err != nil || got != home && got != real {
			t.Fatalf("%s selected %q, %v, expected %q", name, got, err, home)
		}
	}
	// An explicit typo must not silently switch to a different installation.
	t.Setenv("R_HOME", prefix)
	if _, err := findMacRHome(t.Context(), []string{other}); err == nil || !strings.Contains(err.Error(), "library/base/DESCRIPTION") || !strings.Contains(err.Error(), "R RHOME") {
		t.Fatalf("incomplete R_HOME did not name the missing file: %v", err)
	}
}

func TestMacREnvironmentIsLocalToKernel(t *testing.T) {
	home := filepath.Join(t.TempDir(), "R framework")
	original := t.TempDir()
	t.Setenv("PATH", original)
	t.Setenv("R_HOME", "")
	t.Setenv("R_LIBS_USER", "private-library")
	cmd := exec.Command("ark")
	cmd.Env = macREnvironment(home)
	env := cmd.Environ()
	for _, want := range []string{"R_HOME=" + home, "PATH=" + filepath.Join(home, "bin") + string(os.PathListSeparator) + original, "R_LIBS_USER=private-library"} {
		if !slices.Contains(env, want) {
			t.Errorf("missing kernel setting %q", want)
		}
	}
	if os.Getenv("PATH") != original || os.Getenv("R_HOME") != "" {
		t.Fatal("changed the host process environment")
	}
}
