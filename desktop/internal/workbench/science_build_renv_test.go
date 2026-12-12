package workbench

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/buildprocess"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
)

func TestScienceBuildRenvBoundaries(t *testing.T) {
	root, cache := t.TempDir(), t.TempDir()
	local := filepath.Join(root, "renv", "library", "R-4.5")
	normal := filepath.Join(cache, "library", "package-abcdef00", "R-4.5")
	foreign := filepath.Join(cache, "library", "different", "R-4.5")
	for _, path := range []string{local, normal, foreign} {
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{local, normal} {
		if _, err := checkedRBuildLibrary(root, path, normal, cache); err != nil {
			t.Fatal(err)
		}
	}
	bad := []string{foreign, normal + "\nmore", local + string(os.PathListSeparator) + foreign, t.TempDir(), filepath.Join(local, "absent")}
	if runtime.GOOS != "windows" {
		link := filepath.Join(local, "link")
		if err := os.Symlink(foreign, link); err != nil {
			t.Fatal(err)
		}
		bad = append(bad, link)
	}
	for _, path := range bad {
		if _, err := checkedRBuildLibrary(root, path, normal, cache); !errors.Is(err, errRBuildRenv) {
			t.Fatalf("accepted unsafe library %q: %v", path, err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "renv", "profile"), []byte("private\n"), 0600); err != nil {
		t.Fatal(err)
	}
	req := scienceBuildRequest{root: root, allowed: func() bool {
		t.Fatal("probed the default library despite a nondefault renv/profile")
		return false
	}}
	if _, err := req.environment(t.Context()); !errors.Is(err, errRBuildRenv) {
		t.Fatalf("ignored a custom renv/profile: %v", err)
	}
}

func TestScienceBuildRenvExistingLibrary(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 uses a local installation of R and renv")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	script, err := datasession.DiscoverExecutable(ctx, &integrations.R)
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(t.TempDir(), "test package")
	req := scienceBuildRequest{launcher: script, root: root, pkg: scienceBuildFixture(t, root), task: rBuildSource, outputBase: t.TempDir()}
	cache := t.TempDir()
	t.Setenv("R_USER_CACHE_DIR", cache)
	t.Setenv("R_LIBS", filepath.Join(cache, "foreign")+string(os.PathListSeparator)+root)
	if err := os.MkdirAll(filepath.Join(root, "renv"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{".Rprofile", "renv/activate.R"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("stop('must not source this script')\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	// Discover the platform-specific suffix with the installed renv. Only
	// create the empty fixture library if it lies within our temporary cache.
	var output strings.Builder
	process, err := buildprocess.Start(ctx, buildprocess.Spec{Executable: script, WorkingDirectory: cache,
		Arguments:   []string{"--vanilla", "-e", "if (!requireNamespace('renv', quietly = TRUE)) quit(status = 42L); cat(renv::paths$library(project = commandArgs(TRUE)[[1L]]))", root},
		Environment: map[string]string{"R_LIBS": ""},
	}, func(stream buildprocess.Stream, text string) {
		if stream == buildprocess.Stdout && output.Len() < 32768 {
			output.WriteString(text)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := process.Wait(); err != nil {
		var exit interface{ ExitCode() int }
		if errors.As(err, &exit) && exit.ExitCode() == 42 {
			t.Skip("the renv package is not installed")
		}
		t.Fatal(err)
	}
	lib := filepath.Clean(output.String())
	if !rBuildInside(cache, lib) {
		t.Fatalf("renv did not use the test cache: %q", lib)
	}
	if _, err := req.environment(ctx); !errors.Is(err, errRBuildRenv) {
		t.Fatalf("missing library was not rejected: %v", err)
	}
	if err := os.MkdirAll(lib, 0700); err != nil {
		t.Fatal(err)
	}
	resolved, err := filepath.EvalSymlinks(lib)
	if err != nil {
		t.Fatal(err)
	}
	_, err = req.run(ctx, func(spec buildprocess.Spec) error {
		if spec.Environment["R_LIBS"] != resolved {
			t.Fatalf("unexpected library %q", spec.Environment["R_LIBS"])
		}
		// Without --vanilla even this direct launch must not read .Rprofile.
		verify, err := buildprocess.Start(ctx, buildprocess.Spec{Executable: script, WorkingDirectory: root, Environment: spec.Environment,
			Arguments: []string{"-e", "stopifnot(identical(normalizePath(.libPaths()[[1L]]), normalizePath(Sys.getenv('R_LIBS'))))"},
		}, func(buildprocess.Stream, string) {})
		if err != nil {
			return err
		}
		if err = verify.Wait(); err != nil {
			return err
		}
		cmd, err := buildprocess.Start(ctx, spec, func(buildprocess.Stream, string) {})
		if err != nil {
			return err
		}
		return cmd.Wait()
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("RENV_PATHS_LIBRARY", t.TempDir())
	if _, err := req.environment(ctx); !errors.Is(err, errRBuildRenv) {
		t.Fatalf("unexpected external library accepted: %v", err)
	}
}
