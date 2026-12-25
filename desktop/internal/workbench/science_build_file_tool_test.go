package workbench

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/i18n"
)

func TestScienceBuildFileTool(t *testing.T) {
	root, launcher := scienceBuildToolFixture(t)
	scienceBuildHasDevtools(t, launcher, "testthat")
	t.Setenv("TESTTHAT_REPORTER", "silent")
	// The fixture already contains a failing sibling. This near match
	// additionally records any unintended directory or regex selection.
	sibling := writeScienceBuildFile(t, root, "tests/testthat/test-increment-extra.R", "file.create('unexpected')\nstop('wrong test file')\n")
	writeScienceBuildFile(t, root, "tests/testthat/helper-input.R", "input <- 1L\n")
	const target = `test_that("current source", {
  expect_identical(normalizePath(R.home()), normalizePath(Sys.getenv("RHOME")))
  expect_equal(increment(input), 3L)
})
`
	writeScienceBuildFile(t, root, incrementTest, target)
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	a := h.app
	a.settings.Science.Rscript = launcher
	a.settings.DisableAutoSave = true
	h.open(root)
	p := a.project
	t.Cleanup(func() { a.closeScience(p) })
	a.openFile(p, filepath.Join(root, "R", "increment.R"))
	h.settleChain()
	d := p.selectedDocument(p.docs.group)
	if d == nil {
		t.Fatal("source missing")
	}
	src := documentText(d)
	pos := strings.LastIndex(src, "1L")
	if pos < 0 {
		t.Fatal("fixture missing increment")
	}
	focusRScript(t, h, d, pos)
	d.view.SetSelection(pos, pos+1)
	h.typeText("2")
	if !d.dirty() {
		t.Fatal("expected unsaved changes")
	}
	h.await("package detection", func() bool { return p.build.rPackage != nil && p.build.rPackage.pkg.name != "" })
	h.redraw()
	f := a.scienceBuildFileFor(p, d)
	if f.test != incrementTest {
		t.Fatalf("wrong source target: %+v", f)
	}
	test, _ := f.actions(a.language())
	h.clickLabeled(h.shared("desktop.science.rScript.actions"))
	h.sendClick(center(h.popupHit(test.title)))
	first := waitScienceBuildFile(t, h, nil)
	if d.dirty() || first.outcome != runSucceeded || !strings.Contains(first.label, incrementTest) ||
		strings.Count(first.output.all(), "testthat::test_file()") != 1 || p.science.client != nil {
		t.Fatalf("single-file run did not use saved package source: %s %s", first.label, first.output.all())
	}
	a.openFile(p, filepath.Join(root, incrementTest))
	h.settleChain()
	showScienceBuild(t, h)
	writeScienceBuildFile(t, root, incrementTest, strings.Replace(target, "3L", "4L", 1))
	h.sendClick(center(h.hitLabeled(test.title)))
	failed := waitScienceBuildFile(t, h, first)
	if failed.outcome != runFailed || p.build.rPackage.session.failedRun != failed.id || !strings.Contains(failed.output.all(), "test-increment.R:") {
		t.Fatalf("Build did not retain test diagnostics: %s", failed.output.all())
	}
	a.openFile(p, sibling)
	h.settleChain()
	writeScienceBuildFile(t, root, incrementTest, target)
	failed.restart(a, p)
	passed := waitScienceBuildFile(t, h, failed)
	if passed.outcome != runSucceeded || passed.label != first.label {
		t.Fatalf("rerun changed target: %s", passed.output.all())
	}
	if err := os.Remove(filepath.Join(root, incrementTest)); err != nil {
		t.Fatal(err)
	}
	passed.restart(a, p)
	missing := waitScienceBuildFile(t, h, passed)
	if missing.outcome != runFailed || strings.Contains(missing.output.all(), "testthat::") {
		t.Fatalf("missing target fell back to other tests: %s", missing.output.all())
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(sibling), "unexpected")); !os.IsNotExist(err) {
		t.Fatal("a sibling test executed")
	}
}

