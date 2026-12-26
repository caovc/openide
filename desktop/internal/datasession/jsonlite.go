package datasession

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/installedpackage"
	"github.com/caovc/openide/desktop/internal/scienceprefs"
)

// JSONLiteTarget comes from an Ark kernel that could not load jsonlite.
// Keep the identity private. Only the user-facing workbench can confirm
// a retry. Neither the session request protocol nor ACP accepts a target.
type JSONLiteTarget struct {
	home, version, library string
	root, launcher         string
}

func (t JSONLiteTarget) Version() string  { return t.version }
func (t JSONLiteTarget) Library() string  { return t.library }
func (t JSONLiteTarget) Launcher() string { return t.launcher }

var errJSONLiteSetup = errors.New("R package setup unavailable")

func readJSONLiteTarget(dir, root, launcher string) *JSONLiteTarget {
	const limit = 16 << 10
	path := filepath.Join(dir, "jsonlite.target")
	if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(data) > limit || !utf8.Valid(data) {
		return nil
	}
	lines := strings.Split(strings.TrimSuffix(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n"), "\n")
	if len(lines) != 3 {
		return nil
	}
	t := &JSONLiteTarget{lines[0], lines[1], lines[2], root, launcher}
	if !t.safe() {
		return nil
	}
	return t
}

// Restrict automatic setup to a personal library. A custom library on a
// different volume, a project-local renv tree or an existing broken install
// still gets the normal manual instructions. Check again immediately before
// handing a private plan to the installer.
func (t JSONLiteTarget) safe() bool {
	if len(t.version) > 64 || !arkRVersion.MatchString(t.version) {
		return false
	}
	for _, s := range []string{t.home, t.library} {
		if !filepath.IsAbs(s) || strings.IndexFunc(s, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) >= 0 {
			return false
		}
		for _, part := range strings.Split(filepath.ToSlash(s), "/") {
			if part == ".." || part == "." {
				return false
			}
		}
	}
	user, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(user) || filepath.Dir(user) == user {
		return false
	}
	rel, err := filepath.Rel(user, t.library)
	if err != nil || !filepath.IsLocal(rel) || rel == "." {
		return false
	}
	user, err = filepath.EvalSymlinks(user)
	if err != nil {
		return false
	}
	lib := filepath.Join(user, rel)
	installation, err := installedpackage.Root()
	if err != nil {
		return false
	}
	for _, dir := range []string{installation, t.home, t.root} {
		real, err := filepath.EvalSymlinks(dir)
		if err != nil || !filepath.IsAbs(real) {
			return false
		}
		if rest, err := filepath.Rel(strings.ToLower(real), strings.ToLower(lib)); err == nil && filepath.IsLocal(rest) {
			return false
		}
	}
	for path := lib; path != user; path = filepath.Dir(path) {
		info, err := os.Lstat(path)
		if !os.IsNotExist(err) && (err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0) {
			return false
		}
	}
	_, err = os.Lstat(filepath.Join(lib, "jsonlite"))
	return os.IsNotExist(err)
}

type jsonLitePlan struct {
	target JSONLiteTarget
	mirror string
}

func (plan *jsonLitePlan) write(dir string) error {
	t := plan.target
	mirrors, err := (scienceprefs.Preferences{CRANMirror: plan.mirror}).Repositories()
	if err != nil || len(mirrors) != 1 || mirrors[0] != plan.mirror || !t.safe() {
		return errJSONLiteSetup
	}
	lines := []string{t.home, t.version, t.library, plan.mirror, ""}
	return os.WriteFile(filepath.Join(dir, "jsonlite.plan"), []byte(strings.Join(lines, "\n")), 0600)
}

// Install uses a disposable Ark kernel. Do not attach language services or
// replay the request that exposed the missing dependency.
func (t JSONLiteTarget) Install(ctx context.Context, mirror string, resolve func(context.Context) (string, error)) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	c := NewWithArk(ctx, t.root, t.launcher, resolve)
	c.ark.setup = &jsonLitePlan{t, mirror}
	reply, err := c.Do(ctx, Request{Op: "start"})
	shutdown, stop := context.WithTimeout(context.Background(), 10*time.Second)
	defer stop()
	if waitErr := c.Wait(shutdown); waitErr != nil {
		return waitErr
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil || !reply.OK {
		return errJSONLiteSetup
	}
	return nil
}
