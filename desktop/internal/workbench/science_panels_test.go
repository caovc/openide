package workbench

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/vivaui/viva/gfx"
)

func TestSciencePanelsHistory(t *testing.T) {
	var v sciencePanels
	v.remember("  ")
	v.remember(strings.Repeat("x", 65537))
	if len(v.history) != 0 {
		t.Fatal("recorded empty or oversized input")
	}
	for i := range 105 {
		v.remember(strconv.Itoa(i))
	}
	v.remember("104")
	if len(v.history) != 100 || v.history[0] != "5" {
		t.Fatal("history must be bounded and deduplicated")
	}
	v.prompt.SetText("draft")
	v.recall(100)
	v.recall(101)
	if v.prompt.Text() != "5" {
		t.Fatal("cursor went past oldest entry")
	}
	v.recall(0)
	if v.prompt.Text() != "draft" {
		t.Fatal("lost unsent input")
	}
}

func TestSciencePanelsLinksAndInspection(t *testing.T) {
	a := &App{}
	for _, example := range []struct {
		object datasession.Object
		op     string
	}{
		{datasession.Object{Name: "WORK.数据", Table: true}, "table"},
		{datasession.Object{Name: "plot", Widget: true}, "widget"},
		{datasession.Object{Name: "fit", Type: "lm"}, "inspect"},
	} {
		if req := scienceObjectAction(example.object); req.Op != example.op || req.Name != example.object.Name {
			t.Fatalf("wrong inspection request: %+v", req)
		}
	}
	spans := a.scienceTopicSpans(0, "stats::lm\tFit linear models", nil)
	if len(spans) != 1 || !spans[0].Link || spans[0].Label != "stats::lm" || spans[0].To != len("stats::lm") {
		t.Fatalf("topic missing or includes title: %+v", spans)
	}
	for _, line := range []string{"See stats::lm", "example\tstats::lm", "::lm\texample", "stats::\texample"} {
		if len(a.scienceTopicSpans(0, line, nil)) > 0 {
			t.Fatalf("incorrect link: %q", line)
		}
	}
}

func TestSciencePanelsConsoleInput(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	s := &h.app.project.science

	s.panels.remember("mean(iris$Sepal.Length)")
	h.app.openToolWindow(itemScience)
	h.settleChain()
	h.clickLabeled(h.shared("desktop.science.panels.input"))
	h.typeText("x <- 2")
	h.key(gfx.KeyUp)
	if got := s.panels.prompt.Text(); got != "mean(iris$Sepal.Length)" {
		t.Fatalf("Up did not recall command: %q", got)
	}
	h.key(gfx.KeyDown)
	if got := s.panels.prompt.Text(); got != "x <- 2" {
		t.Fatalf("Down did not restore draft: %q", got)
	}
	if err := h.driver.Key(gfx.KeyEnter, gfx.ModifierShift); err != nil {
		t.Fatal(err)
	}
	h.typeText("print(x)")
	h.key(gfx.KeyUp)
	if got := s.panels.prompt.Text(); got != "x <- 2\nprint(x)" || s.panels.depth != 0 {
		t.Fatalf("Up from second line should navigate the draft: %q", got)
	}
	s.busy = true
	h.key(gfx.KeyEnter)
	s.busy = false
	if got := s.panels.prompt.Text(); got != "x <- 2\nprint(x)" {
		t.Fatalf("busy session consumed input: %q", got)
	}
	h.app.project.trust.codeAllowed.Store(false)
	h.key(gfx.KeyEnter)
	h.settle()
	h.clickShared("desktop.trust.stayInSafeMode")
	h.settle()
	if s.panels.prompt.Text() != "x <- 2\nprint(x)" || s.client != nil || len(s.panels.history) != 1 {
		t.Fatal("declining project trust should leave the draft intact and run nothing")
	}
}

func TestSciencePanelsCatalog(t *testing.T) {
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	s := &h.app.project.science

	s.objects = []datasession.Object{{Name: "a"}, {Name: "cars", Type: "data.frame", Table: true}, {Name: "xy", Widget: true}}
	h.app.openToolWindow(itemScienceVariables)
	h.settleChain()
	h.clickLabeled(h.shared("desktop.science.panels.tablesOnly"))
	if !slices.Equal(s.panels.objects.indices, []int{1}) {
		t.Fatalf("table filter: %v", s.panels.objects.indices)
	}
	h.clickLabeled(h.shared("desktop.science.panels.variables"))
	h.typeText("FRAME")
	if !slices.Equal(s.panels.objects.indices, []int{1}) {
		t.Fatal("class search failed")
	}
	h.typeText("s")
	if len(s.panels.objects.indices) != 0 {
		t.Fatal("stale variable after narrowing query")
	}
}

