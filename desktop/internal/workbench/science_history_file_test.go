package workbench

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/documentio"
	"github.com/caovc/openide/desktop/internal/draftstore"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/caovc/openide/integrations/rcode"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/text"
)

func chooseHistoryFixture(path string) func(i18n.Language, bool) (string, error) {
	return func(i18n.Language, bool) (string, error) { return path, nil }
}

func historyQuestion(t *testing.T, h *harness, saving bool, path string) *pluginPrompt {
	t.Helper()
	a, p := h.app, h.app.project
	a.chooseHistoryFile(p, saving, chooseHistoryFixture(path))
	h.settleChain()
	if len(a.prompts.queue) != 1 || p.science.panels.historyPane.file == nil ||
		a.prompts.queue[0] != p.science.panels.historyPane.file.question || !p.science.rSessionDialogOpen() {
		t.Fatalf("history summary missing, saving %v", saving)
	}
	return a.prompts.queue[0]
}

func TestScienceHistoryFileLoad(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p, v := h.app, h.app.project, &s.panels
	t.Cleanup(func() { a.closeScience(p) })
	path := filepath.Join(p.root, ".Rhistory")
	code := "should_never_run <- 34\n危险 <- c(\n  1L,\n  2L)\n"
	if err := os.WriteFile(path, []byte("old()\n"+code), 0600); err != nil {
		t.Fatal(err)
	}
	v.remember("old()")
	v.prompt.SetText("草稿123")
	v.prompt.Select(2, 2)
	v.recall(1)
	// An empty transcript intentionally drops the last failed expression.
	s.console = "! unresolved()\n"
	h.redraw()
	v.console.failure = &scienceConsoleFailure{code: "unresolved()"}
	v.historyPane.query = "unrelated"
	question := historyQuestion(t, h, false, path)
	if len(v.history) != 1 || strings.Contains(question.text, "should_never_run") || !strings.Contains(question.text, "2") ||
		a.addScienceRSession(p, "") || v.canClearHistory() {
		t.Fatal("preview leaked commands or allowed the session to change")
	}
	a.answerPrompt(nil)
	if s.rSessionDialogOpen() || len(v.history) != 1 || v.prompt.Text() != "old()" {
		t.Fatal("cancel modified history or left the dialog active")
	}
	historyQuestion(t, h, false, path)
	// The choices refer to the already-loaded bytes, even if the file changes.
	if err := os.WriteFile(path, []byte("other()\n"), 0600); err != nil {
		t.Fatal(err)
	}
	yes := 1
	a.answerPrompt(&yes)
	h.redraw()
	want := []string{"old()", "should_never_run <- 34", "危险 <- c(\n  1L,\n  2L)"}
	if !slices.Equal(v.history, want) || v.historyPane.query != "" || len(v.historyPane.depths) != 3 || v.depth != 3 ||
		v.prompt.Text() != "old()" || v.draft != "草稿123" || s.client != nil || s.busy || v.console.failure == nil ||
		v.console.failure.code != "unresolved()" || s.rSessionDialogOpen() {
		t.Fatalf("unexpected import result: depth=%d, history=%q, prompt=%q, draft=%q, failure=%v, connected=%t, busy=%t, modal=%t",
			v.depth, v.history, v.prompt.Text(), v.draft, v.console.failure, s.client != nil, s.busy, s.rSessionDialogOpen())
	}
	v.recall(0)
	if v.prompt.Text() != "草稿123" || v.prompt.GetEditor().Caret() != 2 {
		t.Fatal("lost original draft or caret")
	}
}

