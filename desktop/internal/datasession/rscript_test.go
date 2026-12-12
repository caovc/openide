//go:build !windows

package datasession

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/caovc/openide/integrations"
)

func TestMacRscriptFallback(t *testing.T) {
	root := t.TempDir()
	install := func(name string, mode os.FileMode) string {
		t.Helper()
		home := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Join(home, "bin"), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, "bin", "Rscript"), []byte("#!/bin/sh\nexit 0\n"), mode); err != nil {
			t.Fatal(err)
		}
		return home
	}
	framework := install("R.framework/Resources", 0755)
	selected := install("Selected R 4.5", 0755)
	blocked := install("not-executable", 0644)
	defaults := []string{blocked, framework}
	minimal := t.TempDir()
	t.Setenv("R_HOME", "")
	t.Setenv("PATH", minimal)
	check := func(want string) {
		t.Helper()
		inherited := os.Getenv("PATH")
		spec, err := sessionCommand(t.Context(), &integrations.R, "darwin", defaults)
		exe, evalErr := filepath.EvalSymlinks(filepath.Join(want, "bin", "Rscript"))
		if err != nil || evalErr != nil || spec.Executable != exe || spec.Environment["R_HOME"] != want ||
			spec.Environment["PATH"] != filepath.Join(want, "bin")+":"+inherited {
			t.Fatalf("Rscript in %q: got %q, %v, err %v, path resolution %v", want, spec.Executable, spec.Environment, err, evalErr)
		}
		if os.Getenv("PATH") != inherited {
			t.Fatal("fallback changed the host PATH")
		}
	}
	check(framework)
	if os.Getenv("R_HOME") != "" {
		t.Fatal("framework discovery set R_HOME on the host")
	}
	t.Setenv("R_HOME", selected)
	check(selected)
	for _, invalid := range []string{"relative/R", blocked} {
		t.Setenv("R_HOME", invalid)
		if _, err := sessionCommand(t.Context(), &integrations.R, "darwin", defaults); !errors.Is(err, ErrUnavailable) {
			t.Fatalf("silently substituted the framework for R_HOME=%q, err %v", invalid, err)
		}
	}
	t.Setenv("R_HOME", selected)
	explicit := &integrations.Provider{Executable: filepath.Join(root, "missing", "Rscript")}
	for _, tc := range []struct {
		provider *integrations.Provider
		os       string
	}{{&integrations.R, "linux"}, {&integrations.SAS, "darwin"}, {explicit, "darwin"}} {
		if _, err := sessionCommand(t.Context(), tc.provider, tc.os, defaults); !errors.Is(err, ErrUnavailable) {
			t.Fatalf("fallback applied to %s on %s: %v", tc.provider.Executable, tc.os, err)
		}
	}
	// R_HOME must select the same R as Ark, even with a second copy on
	// PATH. An explicit command can still select a different launcher.
	t.Setenv("PATH", filepath.Join(framework, "bin"))
	check(selected)
	exe, err := filepath.EvalSymlinks(filepath.Join(framework, "bin", "Rscript"))
	if err != nil {
		t.Fatal(err)
	}
	for _, provider := range []*integrations.Provider{{Executable: exe}, &integrations.R} {
		if provider == &integrations.R {
			t.Setenv("R_HOME", "")
		}
		spec, err := sessionCommand(t.Context(), provider, "darwin", defaults)
		if err != nil || spec.Executable != exe || len(spec.Environment) != 0 {
			t.Fatalf("configured command was overridden: %q, %v, %v", spec.Executable, spec.Environment, err)
		}
	}
}
