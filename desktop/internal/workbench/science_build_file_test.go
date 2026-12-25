package workbench

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/buildprocess"
	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/i18n"
)

const incrementTest = "tests/testthat/test-increment.R"

func writeScienceBuildFile(t *testing.T, root, name, text string) string {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestScienceBuildFileBoundary(t *testing.T) {
	for _, name := range []string{"increment.R", "group-1.r", "姓名 ['abc']+.R"} {
		source, test := "R/"+name, "tests/testthat/test-"+name
		f, ok := scienceBuildFilePair(source)
		if !ok || f.current != source || f.test != test || f.peer != test {
			t.Fatalf("source %q: %+v", name, f)
		}
		f, ok = scienceBuildFilePair(test)
		if !ok || f.current != test || f.test != test || f.peer != source {
			t.Fatalf("test %q: %+v", name, f)
		}
		req := scienceBuildRequest{pkg: scienceBuildPackage{name: "tinycheck"}, task: rBuildTest, file: f, language: i18n.English}
		env := map[string]string{}
		script := req.developmentScript(env)
		if strings.Contains(script, name) || !strings.Contains(script, "testthat::test_file(") || strings.Contains(script, "devtools::test(") ||
			env["OPENIDE_BUILD_TEST_FILE"] != test || env["OPENIDE_BUILD_PACKAGE"] != "tinycheck" {
			t.Fatal("file names must travel as data to exactly one test_file call")
		}
	}
	for _, path := range []string{
		"foo.R", "../R/foo.R", "/R/foo.R", "R/foo.Rmd", "R/x.Rscript", "R/.R", "R/.hidden.R", "R/sub/foo.R",
		"tests/testthat/helper-foo.R", "tests/testthat/test-.R", "tests/testthat/test-foo.R/../bar.R",
		"R/..\\escape.R", "R/ads:foo.R", "R/f\noo.R", "R/x\x00.R", "R/\xff.R",
	} {
		if _, ok := scienceBuildFilePair(path); ok {
			t.Fatalf("unsafe or unrelated filename accepted: %q", path)
		}
	}
	root := t.TempDir()
	pkg := scienceBuildFixture(t, root)
	file, _ := scienceBuildFilePair("R/increment.R")
	req := scienceBuildRequest{root: root, pkg: pkg, task: rBuildTest, file: file}
	reject := func(want error) {
		t.Helper()
		_, err := req.run(t.Context(), func(buildprocess.Spec) error { t.Fatal("unexpected process"); return nil })
		if !errors.Is(err, want) {
			t.Fatalf("error %v, want %v", err, want)
		}
	}
	reject(errRBuildTestFile)
	writeScienceBuildFile(t, root, incrementTest, "stop('do not execute')")
	if !file.valid(root) {
		t.Fatal("regular test file rejected")
	}
	req.allowed = func() bool { return false }
	reject(context.Canceled)
	req.allowed = nil
	req.task = rBuildDocument
	reject(errRBuildTestFile)
	req.task = rBuildTest
	req.file.test = "tests/verify.R"
	reject(errRBuildTestFile)
	req.file = file
	writeScienceBuildFile(t, root, "DESCRIPTION", "Package: tinyother\nVersion: 0.1.0\n")
	reject(errRBuildChanged)
}

func TestScienceBuildFileSymlinks(t *testing.T) {
	t.Run("root alias", func(t *testing.T) {
		// A selected project may itself live under /var -> /private/var.
		// Check links relative to the resolved root, not its user-facing path.
		base := t.TempDir()
		physical := filepath.Join(base, "private", "var", "tiny package")
		scienceBuildFixture(t, physical)
		writeScienceBuildFile(t, physical, incrementTest, "test_that('local', { succeed() })")
		alias := filepath.Join(base, "var")
		if err := os.Symlink(filepath.Dir(physical), alias); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
		file, _ := scienceBuildFilePair("R/increment.R")
		if !file.valid(filepath.Join(alias, "tiny package")) {
			t.Fatal("a linked ancestor of the package should not hide a local regular file")
		}
	})
	for _, name := range []string{"R/increment.R", "R", "tests", "tests/testthat", incrementTest} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			pkg := scienceBuildFixture(t, root)
			writeScienceBuildFile(t, root, incrementTest, "stop('external')")
			file, _ := scienceBuildFilePair("R/increment.R")
			target, external := filepath.Join(root, name), filepath.Join(t.TempDir(), "external")
			if err := os.Rename(target, external); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(external, target); err != nil {
				t.Skipf("symlinks unavailable: %v", err)
			}
			req := scienceBuildRequest{root: root, pkg: pkg, task: rBuildTest, file: file}
			_, err := req.run(t.Context(), func(buildprocess.Spec) error { t.Fatal("followed symlink"); return nil })
			if !errors.Is(err, errRBuildTestFile) {
				t.Fatalf("link %q was not rejected before R discovery: %v", name, err)
			}
		})
	}
}

