package datasession

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/integrations"
)

func TestSessionExecutableSelection(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	p := &integrations.Provider{Executable: exe}
	want, err := filepath.EvalSymlinks(exe)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := DiscoverExecutable(t.Context(), p); err != nil || got != want {
		t.Fatalf("automatic discovery: %q, %v, want %q", got, err, want)
	}
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := DiscoverExecutable(cancelled, p); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled discovery: %v", err)
	}
	t.Setenv("R_HOME", t.TempDir())
	for _, provider := range []*integrations.Provider{&integrations.R, &integrations.SAS} {
		original := provider.Executable
		c := NewWithExecutable(t.Context(), provider, t.TempDir(), exe)
		t.Cleanup(c.Close)
		spec, err := c.command()
		if err != nil || spec.Executable != exe || len(spec.Environment) != 0 || c.provider != provider || provider.Executable != original {
			t.Fatalf("explicit launcher changed discovery or provider identity: %+v, %v", spec, err)
		}
	}
}

func TestSessionInvalidExecutableNeverFallsBack(t *testing.T) {
	// Supply a working default. The selected path is deleted after the
	// client is constructed to verify that launch checks it again.
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	provider := &integrations.Provider{Executable: exe, Arguments: []string{"-test.run=^$"}}
	dir := t.TempDir()
	selected := filepath.Join(dir, "selected.exe")
	if err := os.WriteFile(selected, nil, 0700); err != nil {
		t.Fatal(err)
	}
	c := NewWithExecutable(t.Context(), provider, dir, selected)
	t.Cleanup(c.Close)
	if err := os.Remove(selected); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	_, err = c.Do(ctx, Request{Op: "start"})
	if !errors.Is(err, ErrUnavailable) || !errors.Is(err, os.ErrNotExist) || c.process != nil || c.dir != "" {
		t.Fatalf("invalid launcher fell back to a different runtime: %v", err)
	}
	if strings.Contains(err.Error(), dir) || strings.Contains(err.Error(), filepath.Base(selected)) {
		t.Fatal("session diagnosis exposed a user-selected file path")
	}
	if err := c.Wait(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestSessionConfiguredRscript(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 runs the selected Rscript interpreter")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	launcher, err := DiscoverExecutable(ctx, &integrations.R)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		// A marker set by the wrapper distinguishes the configured launcher
		// from the valid Rscript already on PATH.
		t.Setenv("OPENIDE_TEST_RSCRIPT", launcher)
		t.Setenv("OPENIDE_SELECTED_R", "")
		launcher = filepath.Join(t.TempDir(), "selected Rscript")
		const wrapper = "#!/bin/sh\nexport OPENIDE_SELECTED_R=yes\nexec \"$OPENIDE_TEST_RSCRIPT\" \"$@\"\n"
		if err := os.WriteFile(launcher, []byte(wrapper), 0700); err != nil {
			t.Fatal(err)
		}
	}
	c := NewWithExecutable(ctx, &integrations.R, t.TempDir(), launcher)
	t.Cleanup(func() {
		closing, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		if err := c.Wait(closing); err != nil {
			t.Error(err)
		}
	})
	req := Request{Op: "execute", Code: `demo <- iris; cat("selected=", Sys.getenv("OPENIDE_SELECTED_R"), "\n", sep="")`}
	c.PrepareInterrupt(&req)
	r, err := c.Do(ctx, req)
	if err != nil || !r.OK || runtime.GOOS != "windows" && !strings.Contains(r.Output, "selected=yes") {
		t.Fatalf("selected launcher did not run: %v %s %s", err, r.Error, r.Output)
	}
	r, err = c.Do(ctx, Request{Op: "execute", Code: "print(nrow(demo))"})
	if err != nil || !r.OK || !strings.Contains(r.Output, "[1] 150") {
		t.Fatalf("lost session state: %v %s %s", err, r.Error, r.Output)
	}
}
