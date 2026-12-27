package datasession

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/buildprocess"
	"github.com/caovc/openide/desktop/internal/loginenv"
	"github.com/caovc/openide/desktop/internal/scienceprefs"
	"github.com/caovc/openide/integrations"
	"github.com/caovc/openide/integrations/r/rhome"
)

var arkRVersion = regexp.MustCompile(`^[0-9]+(\.[0-9]+)+$`)

type arkSession struct {
	setup             *jsonLitePlan
	resolve           func(context.Context) (string, error)
	ready             atomic.Bool
	launcher, version string
	adapter           os.FileInfo
	debugFault        atomic.Bool
	debugging         bool // guarded by Client.mu, owns the pipes between commands
}

// NewWithArk resolves a verified adapter on the first request's worker.
// executable selects the R installation, never a replacement for the adapter.
func NewWithArk(parent context.Context, root, executable string, resolve func(context.Context) (string, error)) *Client {
	c := NewWithExecutable(parent, &integrations.R, root, executable)
	c.ark = &arkSession{resolve: resolve}
	return c
}

// ArkDirectory returns the private directory for attaching an LSP transport.
// The ready flag publishes the immutable path after the startup response,
// without waiting on an evaluation holding mu. It expires with ArtifactContext.
func (c *Client) ArkDirectory() string {
	if c.ark == nil || !c.ark.ready.Load() || c.ctx.Err() != nil {
		return ""
	}
	return c.dir
}

// ArkInstallation is published by the same handshake as ArkDirectory. The
// adapter can select R without a configured launcher. Never feed a path sent
// by a kernel back into executable discovery or process creation.
func (c *Client) ArkInstallation() (launcher, version string) {
	if c.ark == nil || !c.ark.ready.Load() || c.ctx.Err() != nil {
		return "", ""
	}
	return c.ark.launcher, c.ark.version
}

func (c *Client) sessionDirectory() (string, error) {
	base := ""
	if c.ark != nil {
		// macOS temp roots may contain symlinks. Resolve the parent before
		// creating this session's private directory, never a child it owns.
		path, err := filepath.Abs(os.TempDir())
		if err != nil {
			return "", err
		}
		base, err = filepath.EvalSymlinks(path)
		if err != nil {
			return "", err
		}
	}
	return os.MkdirTemp(base, "openide-session-")
}

func (c *Client) arkCommand() (buildprocess.Spec, error) {
	if c.ark.resolve == nil {
		return buildprocess.Spec{}, ErrUnavailable
	}
	path, err := c.ark.resolve(c.ctx)
	if err != nil {
		return buildprocess.Spec{}, err
	}
	if err := c.ctx.Err(); err != nil {
		return buildprocess.Spec{}, err
	}
	if !filepath.IsAbs(path) {
		return buildprocess.Spec{}, ErrUnavailable
	}
	if err := scienceprefs.ValidateExecutable(path); err != nil {
		return buildprocess.Spec{}, launcherFailure(err)
	}
	env, err := RProcessEnvironment(c.ctx, c.executable)
	if err != nil {
		return buildprocess.Spec{}, err
	}
	env["OPENIDE_ARK_ATTACH"] = ""
	return buildprocess.Spec{Executable: path, Environment: env}, nil
}

// RProcessEnvironment returns child-only overrides for Ark and external
// tools using the same selected Rscript. A version-manager shim may need
// a bounded probe, so call this on a worker after checking project trust.
// An empty launcher leaves discovery to the adapter.
func RProcessEnvironment(ctx context.Context, launcher string) (map[string]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	env := make(map[string]string)
	if launcher == "" {
		return env, nil
	}
	home, err := selectedArkHome(ctx, launcher)
	if err != nil {
		return nil, err
	}
	env["R_HOME"], env["RHOME"] = home, home
	env["PATH"] = rhome.BinPath(home, os.Getenv("PATH"))
	arkLibraryPaths(env, home, loginenv.Environ())
	return env, nil
}

