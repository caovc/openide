package workbench

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
)

const rWorkspaceText = "desktop.science.rWorkspace."

func openRWorkspacePicker(t *testing.T, h *harness, path string, saving bool, shot func(string)) {
	t.Helper()
	h.app.openToolWindow(itemScienceVariables)
	h.redraw()
	h.settleChain()
	h.clickShared(rWorkspaceText + "menu")
	if shot != nil {
		shot("menu")
	}
	if saving {
		if err := h.driver.QueueSaveFile(path, nil); err != nil {
			t.Fatal(err)
		}
		h.clickShared(rWorkspaceText + "save")
	} else {
		if err := h.driver.QueueOpenFiles([]string{path}, nil); err != nil {
			t.Fatal(err)
		}
		h.clickShared(rWorkspaceText + "open")
	}
	h.settleChain()
}

func previewRWorkspace(t *testing.T, h *harness, path string, shot func(string)) *pluginPrompt {
	t.Helper()
	a := h.app
	openRWorkspacePicker(t, h, path, false, shot)
	if len(a.prompts.queue) != 1 || !strings.Contains(a.prompts.queue[0].text, filepath.Base(path)) || h.focusedName() != h.shared("ui.cancel") {
		t.Fatalf("expected the file warning with Cancel focused, got %d prompts, %q, %v", len(a.prompts.queue), h.focusedName(), noticeTexts(a))
	}
	if shot != nil {
		shot("consent")
	}
	h.clickShared(rWorkspaceText + "preview")
	h.settleChain()
	if len(a.prompts.queue) != 1 || a.prompts.queue[0].title != h.shared(rWorkspaceText+"review") || h.focusedName() != h.shared("ui.cancel") {
		t.Fatalf("expected a preview with Cancel focused, got %d prompts, %q, %v, %s", len(a.prompts.queue), h.focusedName(), noticeTexts(a), a.project.science.console)
	}
	s := &a.project.science
	if s.workspaceFile == nil || !s.rSessionDialogOpen() || a.canSwitchScienceProfile(a.project) || a.addScienceRSession(a.project, "") {
		t.Fatal("a workspace confirmation must reserve its console")
	}
	s.jobs.current = &datasession.ScienceJob{ID: 1, State: "running"}
	if _, ok := s.jobPoll(0); ok {
		t.Fatal("a job poll raced a workspace confirmation")
	}
	if _, ok := s.jobStatusRequest(); ok {
		t.Fatal("a pending workspace allowed a background refresh")
	}
	s.jobs.current = nil
	a.sendScience(a.project, datasession.Request{Op: "objects"})
	if s.busy {
		t.Fatal("a queued catalog action was accepted during preview")
	}
	if shot != nil {
		shot("review")
	}
	return a.prompts.queue[0]
}