func TestScienceHistoryFileSave(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p, v := h.app, h.app.project, &s.panels
	t.Cleanup(func() { a.closeScience(p) })
	v.remember("a <- c(\n 1,2)")
	v.remember("print(a)")
	v.prompt.SetText("DRAFT_PRIVATE")
	s.console = "OUTPUT_PRIVATE"
	v.historyPane.query = "print"
	base := filepath.Join(p.root, "session")
	path := base + ".Rhistory"
	question := historyQuestion(t, h, true, base)
	if strings.Contains(question.text, "a <-") || !strings.Contains(question.text, "session.Rhistory") {
		t.Fatal("unexpected contents in export confirmation")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("wrote before explicit approval")
	}
	yes := 1
	a.answerPrompt(&yes)
	h.settleChain()
	result, err := os.ReadFile(path)
	if err != nil || string(result) != "a <- c(\n 1,2)\nprint(a)\n" || s.rSessionDialogOpen() || s.client != nil {
		t.Fatalf("export was not restricted to submitted commands: %v", err)
	}
	v.remember("tail(a)")
	question = historyQuestion(t, h, true, path)
	if !strings.Contains(question.text, h.shared("desktop.science.history.overwrite")) {
		t.Fatal("replacement was not disclosed")
	}
	a.answerPrompt(nil)
	if got, _ := os.ReadFile(path); string(got) != string(result) {
		t.Fatal("cancel overwrote the file")
	}
	historyQuestion(t, h, true, path)
	if err := os.WriteFile(path, []byte("external\n"), 0600); err != nil {
		t.Fatal(err)
	}
	a.answerPrompt(&yes)
	h.settleChain()
	if got, _ := os.ReadFile(path); string(got) != "external\n" || s.rSessionDialogOpen() {
		t.Fatal("lost an external change")
	}
	historyQuestion(t, h, true, path)
	a.answerPrompt(&yes)
	h.settleChain()
	if got, _ := os.ReadFile(path); string(got) != string(result)+"tail(a)\n" {
		t.Fatal("guarded replacement failed")
	}
}