// A desktop launched from R can inherit that installation's shared libraries
// and site packages. Keep custom paths in order, replacing only entries that
// point to the previous installation's own directories, in this child only.
func arkLibraryPaths(extra map[string]string, home string, inherited []string) {
	var oldHome string
	for _, entry := range inherited {
		key, value, _ := strings.Cut(entry, "=")
		if key == "R_HOME" || key == "RHOME" && oldHome == "" {
			oldHome = value
		}
	}
	if !filepath.IsAbs(oldHome) || sameArkDirectory(oldHome, home) {
		return
	}
	for _, entry := range inherited {
		key, value, _ := strings.Cut(entry, "=")
		var dir string
		switch key {
		case "R_LIBS_SITE":
			dir = "site-library"
		case "LD_LIBRARY_PATH", "DYLD_LIBRARY_PATH", "DYLD_FALLBACK_LIBRARY_PATH":
			dir = "lib"
		default:
			continue
		}
		old, chosen := filepath.Join(oldHome, dir), filepath.Join(home, dir)
		paths := filepath.SplitList(value)
		kept := paths[:0]
		changed, included := false, false
		for _, path := range paths {
			if sameArkDirectory(path, old) {
				path, changed = chosen, true
			}
			if sameArkDirectory(path, chosen) {
				if included {
					continue
				}
				included = true
			}
			kept = append(kept, path)
		}
		if changed {
			extra[key] = strings.Join(kept, string(os.PathListSeparator))
		}
	}
}

// The launcher and the inherited search paths may use different aliases
// for the same installation. Never resolve a relative entry against the IDE.
func sameArkDirectory(path, target string) bool {
	if !filepath.IsAbs(path) {
		return false
	}
	if filepath.Clean(path) == target {
		return true
	}
	a, err := os.Stat(path)
	if err != nil || !a.IsDir() {
		return false
	}
	b, err := os.Stat(target)
	return err == nil && os.SameFile(a, b)
}

func arkHomeExists(home string) bool {
	if !filepath.IsAbs(home) || !utf8.ValidString(home) || strings.ContainsAny(home, "\x00\r\n") {
		return false
	}
	info, err := os.Stat(filepath.Join(home, "library", "base", "DESCRIPTION"))
	return err == nil && info.Mode().IsRegular()
}

// Prefer the selected installation's own bin/Rscript, including framework
// links and Windows bin/x64. A version-manager shim can point elsewhere.
// Never substitute PATH, a stale R_HOME or the outer Homebrew Cellar prefix.
func selectedArkHome(ctx context.Context, executable string) (string, error) {
	if err := scienceprefs.ValidateExecutable(executable); err != nil {
		return "", launcherFailure(err)
	}
	path, err := filepath.EvalSymlinks(executable)
	if err != nil {
		return "", launcherFailure(err)
	}
	dir := filepath.Dir(path)
	if runtime.GOOS == "windows" && strings.EqualFold(filepath.Base(dir), "x64") {
		dir = filepath.Dir(dir)
	}
	if strings.EqualFold(filepath.Base(dir), "bin") {
		if home := filepath.Dir(dir); arkHomeExists(home) {
			return home, nil
		}
	}
	// Only nonstandard launchers need a bounded probe. Run no project code,
	// startup profiles or default packages. Rscript interprets even an empty
	// RHOME as an override, so remove it rather than assigning an empty value.
	probe, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(probe, executable, "--vanilla", "--default-packages=NULL", "-e", "cat(enc2utf8(R.home()))")
	cmd.Dir = filepath.Dir(executable)
	cmd.Env = slices.DeleteFunc(loginenv.Environ(), func(entry string) bool {
		key, _, _ := strings.Cut(entry, "=")
		return strings.EqualFold(key, "R_HOME") || strings.EqualFold(key, "RHOME") || strings.EqualFold(key, "R_ARCH")
	})
	cmd.WaitDelay = 500 * time.Millisecond
	var output arkProbeOutput
	cmd.Stdout = &output
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", ErrUnavailable
	}
	home := strings.TrimRight(output.String(), "\r\n")
	if !arkHomeExists(home) {
		return "", ErrUnavailable
	}
	return home, nil
}

type arkProbeOutput struct{ strings.Builder }

func (b *arkProbeOutput) Write(p []byte) (int, error) {
	if b.Len()+len(p) > 16<<10 {
		return 0, io.ErrShortWrite
	}
	return b.Builder.Write(p)
}