func exerciseRWorkspace(t *testing.T, h *harness, shot func(string)) {
	t.Helper()
	prepareScienceObjectsClear(t, h)
	a, p := h.app, h.app.project
	s := &p.science
	client := s.client
	path := filepath.Join(t.TempDir(), "研究 A")
	openRWorkspacePicker(t, h, path, true, nil)
	opts, ok := h.driver.LastSaveFileRequest()
	path += ".RData"
	data, err := os.ReadFile(path)
	if !ok || opts.DefaultExtension != "RData" || err != nil || !bytes.HasPrefix(data, []byte("RDX3\nX\n")) {
		t.Fatalf("did not save real R workspace: %v %v %v %s", opts, err, noticeTexts(a), s.console)
	}
	run := func(code string) {
		t.Helper()
		before := len(s.console)
		a.sendScience(p, datasession.Request{Op: "execute", Code: code})
		h.settleChain()
		if s.busy || s.client != client || len(s.console) <= before || strings.Contains(s.console[before:], "! ") {
			t.Fatalf("R execution failed %s", s.console)
		}
	}
	run("score <- 99; rm(.secret, iris_sample); keep <- TRUE")
	if len(s.objects) != 3 {
		t.Fatalf("global objects: %+v", s.objects)
	}
	prompt := previewRWorkspace(t, h, path, shot)
	if !strings.Contains(prompt.text, ".secret") || !strings.Contains(prompt.text, "score") ||
		!slices.Equal(prompt.actions, []string{h.shared(rWorkspaceText + "add"), h.shared(rWorkspaceText + "replace"), h.shared("ui.cancel")}) ||
		len(s.objects) != 3 {
		t.Fatalf("workspace preview merged, missed hidden names or lost safe actions: %v", prompt)
	}
	h.key(gfx.KeyEnter)
	h.settleChain()
	if s.workspaceFile != nil || s.rSessionDialogOpen() || len(a.prompts.queue) != 0 || len(s.objects) != 3 {
		t.Fatal("Enter imported an unconfirmed file")
	}
	if shot != nil {
		return
	}

	// Attach an independent table so a confirmed merge has to invalidate
	// it, even though the saved image contains no binding named keepTable.
	run("keepTable <- data.frame(value=score); View(keepTable)")
	tab := s.tables.recent
	if tab == nil || tab.grid.stale {
		t.Fatal("expected a fresh named page")
	}
	previewRWorkspace(t, h, path, nil)
	if tab.grid.stale {
		t.Fatal("a preview changed an existing table")
	}
	h.clickShared(rWorkspaceText + "add")
	h.settleChain()
	if !tab.grid.stale || len(s.objects) != 6 {
		t.Fatalf("did not invalidate the named page or import both new objects: %d", len(s.objects))
	}
	run("stopifnot(score == 99, keep, .secret, nrow(iris_sample) == 4, keepTable$value == 99)")
	run("rm(.secret)")
	previewRWorkspace(t, h, path, nil)
	h.clickShared(rWorkspaceText + "replace")
	h.settleChain()
	run("stopifnot(score == 42, keep, .secret, keepTable$value == 99)")
	run("rm(.secret); score <- 7; lockBinding('score', .GlobalEnv)")
	prompt = previewRWorkspace(t, h, path, nil)
	if !slices.Equal(prompt.actions, []string{h.shared(rWorkspaceText + "add"), h.shared("ui.cancel")}) {
		t.Fatalf("offered to replace a protected target: %v", prompt.actions)
	}
	h.clickShared(rWorkspaceText + "add")
	h.settleChain()
	run("stopifnot(score==7, .secret, bindingIsLocked('score',.GlobalEnv))")
	if s.client != client || s.panels.prompt.Text() != "draft <- 42" {
		t.Fatal("the running session or console draft changed")
	}
}

func TestScienceRWorkspaceFile(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("requires Ark")
	}
	h, _ := scienceConsoleHarness(t)
	exerciseRWorkspace(t, h, nil)
}

func TestScienceRWorkspacePickerGuards(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("requires Ark")
	}
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	if a.canUseRWorkspace(p) {
		t.Fatal("workspace files offered before starting an interpreter")
	}
	prepareScienceObjectsClear(t, h)
	choose := func(i18n.Language, bool) (string, error) { t.Fatal("unexpected native picker"); return "", nil }
	s.panels.objects.workspaceBlocked = true
	a.chooseRWorkspace(p, true, choose)
	if !slices.Contains(noticeTexts(a), h.shared(rWorkspaceText+"private")) {
		t.Fatal("missing explanation for blocked save")
	}
	s.panels.objects.workspaceBlocked = false
	s.panels.objects.environment = "package:stats"
	a.chooseRWorkspace(p, true, choose)
	s.panels.objects.environment = ""
	n := len(noticeTexts(a))
	a.chooseRWorkspace(p, false, func(i18n.Language, bool) (string, error) { return "", app.ErrCanceled })
	h.settleChain()
	if len(noticeTexts(a)) != n || len(a.prompts.queue) != 0 {
		t.Fatal("canceling the file picker raised an error or confirmation")
	}
	path := filepath.Join(t.TempDir(), "cancel.RData")
	a.chooseRWorkspace(p, false, func(i18n.Language, bool) (string, error) { return path, nil })
	h.settleChain()
	if len(a.prompts.queue) != 1 {
		t.Fatal("missing warning")
	}
	p.trust.revision++
	a.answerPrompt(new(0))
	if s.workspaceFile != nil || s.busy || len(a.prompts.queue) > 0 {
		t.Fatal("an expired warning was accepted")
	}
	started, release := make(chan struct{}), make(chan struct{})
	a.chooseRWorkspace(p, true, func(i18n.Language, bool) (string, error) {
		close(started)
		<-release
		return path, nil
	})
	<-started
	s.rGeneration++
	close(release)
	h.settleChain()
	if _, err := os.Stat(path); !os.IsNotExist(err) || s.busy || len(a.prompts.queue) > 0 {
		t.Fatal("a stale chooser reached a different generation")
	}
	if s.workspaceFile != nil {
		t.Fatal("abandoned native picker kept a reservation")
	}
	a.chooseRWorkspace(p, false, func(i18n.Language, bool) (string, error) { return path, nil })
	h.settleChain()
	if len(a.prompts.queue) != 1 {
		t.Fatal("missing second warning")
	}
	question := a.prompts.queue[0]
	a.closeScience(p)
	if s.workspaceFile != nil || len(a.prompts.queue) > 0 {
		t.Fatal("closing the session retained a workspace prompt")
	}
	question.onAnswer(new(0))
	if s.busy || s.client != nil {
		t.Fatal("a delayed answer restarted R")
	}
}

