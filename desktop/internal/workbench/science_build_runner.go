package workbench

import (
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"unicode"

	"github.com/caovc/openide/desktop/internal/buildprocess"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/processledger"
	"github.com/caovc/openide/desktop/internal/scienceprefs"
)

type scienceBuildTask int

const (
	rBuildSource scienceBuildTask = iota
	rBuildBinary
	rBuildCheck
	rBuildInstall
	rBuildTest
	rBuildDocument
)

type scienceBuildPackage struct {
	name, version string
	description   [sha256.Size]byte
	built         bool
}

var (
	rBuildName        = regexp.MustCompile("^[A-Za-z][A-Za-z0-9.]*[A-Za-z0-9]$")
	rBuildVersion     = regexp.MustCompile("^[0-9]+([.-][0-9]+)+$")
	errRBuildChanged  = errors.New("R package description changed")
	errRBuildLauncher = errors.New("R package tools unavailable")
	errRBuildArchive  = errors.New("R package archive missing")
	errRBuildLibrary  = errors.New("R library destination overlaps source or is a link")
)

// Probe only the root DCF record. Opening a project must never start R,
// source a profile, follow DESCRIPTION links or read an unbounded file.
func readScienceBuildPackage(root string) (scienceBuildPackage, error) {
	const maxDescription = 1 << 20
	var empty scienceBuildPackage
	path := filepath.Join(root, "DESCRIPTION")
	info, err := os.Lstat(path)
	if err != nil {
		return empty, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxDescription {
		return empty, nil
	}
	file, err := os.Open(path)
	if err != nil {
		return empty, err
	}
	defer file.Close()
	current, err := file.Stat()
	if err != nil {
		return empty, err
	}
	if !os.SameFile(info, current) {
		return empty, nil
	}
	data, err := io.ReadAll(io.LimitReader(file, maxDescription+1))
	if err != nil || len(data) > maxDescription {
		return empty, err
	}
	pkg := scienceBuildPackage{description: sha256.Sum256(data)}
	field, kind := "", ""
	end := false
	for line := range strings.SplitSeq(strings.TrimPrefix(string(data), "\uFEFF"), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if strings.TrimSpace(line) == "" {
			end = field != ""
			continue
		}
		if end || strings.ContainsRune(line, '\x00') {
			return empty, nil
		}
		if line[0] == ' ' || line[0] == '\t' {
			if field == "" || field == "Package" || field == "Version" || field == "Type" {
				return empty, nil
			}
			continue
		}
		key, raw, ok := strings.Cut(line, ":")
		if !ok || key == "" || strings.TrimSpace(key) != key {
			return empty, nil
		}
		field = key
		value := strings.TrimSpace(raw)
		switch field {
		case "Built":
			first, _, separated := strings.Cut(value, ";")
			version, ok := strings.CutPrefix(first, "R ")
			pkg.built = separated && ok && rBuildVersion.MatchString(strings.TrimSpace(version))
		case "Package":
			if pkg.name != "" || !rBuildName.MatchString(value) {
				return empty, nil
			}
			pkg.name = value
		case "Version":
			if pkg.version != "" || !rBuildVersion.MatchString(value) {
				return empty, nil
			}
			pkg.version = value
		case "Type":
			if kind != "" || value != "Package" {
				return empty, nil
			}
			kind = value
		}
	}
	if pkg.name == "" || pkg.version == "" {
		return empty, nil
	}
	return pkg, nil
}

type scienceBuildRequest struct {
	pkg                                 scienceBuildPackage
	task                                scienceBuildTask
	file                                scienceBuildFile
	language                            i18n.Language
	root, launcher, outputBase, library string
	allowed                             func() bool
}

// Use the same installation as the selected Rscript, including symlinked
// Homebrew launchers. Never substitute an arbitrary R from PATH.
func (b *scienceBuildRequest) executable(ctx context.Context) (string, error) {
	launcher := b.launcher
	var err error
	if launcher == "" {
		launcher, err = datasession.DiscoverRProcessLauncher(ctx)
	}
	if err != nil || launcher == "" || scienceprefs.ValidateExecutable(launcher) != nil {
		return "", errRBuildLauncher
	}
	b.launcher = launcher
	if b.task == rBuildTest || b.task == rBuildDocument {
		return launcher, nil
	}
	resolved, err := filepath.EvalSymlinks(launcher)
	if err != nil {
		return "", errRBuildLauncher
	}
	binary := "R"
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	command := filepath.Join(filepath.Dir(resolved), binary)
	if scienceprefs.ValidateExecutable(command) != nil {
		return "", errRBuildLauncher
	}
	return command, nil
}

func rBuildInside(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	return err == nil && filepath.IsLocal(rel)
}

// R's installer uses unlink(..., recursive = TRUE) with glob expansion.
// Even a single argv entry containing '[' can address another library.
// On Unix, bin/INSTALL also joins arguments using "nextArg", passes
// through shell word splitting, and then rejoins with single spaces.
// Reject any target that could change during this round trip.
func safeRLibraryPath(path string) bool {
	return !strings.ContainsAny(path, "*?[") && strings.IndexFunc(path, unicode.IsControl) < 0 &&
		(runtime.GOOS == "windows" || !strings.Contains(path, "\\") &&
			!strings.Contains(path, "nextArg") && !strings.Contains(path, "  "))
}

// A package-shaped directory might be a different source checkout or
// unrelated user data. Allow replacements only for an installed package.
// Check each component separately so Meta cannot redirect the proof.
func installedScienceBuildPackage(target, name string) bool {
	previous, err := readScienceBuildPackage(target)
	if err != nil || previous.name != name || !previous.built {
		return false
	}
	meta := filepath.Join(target, "Meta")
	if dir, err := os.Lstat(meta); err != nil || !dir.IsDir() {
		return false
	}
	index, err := os.Lstat(filepath.Join(meta, "package.rds"))
	return err == nil && index.Mode().IsRegular() && index.Size() > 0
}

// INSTALL can replace the entire directory <library>/<Package>. In
// particular, the parent of an identically named source tree is unsafe.
func (b scienceBuildRequest) installLibrary() (string, error) {
	root, err := filepath.EvalSymlinks(b.root)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(b.library) {
		return "", os.ErrInvalid
	}
	library, err := filepath.EvalSymlinks(b.library)
	if err != nil {
		return "", err
	}
	if !safeRLibraryPath(library) {
		return "", errRBuildLibrary
	}
	info, err := os.Stat(library)
	if err != nil || !info.IsDir() {
		return "", os.ErrInvalid
	}
	target := filepath.Join(library, b.pkg.name)
	if rBuildInside(root, library) || rBuildInside(target, root) {
		return "", errRBuildLibrary
	}
	dst, err := os.Lstat(target)
	if err == nil {
		source, err := os.Stat(root)
		if err != nil {
			return "", err
		}
		if !dst.IsDir() || os.SameFile(dst, source) || !installedScienceBuildPackage(target, b.pkg.name) {
			return "", errRBuildLibrary
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	return library, nil
}

// Use a fresh output directory outside the source tree for each invocation.
// Compiling the source archive keeps .o and shared libraries out of src/.
// Only an explicit installation may write to the chosen library. check uses
// its own .Rcheck library, and binary packaging discards the temporary one.
func (b scienceBuildRequest) run(ctx context.Context, step func(buildprocess.Spec) error) (string, error) {
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if b.allowed != nil && !b.allowed() {
		return "", context.Canceled
	}
	pkg, err := readScienceBuildPackage(b.root)
	if err != nil || pkg.name == "" || pkg != b.pkg {
		return "", errRBuildChanged
	}
	one := b.file != (scienceBuildFile{})
	if one && (b.task != rBuildTest || pkg.built || !b.file.valid(b.root)) {
		return "", errRBuildTestFile
	}
	executable, err := b.executable(ctx)
	if err != nil {
		return "", err
	}
	env, err := b.environment(ctx)
	if err != nil {
		return "", err
	}
	run := func(dir string, args ...string) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if b.allowed != nil && !b.allowed() {
			return context.Canceled
		}
		return step(buildprocess.Spec{
			Kind: processledger.KindBuild, Executable: executable,
			WorkingDirectory: dir, Arguments: args, Environment: env,
		})
	}
	switch b.task {
	case rBuildTest, rBuildDocument:
		// The launcher or renv discovery may have taken time. Recheck
		// before loading package code directly from this working tree.
		if pkg, err := readScienceBuildPackage(b.root); err != nil || pkg != b.pkg {
			return "", errRBuildChanged
		}
		if one && !b.file.valid(b.root) {
			return "", errRBuildTestFile
		}
		return "", run(b.root, "--vanilla", "-e", b.developmentScript(env))
	case rBuildInstall:
		b.library, err = b.installLibrary()
		if err != nil {
			return "", err
		}
	case rBuildSource, rBuildBinary, rBuildCheck:
	default:
		return "", os.ErrInvalid
	}
	if !filepath.IsAbs(b.root) || !filepath.IsAbs(b.outputBase) {
		return "", os.ErrInvalid
	}
	if rBuildInside(b.root, b.outputBase) {
		return "", os.ErrInvalid
	}
	if err := os.MkdirAll(b.outputBase, 0700); err != nil {
		return "", err
	}
	out, err := os.MkdirTemp(b.outputBase, pkg.name+"-")
	if err != nil {
		return "", err
	}
	if err := run(out, "CMD", "build", b.root); err != nil {
		return out, err
	}
	archive := pkg.name + "_" + pkg.version + ".tar.gz"
	if info, err := os.Lstat(filepath.Join(out, archive)); err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return out, errRBuildArchive
	}
	switch b.task {
	case rBuildBinary:
		library, err := os.MkdirTemp("", "openide-r-library-")
		if err != nil {
			return out, err
		}
		// A separate -l value avoids truncation of long --library= arguments
		// by tools:::.install_packages.
		buildErr := errRBuildLibrary
		if safeRLibraryPath(library) {
			buildErr = run(out, "CMD", "INSTALL", "--build", "-l", library, archive)
		}
		if err := os.RemoveAll(library); err != nil && buildErr == nil {
			return out, err
		}
		return out, buildErr
	case rBuildCheck:
		// Keep examples and tests enabled. PDF generation needs a TeX installation.
		return out, run(out, "CMD", "check", "--no-manual", archive)
	case rBuildInstall:
		library, err := b.installLibrary()
		if err != nil {
			return out, err
		}
		if library != b.library {
			return out, errRBuildLibrary
		}
		return out, run(out, "CMD", "INSTALL", "-l", library, archive)
	}
	return out, nil
}
