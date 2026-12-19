package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
)

func showScienceBuild(t *testing.T, h *harness) {
	t.Helper()
	a, p := h.app, h.app.project
	a.openToolWindow(itemBuild)
	h.redraw()
	h.settleChain()
	if p.build.rPackage == nil || p.build.rPackage.pkg.name != "tinycheck" || p.build.active() || p.science.client != nil {
		t.Fatal("expected package detection without starting R or a build")
	}
	if !h.controlNamed(h.shared("desktop.runConfig.newConfigurationEllipsis")) {
		t.Fatal("R package actions displaced generic run configurations")
	}
}

func TestScienceBuildSelectedLauncher(t *testing.T) {
	a := &App{}
	a.settings.Science.Rscript = "configured"
	s := &scienceState{provider: &integrations.R}
	if got := a.scienceBuildLauncher(s); got != "configured" {
		t.Fatalf("idle console used %q", got)
	}
	s.rSingle = rSessionRecord{id: "2", launcher: "second", version: "4.2.2"}
	s.launcher = s.rSingle.launcher
	if got := a.scienceBuildLauncher(s); got != "second" || s.rSingle.version != "4.2.2" {
		t.Fatalf("selected console lost its launch choice or version: %q", got)
	}
	s.launcher, s.rSingle.launcher = "", ""
	if got := a.scienceBuildLauncher(s); got != "" {
		t.Fatalf("overrode automatic discovery with %q", got)
	}
	s.provider, s.launcher = &integrations.SAS, "sas"
	if got := a.scienceBuildLauncher(s); got != "configured" {
		t.Fatalf("non-R launcher %q used by R build", got)
	}
}

func TestScienceBuildPanelAndTrust(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	a.openToolWindow(itemBuild)
	h.redraw()
	h.settleChain()
	source := h.shared("desktop.science.build.source")
	if h.controlNamed(source) {
		t.Fatal("ordinary project has an R package action")
	}
	scienceBuildFixture(t, p.root)
	a.reloadBuildForSavedFile(p, filepath.Join(p.root, "DESCRIPTION"))
	showScienceBuild(t, h)
	p.trust.codeAllowed.Store(false)
	h.clickLabeled(source)
	if !p.trust.asking || len(a.prompts.queue) != 1 || p.build.newest != nil {
		t.Fatal("untrusted package bypassed project trust")
	}
	h.key(gfx.KeyEscape)
	h.settleChain()
	p.trust.codeAllowed.Store(true)
	library := t.TempDir()
	if err := h.driver.QueueOpenDirectory(library, nil); err != nil {
		t.Fatal(err)
	}
	h.clickLabeled(h.shared("desktop.science.build.install"))
	if len(a.prompts.queue) != 1 || !strings.Contains(a.prompts.queue[0].text, library) || h.focusedName() != h.shared("ui.cancel") {
		t.Fatalf("install must show its library and default to Cancel, focus %q", h.focusedName())
	}
	h.key(gfx.KeyEnter)
	h.settleChain()
	if len(a.prompts.queue) != 0 || p.build.newest != nil {
		t.Fatal("Cancel started an installation")
	}
	h.clickLabeled(h.shared("desktop.science.build.document"))
	if len(a.prompts.queue) != 1 {
		t.Fatal("updating package files must require confirmation")
	}
	p.trust.revision++
	yes := 0
	a.answerPrompt(&yes)
	if p.build.newest != nil {
		t.Fatal("confirmation survived a change of trust")
	}
	h.redraw()
	h.clickLabeled(h.shared("desktop.science.build.document"))
	if len(a.prompts.queue) != 1 {
		t.Fatal("missing second document confirmation")
	}
	p.science.rGeneration++
	a.answerPrompt(&yes)
	if p.build.newest != nil {
		t.Fatal("confirmation survived a change of R session")
	}
	if err := os.Remove(filepath.Join(p.root, "DESCRIPTION")); err != nil {
		t.Fatal(err)
	}
	a.reloadBuildSystems(p)
	h.redraw()
	h.settleChain()
	if h.controlNamed(source) {
		t.Fatal("reload retained a removed package")
	}
}

func scienceBuildTestCache(t *testing.T) {
	t.Helper()
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	t.Setenv("HOME", cache)
	t.Setenv("LocalAppData", cache)
}

func runScienceBuildFromPanel(t *testing.T, h *harness) {
	t.Helper()
	p := h.app.project
	h.sendClick(center(h.hitLabeled(h.shared("desktop.science.build.source"))))
	h.awaitWithin(30*time.Second, "R CMD build", func() bool { return p.build.newest != nil && !p.build.active() })
	h.settleChain()
	entry := p.activeRun()
	if entry == nil || entry.outcome != runSucceeded || !strings.Contains(entry.output.all(), "tinycheck_0.1.0.tar.gz") ||
		p.science.client != nil || !h.app.chrome.isOpen(catalogIndex[itemRun]) {
		t.Fatalf("expected successful build in Run without a console session, status %q", p.build.status)
	}
	if _, err := os.Stat(filepath.Join(p.build.rPackage.output, "tinycheck_0.1.0.tar.gz")); err != nil {
		t.Fatal(err)
	}
}

func TestScienceBuildPanelRealRun(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 runs R CMD build")
	}
	scienceBuildTestCache(t)
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	root := t.TempDir()
	scienceBuildFixture(t, root)
	h.open(root)
	showScienceBuild(t, h)
	runScienceBuildFromPanel(t, h)
	p := h.app.project
	first := p.activeRun()
	first.restart(h.app, p)
	h.app.stopBuildOperation(p)
	h.settleChain()
	if p.build.active() || p.activeRun() == first || p.activeRun().outcome != runStopped {
		t.Fatal("stopping the restarted package build did not settle its own Run tab")
	}
}