func TestScienceRWorkspaceCatalogRecovery(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("requires Ark")
	}
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	prepareScienceObjectsClear(t, h)
	all := slices.Clone(s.objects)
	compact := slices.Clone(all)
	for i := range compact {
		compact[i].Summary = ""
	}
	v := &s.panels.objects
	apply := func(reply datasession.Response, status string) {
		t.Helper()
		reply.OK = true
		a.receiveScience(p, datasession.Request{Op: "objects"}, reply, nil)
		h.redraw()
		h.settleChain()
		if v.catalogStatus != status || !slices.Equal(s.objects, reply.Objects) || (status == "omitted") == a.canClearScienceObjects(p) {
			t.Fatalf("catalog status %q, %d objects, clear %t", v.catalogStatus, len(s.objects), a.canClearScienceObjects(p))
		}
		for key, expected := range map[string]bool{"compact": status == "compact", "catalogOmitted": status == "omitted"} {
			found := false
			prefix := h.shared(rWorkspaceText + key)
			if chars := []rune(prefix); len(chars) > 12 {
				prefix = string(chars[:12])
			}
			for _, text := range h.driver.Snapshot().Texts {
				if strings.HasPrefix(text.Value, prefix) {
					found = true
				}
			}
			if found != expected {
				t.Fatalf("status %q: %s visible=%t", status, key, found)
			}
		}
	}
	apply(datasession.Response{CatalogStatus: "compact", Objects: compact}, "compact")
	if len(v.indices) != 1 || v.visible(0).item.Name != "iris_sample" {
		t.Fatal("lost filtered table in compact mode")
	}
	apply(datasession.Response{CatalogStatus: "omitted", Objects: []datasession.Object{}}, "omitted")
	a.confirmScienceObjectClear(p)
	if len(a.prompts.queue) != 0 {
		t.Fatal("offered to clear an incomplete listing")
	}
	apply(datasession.Response{Objects: all}, "")
	apply(datasession.Response{Workspace: &datasession.WorkspaceSummary{CatalogOmitted: true}, Objects: []datasession.Object{}}, "omitted")
	apply(datasession.Response{Objects: all}, "")
	if len(v.indices) != 1 || v.visible(0).item.Summary == "" {
		t.Fatal("refresh did not restore matching rows and value previews")
	}
}

func TestScienceRWorkspaceCloseAborted(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("requires Ark")
	}
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	prepareScienceObjectsClear(t, h)
	a.sendScience(p, datasession.Request{Op: "execute", Code: "View(iris_sample)"})
	h.settleChain()
	tab := s.tables.recent
	if tab == nil || tab.grid.stale || len(s.consoleIndex.Members) == 0 {
		t.Fatal("missing initial table or completion state")
	}
	before := len(noticeTexts(a))
	// A project close can be abandoned if a later save fails. The same
	// interpreter must then accept work without showing obsolete prompts.
	for _, op := range []string{"workspacePreview", "workspaceApply"} {
		s.busy, s.workspaceFile = true, &rWorkspaceFile{}
		a.closingProject = true
		r := datasession.Response{OK: true, Workspace: &datasession.WorkspaceSummary{Count: 1}}
		if op == "workspaceApply" {
			r.Workspace.CatalogOmitted = true
			r.Objects = []datasession.Object{}
		}
		a.receiveScience(p, datasession.Request{Op: op, Silent: true}, r, nil)
		a.closingProject = false
		if s.workspaceFile != nil || s.busy || len(a.prompts.queue) != 0 || !a.canUseRWorkspace(p) || len(noticeTexts(a)) != before {
			t.Fatalf("%s kept a reservation or displayed obsolete prompts", op)
		}
		merged := op == "workspaceApply"
		if tab.grid.stale != merged || (len(s.consoleIndex.Members) == 0) != merged {
			t.Fatalf("%s lost the merge state", op)
		}
	}
	a.sendScience(p, datasession.Request{Op: "execute", Code: "cat(54L+4L)"})
	h.settleChain()
	if s.busy || len(s.objects) == 0 || !strings.Contains(s.console, "58") {
		t.Fatal("workspace did not recover after the close was abandoned")
	}
}
