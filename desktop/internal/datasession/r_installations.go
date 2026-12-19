package datasession

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/caovc/openide/desktop/internal/loginenv"
	"github.com/caovc/openide/desktop/internal/scienceprefs"
	"github.com/caovc/openide/integrations"
	"github.com/caovc/openide/integrations/r/rhome"
)

// RInstallation is a local choice for a new Ark session. A shim may have no
// adjacent base package. Only the explicit launch may ask it where R lives.
type RInstallation struct {
	Launcher, BasePackage string
}

const (
	maxRInstallations  = 16
	maxRVersionFolders = 64
	maxRPathFolders    = 256
)

func rLauncherName() string {
	launcher := integrations.R.Executable
	if runtime.GOOS == "windows" {
		launcher += ".exe"
	}
	return launcher
}

func configuredRHome() string {
	for _, item := range loginenv.Environ() {
		key, value, _ := strings.Cut(item, "=")
		if key == "R_HOME" || runtime.GOOS == "windows" && strings.EqualFold(key, "R_HOME") {
			return value
		}
	}
	return ""
}

// DiscoverRProcessLauncher mirrors Ark's preference for an explicit R_HOME
// over PATH when an external build or render has no selected Rscript.
// Never use a launcher path returned by the running project.
func DiscoverRProcessLauncher(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	home := configuredRHome()
	if home == "" {
		return DiscoverExecutable(ctx, &integrations.R)
	}
	if !arkHomeExists(home) {
		return "", ErrUnavailable
	}
	launcher := filepath.Join(home, "bin", rLauncherName())
	if err := scienceprefs.ValidateExecutable(launcher); err != nil {
		return "", launcherFailure(err)
	}
	return launcher, nil
}

// DiscoverRInstallations performs filesystem checks only. Unlike startup,
// opening a menu must never execute a PATH entry, including one supplied by
// a project. Ignore relative entries rather than consulting the working tree.
func DiscoverRInstallations(ctx context.Context, selected []string) ([]RInstallation, error) {
	launcher := rLauncherName()
	paths := slices.Clone(selected)
	addHome := func(home string) {
		if filepath.IsAbs(home) {
			paths = append(paths, filepath.Join(home, "bin", launcher))
		}
	}
	addHome(configuredRHome())
	bins := filepath.SplitList(os.Getenv("PATH"))
	for _, bin := range bins[:min(len(bins), maxRPathFolders)] {
		if filepath.IsAbs(bin) {
			paths = append(paths, filepath.Join(bin, launcher))
		}
	}

	var versions, suffix string
	switch runtime.GOOS {
	case "darwin":
		for _, home := range rhome.MacDefaults() {
			addHome(home)
		}
		versions, suffix = "/Library/Frameworks/R.framework/Versions", "Resources"
	case "windows":
		versions = filepath.Join(os.Getenv("ProgramFiles"), "R")
	case "linux":
		versions = "/opt/R"
	}
	var folderErr error
	if filepath.IsAbs(versions) && ctx.Err() == nil {
		var names []string
		names, folderErr = rVersionFolders(versions)
		for _, name := range names {
			addHome(filepath.Join(versions, name, suffix))
		}
	}
	result, err := installedRLaunchers(ctx, paths)
	return result, errors.Join(folderErr, err)
}

func rVersionFolders(root string) ([]string, error) {
	dir, err := os.Open(root)
	// log-exempt: 预期的缺失：没有在系统的并存版本目录安装 R。
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	names, err := dir.Readdirnames(maxRVersionFolders)
	// log-exempt: 预期的缺失：版本目录为空。
	if errors.Is(err, io.EOF) {
		return nil, nil
	}
	slices.Sort(names)
	return names, err
}

func installedRLaunchers(ctx context.Context, candidates []string) ([]RInstallation, error) {
	var found []RInstallation
	var firstErr error
	seen := make(map[string]bool)
	for _, path := range candidates {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !filepath.IsAbs(path) || strings.ContainsAny(path, "\x00\r\n") {
			continue
		}
		real, err := filepath.EvalSymlinks(path)
		// log-exempt: 预期的缺失：PATH 中的大多数目录不包含 Rscript。
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err == nil {
			err = scienceprefs.ValidateExecutable(real)
		}
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		bin := filepath.Dir(real)
		if runtime.GOOS == "windows" && strings.EqualFold(filepath.Base(bin), "x64") {
			bin = filepath.Dir(bin)
		}
		var base string
		key := real
		if strings.EqualFold(filepath.Base(bin), "bin") {
			root := filepath.Dir(bin)
			// Debian and Homebrew may expose prefix/bin/Rscript as well as
			// an executable inside the actual prefix/lib/R installation.
			for _, home := range []string{root, filepath.Join(root, "lib", "R")} {
				if arkHomeExists(home) {
					base = filepath.Join(home, "library", "base")
					key = base
					break
				}
			}
		}
		if runtime.GOOS == "windows" {
			key = strings.ToLower(key)
		}
		if !seen[key] {
			seen[key] = true
			found = append(found, RInstallation{Launcher: path, BasePackage: base})
			if len(found) == maxRInstallations {
				break
			}
		}
	}
	return found, firstErr
}
