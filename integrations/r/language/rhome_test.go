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

func TestFindMacRHome(t *testing.T) {
	framework := filepath.Join(t.TempDir(), "R.framework", "Resources")
	selected := filepath.Join(t.TempDir(), "R 4.5")
	for _, home := range []string{framework, selected} {
		if err := os.MkdirAll(filepath.Join(home, "lib"), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, "lib", "libR.dylib"), nil, 0644); err != nil {
			t.Fatal(err)
		}
	}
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
