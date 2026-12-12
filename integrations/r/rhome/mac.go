// Package rhome locates native R installations for the console and Ark.
package rhome

import (
	"context"
	"iter"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// MacDefaults follows CRAN's current framework and Homebrew's opt links
// even when Finder supplies only the system PATH.
func MacDefaults() []string {
	return []string{
		"/Library/Frameworks/R.framework/Resources",
		"/Library/Frameworks/R.framework/Versions/Current/Resources",
		"/opt/homebrew/opt/r/lib/R",
		"/usr/local/opt/r/lib/R",
	}
}

// MacHomes offers absolute candidates in preference order. The console needs
// an executable while Ark needs a shared library. Stop as soon as the caller
// finds its component, avoiding a probe when the launcher is a symlink.
func MacHomes(ctx context.Context, configured string, defaults []string) iter.Seq[string] {
	return func(yield func(string) bool) {
		if configured != "" {
			// Never silently substitute another version for an explicit R_HOME.
			if filepath.IsAbs(configured) {
				yield(configured)
			}
			return
		}
		for _, name := range []string{"R", "Rscript"} {
			path, err := exec.LookPath(name)
			if err != nil || !filepath.IsAbs(path) {
				continue
			}
			var prefix string
			if resolved, err := filepath.EvalSymlinks(path); err == nil {
				prefix = filepath.Dir(filepath.Dir(resolved))
				if !yield(prefix) {
					return
				}
			}
			if name == "R" {
				// Version managers can supply a launcher instead of a link.
				// RHOME asks the launcher without opening an R session.
				probe, cancel := context.WithTimeout(ctx, 3*time.Second)
				cmd := exec.CommandContext(probe, path, "RHOME")
				cmd.WaitDelay = 500 * time.Millisecond
				value, err := cmd.Output()
				cancel()
				if home := strings.TrimSpace(string(value)); err == nil && filepath.IsAbs(home) && home != prefix && !yield(home) {
					return
				}
			}
			// Homebrew exposes PREFIX/bin/{R,Rscript} and PREFIX/lib/libR.dylib
			// even though the runtime lives under PREFIX/lib/R. Rscript alone
			// cannot answer RHOME, and the launcher may be unavailable.
			if prefix != "" && !yield(filepath.Join(prefix, "lib", "R")) {
				return
			}
		}
		for _, home := range defaults {
			if filepath.IsAbs(home) && !yield(home) {
				return
			}
		}
	}
}

// BinPath keeps tools run by the child on the same R installation.
func BinPath(home, inherited string) string {
	bin := filepath.Join(home, "bin")
	if inherited == "" {
		return bin
	}
	return bin + string(os.PathListSeparator) + inherited
}
