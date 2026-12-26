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

	"github.com/caovc/openide/desktop/internal/documentio"
	"github.com/caovc/openide/desktop/internal/installedpackage"
	"github.com/caovc/openide/desktop/internal/scienceprefs"
)

// JSONLiteTarget comes from an Ark kernel that could not load jsonlite.
// Keep the identity private. Only the user-facing workbench can confirm
// a retry. Neither the session request protocol nor ACP accepts a target.
type JSONLiteTarget struct {
	home, version, library      string
	root, launcher, destination string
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
	t := &JSONLiteTarget{home: lines[0], version: lines[1], library: lines[2], root: root, launcher: launcher}
	_, t.destination = t.paths()
	if !t.safe() {
		return nil
	}
	return t
}

// A symlink to a home directory is common on managed machines. Resolve
// just that trusted anchor, and recheck its identity against the location
// captured before approval. Never resolve a link in a child directory.
func (t JSONLiteTarget) paths() (string, string) {
	user, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(user) {
		return "", ""
	}
	physical, err := filepath.EvalSymlinks(user)
	if err != nil || filepath.Dir(physical) == physical {
		return "", ""
	}
	for _, base := range []string{user, physical} {
		if rel, err := filepath.Rel(base, t.library); err == nil && filepath.IsLocal(rel) && rel != "." {
			return physical, filepath.Join(physical, rel)
		}
	}
	return "", ""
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
	user, lib := t.paths()
	if lib == "" || lib != t.destination {
		return false
	}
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
	for _, name := range []string{"jsonlite", "00LOCK", "00LOCK-jsonlite"} {
		if _, err := os.Lstat(filepath.Join(lib, name)); !os.IsNotExist(err) {
			return false
		}
	}
	return true
}

type jsonLitePlan struct {
	target   JSONLiteTarget
	mirror   string
	stage    string
	identity os.FileInfo
}

// A compiler may be killed while its 00LOCK tree and an empty package
// directory still exist. Only R's private library is exposed to this risk.
// Its nearest existing parent is on the destination volume, so publication
// never degrades to copying a partially populated package.
func (p *jsonLitePlan) newStage() error {
	parent := p.target.destination
	for {
		info, err := os.Lstat(parent)
		if err == nil && info.IsDir() {
			break
		}
		if !os.IsNotExist(err) || filepath.Dir(parent) == parent {
			return errJSONLiteSetup
		}
		parent = filepath.Dir(parent)
	}
	stage, err := os.MkdirTemp(parent, ".openide-r-")
	if err != nil {
		return err
	}
	p.stage = stage
	p.identity, err = os.Lstat(stage)
	return err
}

func (p *jsonLitePlan) ownsStage() bool {
	if p.identity == nil {
		return false
	}
	info, err := os.Lstat(p.stage)
	return err == nil && info.IsDir() && os.SameFile(p.identity, info)
}

func (p *jsonLitePlan) cleanup() error {
	if p.stage == "" {
		return nil
	}
	if !p.ownsStage() {
		return errJSONLiteSetup
	}
	return os.RemoveAll(p.stage)
}

func (p *jsonLitePlan) publish(ctx context.Context) error {
	if !p.ownsStage() || !p.target.safe() {
		return errJSONLiteSetup
	}
	pkg := filepath.Join(p.stage, "jsonlite")
	if info, err := os.Lstat(pkg); err != nil || !info.IsDir() {
		return errJSONLiteSetup
	}
	if info, err := os.Lstat(filepath.Join(pkg, "DESCRIPTION")); err != nil || !info.Mode().IsRegular() {
		return errJSONLiteSetup
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.MkdirAll(p.target.destination, 0700); err != nil {
		return err
	}
	if !p.target.safe() {
		return errJSONLiteSetup
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return documentio.MoveIfAbsent(pkg, filepath.Join(p.target.destination, "jsonlite"))
}

func (plan *jsonLitePlan) write(dir string) error {
	t := plan.target
	mirrors, err := (scienceprefs.Preferences{CRANMirror: plan.mirror}).Repositories()
	if err != nil || len(mirrors) != 1 || mirrors[0] != plan.mirror || !t.safe() {
		return errJSONLiteSetup
	}
	if err := plan.newStage(); err != nil {
		return err
	}
	lines := []string{t.home, t.version, t.library, plan.mirror, plan.stage, ""}
	return os.WriteFile(filepath.Join(dir, "jsonlite.plan"), []byte(strings.Join(lines, "\n")), 0600)
}

// Install uses a disposable Ark kernel. Do not attach language services or
// replay the request that exposed the missing dependency.
func (t JSONLiteTarget) Install(ctx context.Context, mirror string, resolve func(context.Context) (string, error)) (result error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	c := NewWithArk(ctx, t.root, t.launcher, resolve)
	plan := &jsonLitePlan{target: t, mirror: mirror}
	defer func() { result = errors.Join(result, plan.cleanup()) }()
	c.ark.setup = plan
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
	return plan.publish(ctx)
}