func TestSciencePanelsRMessagesAndClear(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	s.panels.remember("summary(iris)")
	h.app.receiveScience(h.app.project, datasession.Request{Op: "execute"},
		datasession.Response{Output: "result\n", Log: "warning\n", Diagnostics: "adapter\n", Error: "failed"}, nil)
	h.app.invalidator.Invalidate()
	h.settleChain()
	const want = "result\nwarning\nadapter\n! failed\n"
	if s.console != want || s.panels.console.source != want || h.app.chrome.isOpen(catalogIndex[itemScienceLog]) {
		t.Fatalf("R messages should be displayed once in the console: %q", s.console)
	}
	scienceConsoleChord(t, h, gfx.ModifierControl, 'l')
	if s.console != "" || s.log != "" || s.panels.console.source != "" || !slices.Contains(s.panels.history, "summary(iris)") {
		t.Fatal("clearing the console left messages behind or removed command history")
	}
}

func TestSciencePanelsSASLog(t *testing.T) {
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	p := h.app.project
	s := &p.science
	seedSASLibrary(s)
	h.app.ensureScienceLayout(p)
	h.app.receiveScience(p, datasession.Request{Op: "execute"}, datasession.Response{OK: true, Log: "first\r\nWarning: no data\nlast\n"}, nil)
	if strings.Contains(s.console, "Warning: no data") {
		t.Fatal("SAS log leaked into the console")
	}
	h.app.openToolWindow(itemScienceLog)
	h.app.invalidator.Invalidate()
	h.settleChain()
	h.clickLabeled(h.shared("desktop.science.panels.logSearch"))
	h.typeText("warn")
	if !slices.Equal([]string(s.panels.log.lines), []string{"Warning: no data"}) {
		t.Fatalf("log filter: %q", s.panels.log.lines)
	}
	h.clickLabeled(h.shared("ui.clear"))
	if s.log == "" || len(s.panels.log.lines) == 0 || !s.sasResults.clearPrompt.open {
		t.Fatal("Clear removed the log before a scope was chosen")
	}
	h.clickLabeled(h.shared("desktop.sasResults.clearSession"))
	if s.log != "" || len(s.panels.log.lines) != 0 {
		t.Fatal("Clear left a stale log")
	}
}

func TestSciencePanelsPackageConfirmation(t *testing.T) {
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	s := &h.app.project.science

	s.panels.installer.fetch = scienceInstallFixture
	s.packages = []datasession.Package{{Name: "testpkg", Version: "1.2.3"}}
	h.app.openToolWindow(itemSciencePackages)
	h.settleChain()
	checkAndCancel := func(op, name string) {
		t.Helper()
		h.settleChain()
		if s.busy || s.panels.pending.Op != op || s.panels.pending.Name != name {
			t.Fatalf("expected pending %s %s, got %+v", op, name, s.panels.pending)
		}
		h.click(center(h.popupHit(h.shared("ui.cancel"))))
		if s.busy || s.panels.pending.Op != "" {
			t.Fatalf("cancel did not discard %s", op)
		}
	}
	h.clickLabeled(h.shared("desktop.science.panels.remove"))
	checkAndCancel("remove", "testpkg")
	h.clickLabeled(h.shared("desktop.science.panels.update"))
	checkAndCancel("update", "testpkg")
	h.clickLabeled(h.shared("desktop.science.panels.install"))
	h.clickLabeled(h.shared("desktop.science.panels.packageName"))
	h.typeText("other")
	checkAndCancel("install", "other")
	for _, op := range []string{"renvInit", "renvSnapshot", "renvRestore"} {
		h.clickLabeled(h.shared("desktop.science.panels.renv"))
		title, _ := sciencePackagePrompt(h.app.language(), datasession.Request{Op: op})
		h.click(center(h.popupHit(title)))
		checkAndCancel(op, "")
	}
}