func openScienceBuildFileFixture(t *testing.T, h *harness) (*project, *document, scienceBuildFile) {
	t.Helper()
	a, p := h.app, h.app.project
	scienceBuildFixture(t, p.root)
	writeScienceBuildFile(t, p.root, incrementTest, "test_that('addition', {\n  expect_equal(increment(1L), 2L)\n})\n")
	a.reloadBuildForSavedFile(p, filepath.Join(p.root, "DESCRIPTION"))
	_, d := openSyncDocumentText(t, h, p.root, "R/increment.R", "increment <- function(x) x + 1L\n")
	focusRScript(t, h, d, 0)
	h.await("package probe from the script toolbar", func() bool {
		return p.build.rPackage != nil && p.build.rPackage.pkg.name == "tinycheck"
	})
	h.redraw()
	f := a.scienceBuildFileFor(p, d)
	if f.test != incrementTest || p.science.client != nil || p.build.newest != nil {
		t.Fatalf("unexpected package detection: %+v", f)
	}
	return p, d, f
}

func TestScienceBuildFileNavigationAndTrust(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a := h.app
	a.applyProjectTrust(a.project, false)
	p, d, f := openScienceBuildFileFixture(t, h)
	test, peer := f.actions(a.language())
	menu := h.shared("desktop.science.rScript.actions")
	h.clickLabeled(menu)
	h.popupHit(test.title)
	h.popupClick(peer.title)
	h.settleChain()
	selected := p.selectedDocument(p.docs.group)
	if selected == nil || selected.path != filepath.Join(p.root, incrementTest) || p.science.client != nil || p.trust.asking {
		t.Fatal("opening the test should navigate without executing project code")
	}
	showScienceBuild(t, h)
	h.clickLabeled(h.shared("desktop.science.buildFile.openSource"))
	h.settleChain()
	if p.selectedDocument(p.docs.group) != d || p.science.client != nil || p.trust.asking {
		t.Fatal("opening source from Build should select the existing tab")
	}
	h.redraw()
	h.clickLabeled(test.title)
	if !p.trust.asking || p.build.newest != nil {
		t.Fatal("Build bypassed trust")
	}
	h.redraw()
	h.clickShared("desktop.trust.stayInSafeMode")
	h.settleChain()
	if p.trust.asking || p.trust.allowed() || p.build.newest != nil {
		t.Fatal("declining the Build prompt should keep the project in safe mode")
	}
	// Use the visible script toolbar, just as a user would after closing
	// the modal. No synthetic keyboard focus transfer is needed.
	h.redraw()
	h.clickLabeled(menu)
	h.popupClick(test.title)
	if !p.trust.asking || p.build.newest != nil {
		t.Fatal("the script toolbar bypassed trust")
	}
	h.redraw()
	h.clickShared("desktop.trust.stayInSafeMode")
	if err := os.Remove(filepath.Join(p.root, incrementTest)); err != nil {
		t.Fatal(err)
	}
	a.useScienceBuildFile(p, d, f, false)
	h.settleChain()
	if p.selectedDocument(p.docs.group) != d {
		t.Fatal("opened a stale target that is no longer a regular file")
	}
	if _, err := os.Stat(filepath.Join(p.root, incrementTest)); !os.IsNotExist(err) {
		t.Fatal("navigation created a missing file")
	}
}

func TestScienceBuildFileStaleTrustPrompt(t *testing.T) {
	h := trustHarness(t)
	dir := trustFolder(t, "tinycheck")
	openAsking(t, h, dir)
	h.clickShared("desktop.trust.previewSafeMode")
	awaitOpened(t, h, dir)
	p, d, file := openScienceBuildFileFixture(t, h)
	h.app.useScienceBuildFile(p, d, file, true)
	if !p.trust.asking || len(h.app.prompts.queue) != 1 {
		t.Fatal("test request needs an explicit trust decision")
	}
	// Trust is saved asynchronously. The package action belongs to the
	// interpreter selected when the prompt opened.
	p.science.rGeneration++
	h.redraw()
	h.clickShared("desktop.trust.trustProject")
	awaitStateWithin(t, h, 10*time.Second, "project trust", func() bool { return !p.safeMode() })
	h.settleChain()
	if p.build.newest != nil {
		t.Fatal("a stale file request survived an interpreter switch")
	}
}

func TestScienceBuildFileTrustRevocation(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	op := a.beginBuildOperation(p, "build", "Package test", "", nil)
	op.scienceBuild = true
	a.applyProjectTrust(p, false)
	if !op.cancelled || !op.isStopped() {
		t.Fatal("an active R package operation outlived trust")
	}
	a.finishBuildRun(p, op, context.Canceled)
	if p.build.active() || op.session.outcome != runStopped {
		t.Fatal("revocation did not settle as a stopped run")
	}
}

func waitScienceBuildFile(t *testing.T, h *harness, previous *runEntry) *runEntry {
	t.Helper()
	p := h.app.project
	h.awaitWithin(45*time.Second, "single-file test", func() bool {
		return p.activeRun() != nil && p.activeRun() != previous && !p.build.active()
	})
	h.settleChain()
	return p.activeRun()
}
