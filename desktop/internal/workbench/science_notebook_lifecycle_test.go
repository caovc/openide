package workbench

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/rnotebook"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestScienceNotebookDuplicateSource(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	a.settings.DisableAutoSave = true
	const cell = `{"cell_type":"code","metadata":{},"source":[],"execution_count":null,"outputs":[]}`
	_, d := openSyncDocumentText(t, h, p.root, "old.ipynb", `{"nbformat":4,"nbformat_minor":4,"metadata":{"language_info":{"name":"R"}},"cells":[`+cell+","+cell+`]}`)
	h.settleChain()
	v := d.rNotebook
	if v == nil || !v.selected() {
		t.Fatal("missing legacy cell")
	}
	a.editNotebook(p, d, v, notebookDown)
	h.settleChain()
	if !v.selected() || v.index != 1 || d.dirty() {
		t.Fatal("moving two identical cells lost the notebook")
	}
	v.editor.SetText(strings.Repeat("a", rnotebook.MaxSource+1))
	if a.flushNotebook(p, d, v) || d.dirty() || v.editor.Text() != "" {
		t.Fatal("oversize paste leaked to the JSON editor")
	}
}

func TestScienceNotebookLateResults(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	a.settings.DisableAutoSave = true
	_, d := openSyncDocumentText(t, h, p.root, "turn.ipynb", notebookExample)
	h.settleChain()
	v := d.rNotebook
	if v == nil || !v.selected() {
		t.Fatal("missing notebook")
	}
	v.showCell(a.language(), 1, false)
	a.showScienceSessionProfile(p, &integrations.R)
	if !a.selectScienceRDocumentSession(p, d) {
		t.Fatal("missing dedicated session")
	}
	client := datasession.New(p.ctx, &integrations.R, p.root)
	p.science.client = client
	t.Cleanup(func() { a.closeScience(p) })
	arm := func() datasession.Request {
		t.Helper()
		run := &notebookExecution{book: v.book, document: d, path: d.path, revision: v.revision, client: client, index: 1,
			token: notebookSequence.Add(1), trust: p.trust.revision, generation: p.science.rGeneration,
			count: 8, advance: true}
		v.run = run
		return datasession.Request{Op: "execute", ChunkDocument: d.id, NotebookToken: run.token}
	}
	reply := datasession.Response{OK: true, Output: "safe result\n"}
	req := arm()
	a.receiveNotebook(p, client, req, reply, nil)
	v.editor.SetText("edited just before the callback")
	a.wait()
	h.settleChain()
	if v.run != nil || v.book.Cells[1].Executed || !strings.HasPrefix(v.book.Cells[1].Source, "edited") {
		t.Fatalf("after a late reply: pending=%t, executed=%t, source=%q", v.run != nil, v.book.Cells[1].Executed, v.book.Cells[1].Source)
	}
	a.saveDocument(p, d.id)
	h.settleChain()
	old := req
	req = arm()
	a.receiveNotebook(p, client, old, reply, nil)
	if v.run == nil || v.run.token != req.NotebookToken {
		t.Fatal("a stale execution retired the latest request")
	}
	if !a.confirmRDocumentClose(p, d) || !d.rSessionClosing {
		t.Fatal("missing close prompt")
	}
	a.receiveNotebook(p, client, req, reply, nil)
	h.settleChain()
	if v.run == nil || v.run.pending == nil || d.dirty() {
		t.Fatal("reply mutated the notebook during close confirmation")
	}
	back := len(a.prompts.queue[0].actions) - 1
	a.answerPrompt(&back)
	h.settleChain()
	if v.run != nil || v.index != 1 || v.book.Cells[1].Count != 8 || !strings.Contains(v.output.result, "safe result") || !d.dirty() {
		t.Fatal("return from close dropped the completed cell or ran the next one")
	}
	req = arm()
	a.receiveNotebook(p, client, req, datasession.Response{OK: true, Output: "wrong"}, nil)
	p.trust.revision++
	h.settleChain()
	if v.run != nil || strings.Contains(v.output.result, "wrong") {
		t.Fatal("output crossed a change in trust")
	}
}

func TestScienceNotebookKeyboardArk(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" || os.Getenv("OPENIDE_TEST_ARK_ADAPTER") == "" {
		t.Skip("set OPENIDE_TEST_R and OPENIDE_TEST_ARK_ADAPTER")
	}
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	a.settings.DisableAutoSave = true
	t.Cleanup(func() { a.closeScience(p) })
	_, d := openSyncDocumentText(t, h, p.root, "keys.ipynb", notebookExample)
	h.settleChain()
	v := d.rNotebook
	if v == nil || !v.selected() {
		t.Fatal("missing notebook")
	}
	d.rSessionMode = rDocumentUseCurrent
	v.focus = true
	h.redraw()
	key := func(mods gfx.Modifiers) {
		t.Helper()
		if err := h.driver.Key(gfx.KeyEnter, mods); err != nil {
			t.Fatal(err)
		}
	}
	key(ui.Shift)
	h.settleChain()
	if v.index != 1 || s.client != nil {
		t.Fatalf("Markdown advance: index=%d", v.index)
	}
	key(ui.Primary)
	awaitStateWithin(t, h, 35*time.Second, "run in place", func() bool { return v.run == nil && !s.busy })
	h.settleChain()
	if v.index != 1 || v.book.Cells[1].Count != 1 || !strings.Contains(v.output.result, "first=41") || len(s.rSessions) != 0 {
		t.Fatalf("primary Enter: index=%d, %.400s", v.index, s.console)
	}
	v.editor.SetText("x <- x+1L; cat('next=',x,sep='')")
	v.focus = true
	h.redraw()
	key(ui.Shift)
	awaitStateWithin(t, h, 30*time.Second, "run and advance", func() bool { return v.run == nil && !s.busy })
	h.settleChain()
	if v.index != 2 || v.book.Cells[1].Count != 2 || !strings.Contains(v.book.Cells[1].Outputs[0].Text, "next=42") {
		t.Fatalf("advance: index=%d, %.400s", v.index, s.console)
	}
	v.showCell(a.language(), 3, true)
	v.editor.SetText("cat(readline('Name? '))")
	h.redraw()
	key(ui.Primary)
	awaitStateWithin(t, h, 30*time.Second, "interactive notebook", func() bool { return !s.busy || s.live != nil && s.live.input != nil })
	if !s.busy || s.live == nil || s.live.input == nil || v.run == nil || v.run.interrupt == nil {
		t.Fatal("no interactive cell or stop handle")
	}
	input := s.live.input
	v.editor.SetText("newer <- 1L")
	if !a.flushNotebook(p, d, v) {
		t.Fatal("editor is not writable while executing")
	}
	input.field.SetText("stale answer")
	a.sendRInput(p, input)
	awaitStateWithin(t, h, 30*time.Second, "interactive notebook completion", func() bool { return v.run == nil && !s.busy })
	h.settleChain()
	if v.book.Cells[3].Executed || v.editor.Text() != "newer <- 1L" || !strings.Contains(s.console, "stale answer") {
		t.Fatal("stale interactive answer was saved or lost from the console")
	}
}
