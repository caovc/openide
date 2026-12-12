package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Finder may give a GUI application only the system PATH. CRAN's current
// framework and the Homebrew opt links follow upgrades without version scans.
var macRHomes = []string{
	"/Library/Frameworks/R.framework/Resources",
	"/Library/Frameworks/R.framework/Versions/Current/Resources",
	"/opt/homebrew/opt/r/lib/R",
	"/usr/local/opt/r/lib/R",
}

func hasMacRLibrary(home string) bool {
	if !filepath.IsAbs(home) {
		return false
	}
	lib, err := os.Stat(filepath.Join(home, "lib", "libR.dylib"))
	return err == nil && lib.Mode().IsRegular()
}

// Honor a selected installation before trying the system defaults. Never
// silently switch a user's explicit R_HOME to a different version of R.
func findMacRHome(ctx context.Context, defaults []string) (string, error) {
	if home := os.Getenv("R_HOME"); home != "" {
		if !hasMacRLibrary(home) {
			return "", errors.New("R_HOME must point to an absolute R installation containing lib/libR.dylib. Check the output of R RHOME")
		}
		return home, nil
	}
	for _, name := range []string{"R", "Rscript"} {
		path, err := exec.LookPath(name)
		if err != nil || !filepath.IsAbs(path) {
			continue
		}
		if resolved, err := filepath.EvalSymlinks(path); err == nil {
			if home := filepath.Dir(filepath.Dir(resolved)); hasMacRLibrary(home) {
				return home, nil
			}
		}
		// A version manager can expose a launcher instead of a symlink.
		// RHOME is a launcher query and does not run an R session.
		if name == "R" {
			probe, cancel := context.WithTimeout(ctx, 3*time.Second)
			cmd := exec.CommandContext(probe, path, "RHOME")
			cmd.WaitDelay = 500 * time.Millisecond
			value, err := cmd.Output()
			cancel()
			if err == nil {
				if home := strings.TrimSpace(string(value)); hasMacRLibrary(home) {
					return home, nil
				}
			}
		}
	}
	for _, home := range defaults {
		if hasMacRLibrary(home) {
			return home, nil
		}
	}
	return "", errors.New("R shared library not found. Install R 4.2 or newer for this Mac or set R_HOME to the directory reported by R RHOME")
}

func macREnvironment(home string) []string {
	path := filepath.Join(home, "bin")
	if inherited := os.Getenv("PATH"); inherited != "" {
		path += string(os.PathListSeparator) + inherited
	}
	return append(os.Environ(), "R_HOME="+home, "PATH="+path)
}
