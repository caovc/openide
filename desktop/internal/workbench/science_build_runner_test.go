package workbench

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/buildprocess"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
)

func TestScienceBuildDetection(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "DESCRIPTION")
	for _, tc := range []struct {
		data  string
		valid bool
	}{
		{"Package: demo.R\r\nDescription: multiline\r\n  Package: ignored\r\nVersion: 0.1-2\r\n", true},
		{"Version: 1.0\nPackage: tinycheck\nType: Package\n", true},
		{"Package: pkg\n", false},
		{"Version: 1.0\n", false},
		{"Package: demo.\nVersion: 1.0", false},
		{"Package: ../demo\nVersion: 1.0", false},
		{"Package: demo\nVersion: 1.0;pwd", false},
		{"Package: demo\nVersion: 1", false},
		{"Package: demo\nVersion: 1.0\nVersion: 2.0", false},
		{"Package: demo\n\nVersion: 1.0", false},
		{"Type: Project\nPackage: demo\nVersion: 1.0", false},
		{"Package: demo\nVersion: 1.0\nDescription: " + strings.Repeat("x", 1<<20), false},
	} {
		if err := os.WriteFile(path, []byte(tc.data), 0600); err != nil {
			t.Fatal(err)
		}
		got, err := readScienceBuildPackage(root)
		if err != nil || (got.name != "") != tc.valid {
			t.Fatalf("detected %q in %.70q: %v", got.name, tc.data, err)
		}
	}
	if runtime.GOOS != "windows" {
		other := t.TempDir()
		if err := os.WriteFile(path, []byte("Package: valid\nVersion: 1.0\n"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(path, filepath.Join(other, "DESCRIPTION")); err != nil {
			t.Fatal(err)
		}
		if got, err := readScienceBuildPackage(other); err != nil || got.name != "" {
			t.Fatalf("followed symlink: %v %v", got, err)
		}
	}
}

func scienceBuildFixture(t *testing.T, root string) scienceBuildPackage {
	t.Helper()
	for file, contents := range map[string]string{
		"DESCRIPTION":      "Package: tinycheck\nVersion: 0.1.0\nTitle: Local Build Test\nAuthor: Test User\nMaintainer: Test User <test@example.org>\nDescription: Test a compiled local package without dependencies.\nLicense: GPL-3\n",
		"NAMESPACE":        "useDynLib(tinycheck)\nexport(increment)\n",
		"R/increment.R":    "increment <- function(x) .C('inc', x = as.integer(x), PACKAGE = 'tinycheck')$x\n",
		"src/increment.c":  "void inc(int *x) { (*x)++; }\n",
		"tests/verify.R":   "library(tinycheck)\nstopifnot(identical(increment(41), 42L))\n",
		"man/increment.Rd": "\\name{increment}\n\\alias{increment}\n\\title{Increment}\n\\description{Add one.}\n\\usage{increment(x)}\n\\arguments{\\item{x}{An integer.}}\n\\value{An integer.}\n",
	} {
		target := filepath.Join(root, file)
		if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	pkg, err := readScienceBuildPackage(root)
	if err != nil || pkg.name != "tinycheck" {
		t.Fatalf("test package unavailable: %v %v", pkg, err)
	}
	return pkg
}

func TestScienceBuildRejectsStaleOrMissingTools(t *testing.T) {
	root := t.TempDir()
	req := scienceBuildRequest{root: root, pkg: scienceBuildFixture(t, root), launcher: filepath.Join(root, "missing"), outputBase: t.TempDir()}
	reject := func(want error) {
		t.Helper()
		_, err := req.run(t.Context(), func(buildprocess.Spec) error { t.Fatal("unexpected command"); return nil })
		if !errors.Is(err, want) {
			t.Fatalf("error %v, want %v", err, want)
		}
	}
	reject(errRBuildLauncher)
	if err := os.WriteFile(filepath.Join(root, "DESCRIPTION"), []byte("Package: tinycheck\nVersion: 0.1.0\n"), 0600); err != nil {
		t.Fatal(err)
	}
	reject(errRBuildChanged)
}

func TestScienceBuildProtectsSourceFromInstall(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "tinycheck")
	req := scienceBuildRequest{root: root, pkg: scienceBuildFixture(t, root)}
	for _, library := range []string{parent, root, filepath.Join(root, "src")} {
		req.library = library
		if _, err := req.installLibrary(); !errors.Is(err, errRBuildLibrary) {
			t.Fatalf("library %q could replace package sources: %v", library, err)
		}
	}
	req.library = t.TempDir()
	if _, err := req.installLibrary(); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Symlink(root, filepath.Join(req.library, "tinycheck")); err != nil {
			t.Fatal(err)
		}
		if _, err := req.installLibrary(); !errors.Is(err, errRBuildLibrary) {
			t.Fatalf("accepted a linked destination: %v", err)
		}
	}
}

