package workbench

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/buildprocess"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/processledger"
)

var errRBuildRenv = errors.New("unavailable or unsafe renv project library")

// Resolve paths only, with the selected interpreter. Never source the
// project's activation script (it may bootstrap renv), restore or load.
// Package projects normally live under tools::R_user_dir(), keyed by a
// hash of their absolute path. Ask renv for that default independently
// of overrides, instead of guessing the platform or version suffix.
const rBuildRenvQuery = "p <- commandArgs(TRUE)[[1L]]; " +
	"if (!requireNamespace('renv', quietly = TRUE)) quit(status = 1L); " +
	"lib <- renv::paths$library(project = p); " +
	"Sys.unsetenv(grep('^RENV_PATHS_|^RENV_PROFILE$', names(Sys.getenv()), value = TRUE)); " +
	"writeLines(enc2utf8(c(lib, renv::paths$library(project = p), tools::R_user_dir('renv', 'cache'))), useBytes = TRUE)"

func rBuildSinglePath(path string) bool {
	return utf8.ValidString(path) && filepath.IsAbs(path) && safeRLibraryPath(path) &&
		!strings.ContainsRune(path, os.PathListSeparator)
}

// Accept only the project's own library or its exact default cache
// directory. Symlinks within a library (individual installed packages)
// are normal for renv. The library itself must not redirect elsewhere.
func checkedRBuildLibrary(root, lib, defaultLib, userCache string) (string, error) {
	if !rBuildSinglePath(lib) {
		return "", errRBuildRenv
	}
	lib = filepath.Clean(lib)
	anchor := root
	if !rBuildInside(filepath.Join(root, "renv", "library"), lib) {
		if lib != filepath.Clean(defaultLib) || !rBuildSinglePath(userCache) || !rBuildInside(filepath.Join(userCache, "library"), lib) {
			return "", errRBuildRenv
		}
		anchor = userCache
	}
	rel, err := filepath.Rel(anchor, lib)
	if err != nil || !filepath.IsLocal(rel) {
		return "", errRBuildRenv
	}
	parent, err := filepath.EvalSymlinks(anchor)
	if err != nil {
		return "", errRBuildRenv
	}
	resolved, err := filepath.EvalSymlinks(lib)
	if err != nil || !rBuildSinglePath(resolved) || resolved != filepath.Join(parent, rel) {
		return "", errRBuildRenv
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.IsDir() {
		return "", errRBuildRenv
	}
	return resolved, nil
}

func (b scienceBuildRequest) interpreterEnvironment(ctx context.Context) (map[string]string, error) {
	if ctx.Err() != nil || b.allowed != nil && !b.allowed() {
		return nil, context.Canceled
	}
	env, err := datasession.RProcessEnvironment(ctx, b.launcher)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, errRBuildLauncher
	}
	return env, nil
}

func (b scienceBuildRequest) environment(ctx context.Context) (map[string]string, error) {
	marked := false
	for _, name := range []string{"renv.lock", "renv/activate.R", "renv/settings.json", "renv/library", "renv/profile"} {
		if _, err := os.Lstat(filepath.Join(b.root, name)); err == nil {
			marked = true
			break
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, errRBuildRenv
		}
	}
	if !marked {
		return b.interpreterEnvironment(ctx)
	}
	// renv::paths$library() alone ignores a profile selected on disk.
	// A custom profile needs activation to reproduce its configuration.
	// Don't silently build against the default library in that case.
	profile := filepath.Join(b.root, "renv", "profile")
	if info, err := os.Lstat(profile); err == nil {
		if !info.Mode().IsRegular() || info.Size() > 128 {
			return nil, errRBuildRenv
		}
		data, err := os.ReadFile(profile)
		if name := strings.TrimRight(string(data), "\r\n"); err != nil || name != "" && name != "default" {
			return nil, errRBuildRenv
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, errRBuildRenv
	}
	root, err := filepath.EvalSymlinks(b.root)
	if err != nil || !rBuildSinglePath(root) {
		return nil, errRBuildRenv
	}
	tmp, err := os.MkdirTemp("", "openide-renv-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	env, err := b.interpreterEnvironment(ctx)
	if err != nil {
		return nil, err
	}
	env["R_LIBS"], env["R_PROFILE_USER"], env["R_ENVIRON_USER"] = "", os.DevNull, os.DevNull
	env["RENV_CONFIG_AUTOLOADER_ENABLED"], env["RENV_CONFIG_AUTO_SNAPSHOT"] = "FALSE", "FALSE"
	probe, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if ctx.Err() != nil || b.allowed != nil && !b.allowed() {
		return nil, context.Canceled
	}
	var result strings.Builder
	const maxResponse = 32 << 10
	proc, err := buildprocess.Start(probe, buildprocess.Spec{
		Kind: processledger.KindBuild, Executable: b.launcher, WorkingDirectory: tmp,
		Arguments: []string{"--vanilla", "-e", rBuildRenvQuery, root}, Environment: env,
	}, func(stream buildprocess.Stream, chunk string) {
		if stream == buildprocess.Stdout && result.Len() <= maxResponse {
			result.WriteString(chunk)
		}
	})
	if err != nil {
		return nil, errRBuildRenv
	}
	err = proc.Wait()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil || result.Len() > maxResponse {
		return nil, errRBuildRenv
	}
	lines := strings.Split(strings.TrimSuffix(strings.ReplaceAll(result.String(), "\r\n", "\n"), "\n"), "\n")
	if len(lines) != 3 {
		return nil, errRBuildRenv
	}
	lib, err := checkedRBuildLibrary(root, lines[0], lines[1], lines[2])
	if err != nil {
		return nil, err
	}
	env["R_LIBS"] = lib
	return env, nil
}