func TestScienceHistoryFileBoundaries(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{".Rprofile", "test.R", "project.Rproj", "x.Rhistory.R", "dir\nname.Rhistory"} {
		if _, err := prepareHistoryFile(filepath.Join(root, name), []string{"a()"}, true); !errors.Is(err, rcode.ErrHistoryText) {
			t.Fatalf("unexpected destination allowed: %q", name)
		}
	}
	path := filepath.Join(root, ".Rhistory")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	data, err := prepareHistoryFile(path, []string{"a()"}, true)
	if err != nil || data.expected == nil {
		t.Fatal("empty file misclassified as missing")
	}
	if err := os.WriteFile(path, []byte("a()\n\x1b"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := prepareHistoryFile(path, nil, false); !errors.Is(err, rcode.ErrHistoryText) {
		t.Fatal("control bytes imported")
	}
	if err := os.Truncate(path, rcode.MaxHistoryFile+1); err != nil {
		t.Fatal(err)
	}
	if _, err := prepareHistoryFile(path, nil, false); !errors.Is(err, documentio.ErrTooLarge) {
		t.Fatal("large file imported")
	}
	link := filepath.Join(root, "link.Rhistory")
	if os.Symlink(path, link) == nil {
		for _, saving := range []bool{true, false} {
			if _, err := prepareHistoryFile(link, []string{"x"}, saving); err == nil {
				t.Fatal("followed link")
			}
		}
	}
}

func TestScienceHistoryFileRecoverableDraft(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	s.panels.remember("value <- 1")
	path := filepath.Join(p.root, "test.Rhistory")
	if err := os.WriteFile(path, []byte("disk\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if a.recovery == nil {
		t.Fatal("draft store unavailable")
	}
	if err := a.recovery.store.Save(draftstore.Entry{Root: p.root, Path: path, Name: "test.Rhistory", BaseHash: draftstore.Hash([]byte("disk\n")), Text: "unsaved()"}); err != nil {
		t.Fatal(err)
	}
	historyQuestion(t, h, true, path)
	yes := 1
	a.answerPrompt(&yes)
	h.settleChain()
	if got, _ := os.ReadFile(path); string(got) != "disk\n" {
		t.Fatal("overwrote file with recoverable draft")
	}
	if draft, ok, err := a.recovery.store.Load(p.root, path); err != nil || !ok || draft.Text != "unsaved()" {
		t.Fatal("damaged recoverable draft")
	}
}

func TestScienceHistoryFileRejectStale(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p, v := h.app, h.app.project, &s.panels
	t.Cleanup(func() { a.closeScience(p) })
	path := filepath.Join(p.root, "test.Rhistory")
	if err := os.WriteFile(path, []byte("before()\n"), 0600); err != nil {
		t.Fatal(err)
	}
	v.remember("original()")
	yes := 1
	historyQuestion(t, h, false, path)
	v.remember("new()")
	a.answerPrompt(&yes)
	if !slices.Equal(v.history, []string{"original()", "new()"}) || s.rSessionDialogOpen() {
		t.Fatal("import used changed history")
	}
	historyQuestion(t, h, true, path)
	q := a.prompts.queue[0]
	a.restartActiveRSession(p, nil)
	q.onAnswer(&yes)
	h.settleChain()
	if len(a.prompts.queue) != 0 || s.rSessionDialogOpen() || len(v.history) != 0 {
		t.Fatal("old session's approval survived restart")
	}
	v.remember("another()")
	historyQuestion(t, h, true, path)
	a.applyProjectTrust(p, false)
	h.settleChain()
	if got, _ := os.ReadFile(path); string(got) != "before()\n" || s.rSessionDialogOpen() || len(a.prompts.queue) != 0 {
		t.Fatal("revocation left consent or changed a file")
	}
}

func TestScienceHistoryFileLifecycle(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p, v := h.app, h.app.project, &s.panels
	t.Cleanup(func() { a.closeScience(p) })
	path := filepath.Join(p.root, "test.Rhistory")
	v.remember("x")
	v.prompt.GetEditor().SetMarkedText("编", text.Range{})
	a.chooseHistoryFile(p, true, chooseHistoryFixture(path))
	if v.historyPane.file != nil {
		t.Fatal("composition did not block save")
	}
	v.prompt.GetEditor().CancelComposition()
	a.chooseHistoryFile(p, false, func(i18n.Language, bool) (string, error) { return "", app.ErrCanceled })
	h.settleChain()
	if s.rSessionDialogOpen() || len(a.prompts.queue) != 0 {
		t.Fatal("canceling native chooser left dialog open")
	}
	started, release := make(chan struct{}), make(chan struct{})
	a.chooseHistoryFile(p, true, func(i18n.Language, bool) (string, error) {
		close(started)
		<-release
		return path, nil
	})
	if v.historyPane.file == nil {
		t.Fatal("save was not offered")
	}
	<-started
	a.closeScience(p)
	close(release)
	h.settleChain()
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) || s.rSessionDialogOpen() || len(a.prompts.queue) != 0 {
		t.Fatal("a closed session wrote commands or asked for confirmation")
	}
}

func TestScienceHistoryFileRollover(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p, v := h.app, h.app.project, &s.panels
	t.Cleanup(func() { a.closeScience(p) })
	path := filepath.Join(p.root, "roll.Rhistory")
	var source strings.Builder
	for i := range 120 {
		source.WriteString("x <- " + strconv.Itoa(i) + "\n")
	}
	if err := os.WriteFile(path, []byte(source.String()), 0600); err != nil {
		t.Fatal(err)
	}
	v.remember("old()")
	v.prompt.SetText("unsent")
	v.recall(1)
	q := historyQuestion(t, h, false, path)
	if !strings.Contains(q.text, "100") || !strings.Contains(q.text, "20") {
		t.Fatal("missing rollover notice")
	}
	yes := 1
	a.answerPrompt(&yes)
	if len(v.history) != 100 || v.history[0] != "x <- 20" || v.history[99] != "x <- 119" || v.depth != 101 || v.prompt.Text() != "old()" {
		t.Fatal("rollover changed current line or lost tail")
	}
	v.recall(v.depth - 1)
	if v.prompt.Text() != "x <- 20" {
		t.Fatal("rollover skipped oldest remaining command")
	}
	v.recall(0)
	if v.prompt.Text() != "unsent" {
		t.Fatal("rollover lost draft")
	}
	v.historyPane.filter(v.history)
	// A command selected before a layout change cannot run in SAS.
	p.scienceLayout.profile = &integrations.SAS
	a.runSelectedHistory(p, s.rGeneration, 1, v.history[99])
	if s.client != nil || len(a.prompts.queue) != 0 {
		t.Fatal("R history started a different runtime")
	}
}

func TestScienceHistoryFileToolbar(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p, v := h.app, h.app.project, &s.panels
	t.Cleanup(func() { a.closeScience(p) })
	path := filepath.Join(p.root, ".Rhistory")
	if err := os.WriteFile(path, []byte("x <- c(\n  42, 1)\nprint(x)\n"), 0600); err != nil {
		t.Fatal(err)
	}
	v.remember("previous()")
	v.prompt.SetText("草稿")
	a.selectScienceTool(p, itemScienceHistory)
	h.redraw()
	h.settleChain()
	if err := h.driver.QueueOpenFiles([]string{path}, nil); err != nil {
		t.Fatal(err)
	}
	h.clickShared("desktop.science.history.loadFile")
	h.settleChain()
	if len(v.history) != 1 || len(a.prompts.queue) != 1 {
		t.Fatal("load button did not wait for confirmation")
	}
	h.clickShared("desktop.science.history.merge")
	h.settleChain()
	if !slices.Equal(v.history, []string{"previous()", "x <- c(\n  42, 1)", "print(x)"}) || v.historyPane.preview.source != "print(x)" {
		t.Fatalf("loaded %q, preview %q", v.history, v.historyPane.preview.source)
	}
	h.click(center(h.hit(v.historyPane.list.RowID(1))))
	h.settleChain()
	to := filepath.Join(p.root, "导出.Rhistory")
	if err := h.driver.QueueSaveFile(to, nil); err != nil {
		t.Fatal(err)
	}
	h.clickShared("desktop.science.history.saveFile")
	h.settleChain()
	if _, err := os.Stat(to); !errors.Is(err, os.ErrNotExist) || len(a.prompts.queue) != 1 {
		t.Fatal("save button did not wait for confirmation")
	}
	h.clickShared("desktop.science.history.save")
	h.settleChain()
	if b, err := os.ReadFile(to); err != nil || string(b) != "previous()\nx <- c(\n  42, 1)\nprint(x)\n" {
		t.Fatalf("saved %q, %v", b, err)
	}
	if v.prompt.Text() != "草稿" || v.historyPane.preview.source != v.history[1] ||
		s.busy || s.client != nil || s.rSessionDialogOpen() {
		t.Fatal("history transfer changed the selection, draft or session")
	}
}

func TestScienceHistoryFileTrustTarget(t *testing.T) {
	for _, stale := range []string{"session", "selection"} {
		t.Run(stale, func(t *testing.T) {
			h := trustHarness(t)
			dir := trustFolder(t, "history")
			openAsking(t, h, dir)
			h.clickShared("desktop.trust.previewSafeMode")
			awaitOpened(t, h, dir)
			a, p := h.app, h.app.project
			t.Cleanup(func() { a.closeScience(p) })
			a.settings.Science.DisableRAutoStart = true
			v := &p.science.panels
			v.remember("previous()")
			v.remember("print(42)")
			a.selectScienceTool(p, itemScienceHistory)
			h.redraw()
			h.settleChain()
			h.clickShared("desktop.science.history.run")
			h.settleChain()
			if !p.trust.asking || len(a.prompts.queue) != 1 || p.science.client != nil {
				t.Fatal("running history bypassed trust")
			}
			if stale == "session" {
				p.science.rGeneration++
			} else {
				v.historyPane.list.Select(1)
			}
			h.redraw()
			h.clickShared("desktop.trust.trustProject")
			awaitStateWithin(t, h, 10*time.Second, "project trust", func() bool { return !p.safeMode() })
			h.settleChain()
			if p.science.client != nil || p.science.busy || !a.chrome.isOpen(catalogIndex[itemScienceHistory]) || len(v.history) != 2 {
				t.Fatalf("ran a history command after a change of %s", stale)
			}
		})
	}
}