func TestScienceBuildRejectsForeignInstallDirectory(t *testing.T) {
	root := t.TempDir()
	req := scienceBuildRequest{root: root, pkg: scienceBuildFixture(t, root)}
	for _, kind := range []string{"ordinary", "source", "mismatch", "missing metadata", "linked DESCRIPTION", "linked Meta", "linked package.rds"} {
		if runtime.GOOS == "windows" && strings.HasPrefix(kind, "linked ") {
			continue
		}
		req.library = t.TempDir()
		dst := filepath.Join(req.library, req.pkg.name)
		meta := filepath.Join(dst, "Meta")
		if err := os.MkdirAll(meta, 0700); err != nil {
			t.Fatal(err)
		}
		write := func(path, data string) {
			t.Helper()
			if err := os.WriteFile(path, []byte(data), 0600); err != nil {
				t.Fatal(err)
			}
		}
		sentinel := filepath.Join(dst, "preserve.txt")
		write(sentinel, "keep")
		if kind != "ordinary" {
			name := "tinycheck"
			if kind == "mismatch" {
				name = "different"
			}
			description := "Package: " + name + "\nVersion: 1.2\n"
			if kind != "source" {
				description += "Built: R 4.5.0; ; 2025-04-29 22:53:03 UTC; unix\n"
			}
			write(filepath.Join(dst, "DESCRIPTION"), description)
			if kind != "missing metadata" {
				write(filepath.Join(meta, "package.rds"), "placeholder")
			}
			if strings.HasPrefix(kind, "linked ") {
				path := filepath.Join(dst, strings.TrimPrefix(kind, "linked "))
				if kind == "linked package.rds" {
					path = filepath.Join(meta, "package.rds")
				}
				original := filepath.Join(req.library, "outside")
				if err := os.Rename(path, original); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(original, path); err != nil {
					t.Fatal(err)
				}
			}
		}
		if _, err := req.installLibrary(); !errors.Is(err, errRBuildLibrary) {
			t.Fatalf("accepted %s: %v", kind, err)
		}
		if data, err := os.ReadFile(sentinel); err != nil || string(data) != "keep" {
			t.Fatalf("changed %s: %v", kind, err)
		}
	}
}