func TestScienceBuildFileToolCancel(t *testing.T) {
	root, launcher := scienceBuildToolFixture(t)
	scienceBuildHasDevtools(t, launcher, "testthat")
	testPath := writeScienceBuildFile(t, root, incrementTest,
		"test_that('wait for cancellation', { file.create('running'); Sys.sleep(90); file.create('finished') })\n")
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	a := h.app
	a.settings.Science.Rscript = launcher
	h.open(root)
	p := a.project
	t.Cleanup(func() { a.stopBuild(p); a.closeScience(p) })
	a.openFile(p, testPath)
	h.settleChain()
	showScienceBuild(t, h)
	d := p.selectedDocument(p.docs.group)
	f := a.scienceBuildFileFor(p, d)
	if f.current != incrementTest {
		t.Fatalf("missing test target: %+v", f)
	}
	// A named console keeps its launcher, even after changing preferences.
	p.science.rSingle = rSessionRecord{id: "2", launcher: launcher}
	p.science.launcher = launcher
	a.settings.Science.Rscript = filepath.Join(t.TempDir(), "missing-Rscript")
	if a.scienceBuildLauncher(&p.science) != launcher {
		t.Fatal("the selected console lost its interpreter")
	}
	marker := filepath.Join(filepath.Dir(testPath), "running")
	waitForTest := func() {
		t.Helper()
		awaitStateWithin(t, h, 30*time.Second, "testthat reached the cancellable statement", func() bool {
			if op := p.build.operation; op == nil || op.process == nil {
				return p.activeRun() != nil && !p.build.active()
			}
			_, err := os.Stat(marker)
			return err == nil
		})
		if !p.build.active() {
			t.Fatalf("test stopped before reaching its wait: %s", p.activeRun().output.all())
		}
	}
	a.useScienceBuildFile(p, d, f, true)
	waitForTest()
	entry := p.activeRun()
	a.stopRun(p, entry)
	h.awaitWithin(15*time.Second, "Stop ended the test", func() bool { return !p.build.active() })
	h.settleChain()
	if entry.outcome != runStopped {
		t.Fatal("the Run console did not stop the test")
	}
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	entry.restart(a, p)
	waitForTest()
	a.applyProjectTrust(p, false)
	h.awaitWithin(15*time.Second, "revocation stopped the test", func() bool { return !p.build.active() })
	h.settleChain()
	if p.activeRun() == nil || p.activeRun() == entry || p.activeRun().outcome != runStopped {
		t.Fatal("revocation did not stop the test")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(testPath), "finished")); !os.IsNotExist(err) {
		t.Fatal("test continued after cancellation")
	}
}

func TestScienceBuildFileRenvIsolation(t *testing.T) {
	root, launcher := scienceBuildToolFixture(t)
	file, _ := scienceBuildFilePair("tests/testthat/test-score.R")
	req := scienceBuildRequest{task: rBuildTest, language: i18n.English, file: file, pkg: scienceBuildPackage{name: "tinycheck"}}
	lib := t.TempDir()
	env := map[string]string{"R_LIBS": lib}
	script := req.developmentScript(env)
	if env["R_LIBS_USER"] != lib || env["R_LIBS_SITE"] != lib {
		t.Fatal("project library was not isolated")
	}
	out, err := runScienceBuildTestScript(t, root, launcher, script, env)
	if err == nil || !strings.Contains(out, env["OPENIDE_BUILD_TOOL_ERROR"]) || strings.Contains(out, "testthat::test_file()") {
		t.Fatalf("an empty project library fell through to the system library: %v %s", err, out)
	}
}

func TestScienceBuildFileNestedPackage(t *testing.T) {
	root, launcher := scienceBuildToolFixture(t)
	scienceBuildHasDevtools(t, launcher, "testthat")
	description, err := os.ReadFile(filepath.Join(root, "DESCRIPTION"))
	if err != nil {
		t.Fatal(err)
	}
	file, _ := scienceBuildFilePair("tests/testthat/test-score.R")
	for _, dir := range []string{"tests", "tests/testthat"} {
		t.Run(dir, func(t *testing.T) {
			// pkgload searches upward from tests/testthat. The nested
			// descriptor can even advertise the same package and version.
			path := writeScienceBuildFile(t, root, dir+"/DESCRIPTION", string(description))
			for _, target := range []scienceBuildFile{file, {}} {
				req := scienceBuildRequest{task: rBuildTest, language: i18n.English, file: target, pkg: scienceBuildPackage{name: "tinycheck"}}
				env := map[string]string{}
				script := req.developmentScript(env)
				out, err := runScienceBuildTestScript(t, root, launcher, script, env)
				if err == nil || !strings.Contains(out, i18n.Shared(i18n.English, "desktop.science.buildFile.testRoot")) ||
					strings.Contains(out, "testthat::") || strings.Contains(out, "devtools::") {
					t.Fatalf("test execution entered a nested package for %q: %v %s", target.test, err, out)
				}
			}
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func runScienceBuildTestScript(t *testing.T, root, launcher, script string, env map[string]string) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, launcher, "--vanilla", "-e", script)
	cmd.Dir, cmd.Env = root, os.Environ()
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	out, err := cmd.CombinedOutput()
	return string(out), err
}