func TestScienceBuildRejectsLibraryGlob(t *testing.T) {
	root := t.TempDir()
	req := scienceBuildRequest{root: root, pkg: scienceBuildFixture(t, root)}
	parent := t.TempDir()
	for _, name := range []string{"library with spaces", "lib[1]", "lib1"} {
		req.library = filepath.Join(parent, name)
		if err := os.Mkdir(req.library, 0700); err != nil {
			t.Fatal(err)
		}
		_, err := req.installLibrary()
		if name == "lib[1]" && !errors.Is(err, errRBuildLibrary) || name != "lib[1]" && err != nil {
			t.Fatalf("unexpected validation result for %q: %v", name, err)
		}
	}
	if safeRLibraryPath("lib*") || safeRLibraryPath("lib?") || (runtime.GOOS != "windows" && safeRLibraryPath("lib\\a")) {
		t.Fatal("accepted a path R can expand")
	}
	if runtime.GOOS != "windows" {
		for _, name := range []string{"lib  a", "lib\na", "lib\ta", "libnextArga"} {
			req.library = filepath.Join(parent, name)
			if err := os.Mkdir(req.library, 0700); err != nil {
				t.Fatal(err)
			}
			if _, err := req.installLibrary(); !errors.Is(err, errRBuildLibrary) {
				t.Fatalf("R CMD INSTALL can change %q: %v", name, err)
			}
		}
	}
}

func TestScienceBuildRealPackage(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 uses R and its native C compiler")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	script, err := datasession.DiscoverExecutable(ctx, &integrations.R)
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(t.TempDir(), "tiny package & space")
	scratch := t.TempDir()
	req := scienceBuildRequest{root: root, pkg: scienceBuildFixture(t, root), launcher: script,
		outputBase: filepath.Join(scratch, "output files"), library: filepath.Join(scratch, "chosen library")}
	if err := os.Mkdir(req.library, 0700); err != nil {
		t.Fatal(err)
	}
	userLibrary := t.TempDir()
	run := func(spec buildprocess.Spec) error {
		// The fixture has no external dependencies. Do not use a user's
		// library, profile, proxy or package repository for a local test.
		if spec.Environment == nil {
			spec.Environment = map[string]string{}
		}
		spec.Environment["R_LIBS_USER"] = userLibrary
		spec.Environment["R_PROFILE_USER"] = filepath.Join(scratch, "empty")
		spec.Environment["http_proxy"] = "http://127.0.0.1:1"
		spec.Environment["https_proxy"] = "http://127.0.0.1:1"
		spec.Environment["no_proxy"] = ""
		var mu sync.Mutex
		var log strings.Builder
		proc, err := buildprocess.Start(ctx, spec, func(_ buildprocess.Stream, text string) {
			mu.Lock()
			defer mu.Unlock()
			if log.Len() < 65536 {
				log.WriteString(text)
			}
		})
		if err != nil {
			return err
		}
		if err = proc.Wait(); err != nil {
			t.Log(log.String())
		}
		return err
	}
	// The second installation replaces only our own verified temporary install.
	for _, task := range []scienceBuildTask{rBuildSource, rBuildBinary, rBuildCheck, rBuildInstall, rBuildInstall} {
		req.task = task
		out, err := req.run(ctx, run)
		if err != nil {
			t.Fatalf("R build task %v: %v", task, err)
		}
		if _, err = os.Stat(filepath.Join(out, "tinycheck_0.1.0.tar.gz")); err != nil {
			t.Fatal(err)
		}
		switch task {
		case rBuildBinary:
			files, err := os.ReadDir(out)
			if err != nil || len(files) < 2 {
				t.Fatalf("binary archive missing: %v %v", files, err)
			}
		case rBuildCheck:
			if _, err := os.Stat(filepath.Join(out, "tinycheck.Rcheck", "tests", "verify.Rout")); err != nil {
				t.Fatal(err)
			}
		case rBuildInstall:
			if err := run(buildprocess.Spec{Executable: script, WorkingDirectory: req.library, Arguments: []string{"--vanilla", "-e", "library(tinycheck, lib.loc = '.'); stopifnot(identical(increment(41), 42L))"}}); err != nil {
				t.Fatal(err)
			}
		}
		if files, err := os.ReadDir(userLibrary); err != nil || len(files) != 0 {
			t.Fatalf("wrote to user library: %v %v", files, err)
		}
	}
	if files, err := os.ReadDir(filepath.Join(root, "src")); err != nil || len(files) != 1 {
		t.Fatalf("build modified source tree: %v %v", files, err)
	}
}
