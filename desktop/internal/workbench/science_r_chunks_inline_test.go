package workbench

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/editorview"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
)

func TestScienceRChunkInlineSnippet(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"  \r\n[1] 42\r\n", "[1] 42"},
		{"[1] 1\t2\n[2] 3\n", "[1] 1 2…"},
		{"\x1b[35m报告\x1b[0m", "报告"},
		{"\x1b]8;;https://example.org\x07link\x1b]8;;\x07", ""},
		{"\u202ehidden", ""},
		{"invalid\xff", ""},
		{strings.Repeat("多", 512), strings.Repeat("多", scienceRInlineRunes) + "…"},
	} {
		got := scienceRChunkSnippet(datasession.Response{OK: true, Output: tc.input})
		if got != tc.want {
			t.Fatalf("unexpected virtual text %q, want %q", got, tc.want)
		}
	}
	if got := scienceRChunkSnippet(datasession.Response{Output: "[1] 1", Error: "calculation failed"}); got != "calculation failed" {
		t.Fatalf("a failed chunk displayed earlier output: %q", got)
	}
}

func TestScienceRChunkInlineLifecycle(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a := h.app
	a.settings.DisableAutoSave = true
	p, d := openSyncDocumentText(t, h, a.project.root, "results.qmd", historyReport)
	a.showScienceSessionProfile(p, &integrations.R)
	if !a.selectScienceRDocumentSession(p, d) {
		t.Fatal("missing document session")
	}
	s := &p.science
	client := datasession.New(p.ctx, &integrations.R, p.root)
	s.client = client
	t.Cleanup(func() { a.closeScience(p) })
	v := &scienceRChunks{path: d.path, revision: d.view.Revision(), documentID: d.id, owner: client}
	d.rChunks = v
	lang := a.language()
	first := datasession.RChunk{Line: 1, EndLine: 5, Code: "#| label: petals\nx <- c(2, 4, 6)\nplot(x)"}
	second := datasession.RChunk{Line: 7, EndLine: 9, Code: "stop('missing species')"}
	at := strings.Index(historyReport, "End")
	focusRScript(t, h, d, at)
	v.beginChunkOutput(11)
	a.storeScienceRChunkResult(v, first, datasession.Response{OK: true, Output: "[1] 4", Plots: []string{"petals.png"}})
	a.storeScienceRChunkResult(v, second, datasession.Response{Error: "missing species"})
	notes := a.scienceRChunkAnnotations(p, d)
	if notes == nil || a.scienceRChunkAnnotations(p, d) != notes {
		t.Fatal("results did not produce a stable annotation set")
	}
	want := i18n.SharedFormat(lang, "desktop.science.chunkInline.plots", map[string]string{"count": "1"}) + " · [1] 4"
	if note := v.history.items[0].inlineNote(lang); note.Line != 4 || note.Text != want {
		t.Fatalf("unexpected plot summary: line=%d text=%q", note.Line, note.Text)
	}
	if note := v.history.items[1].inlineNote(lang); note.Line != 8 || note.Text != "missing species" {
		t.Fatalf("unexpected error summary: line=%d text=%q", note.Line, note.Text)
	}
	h.redraw()
	if _, caret := d.view.SelectionOffsets(); caret != at || d.dirty() || !d.view.Owns(h.driver.Snapshot().Focused) || documentText(d) != historyReport {
		t.Fatal("adding annotations moved focus or changed the source")
	}
	if !a.switchScienceRSession(p, 0) || a.scienceRChunkAnnotations(p, d) != nil {
		t.Fatal("the previous session's inline results appeared in a different console")
	}
	if !a.switchScienceRSession(p, 1) || a.scienceRChunkAnnotations(p, d) != notes {
		t.Fatal("returning to the paired console lost its inline results")
	}
	v.clearChunkOutput(first.Line, h.shared("desktop.science.truncated"))
	if got := a.scienceRChunkAnnotations(p, d); got == nil || got == notes {
		t.Fatal("clearing one output failed to refresh the remaining note")
	}
	v.run = &scienceRChunkRun{chunks: []datasession.RChunk{second}}
	if a.scienceRChunkAnnotations(p, d) != nil {
		t.Fatal("a running chunk still showed its previous result")
	}
	v.run = nil
	a.storeScienceRChunkResult(v, second, datasession.Response{Interrupted: true, Error: "cancelled", Output: "partial"})
	if got := v.history.items[0].inlineNote(lang); got.Text != h.shared("desktop.science.chunkInline.interrupted") ||
		a.scienceRChunkAnnotations(p, d) == nil {
		t.Fatal("an interruption looked like a completed result")
	}
	if err := d.view.ApplyEdits([]editorview.TextEdit{{Text: "preface\n"}}); err != nil {
		t.Fatal(err)
	}
	if a.scienceRChunkAnnotations(p, d) != nil || len(v.history.items) != 1 {
		t.Fatal("an edit retained stale line numbers or discarded readable history")
	}
	v.clear()
	if v.history.inline != nil || len(v.history.items) != 0 {
		t.Fatal("clear all retained a result")
	}
}

func TestScienceRChunkInlineInterruptSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" || runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("OPENIDE_TEST_R=1 verifies interruption of a live R document")
	}
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a := h.app
	root := a.project.root
	marker := filepath.Join(root, "entered")
	report := "```{r setup}\nx <- 40L\n```\n\n" +
		"```{r wait}\nfile.create(" + strconv.Quote(filepath.ToSlash(marker)) + ")\nSys.sleep(60)\n```\n\n" +
		"```{r later}\nprint(x + 2L)\n```\n"
	p, d := openSyncDocumentText(t, h, root, "interrupt.qmd", report)
	t.Cleanup(func() { a.closeScience(p) })
	focusRScript(t, h, d, 0)
	a.startScienceRChunks(p, d, "chunksAll")
	awaitStateWithin(t, h, 30*time.Second, "the second R chunk to start", func() bool {
		_, err := os.Stat(marker)
		return err == nil
	})
	v, client := d.rChunks, p.science.client
	if client == nil || p.science.interrupt == nil || v == nil || v.run == nil || a.scienceRChunkAnnotations(p, d) == nil {
		t.Fatal("a running chunk lost the setup result or the interrupt action")
	}
	h.frames()
	h.sendNamed(h.shared("desktop.science.interrupt"))
	awaitStateWithin(t, h, 15*time.Second, "interrupted batch", func() bool { return !p.science.busy && v.run == nil })
	if len(v.history.items) != 2 || !v.history.items[1].interrupted ||
		v.history.items[1].inlineNote(a.language()).Text != h.shared("desktop.science.chunkInline.interrupted") {
		t.Fatal("an interrupt continued the batch or lost its inline status")
	}
	// Select the next block deliberately. The interruption has already
	// settled, so drive a paint for this direct selection change. The
	// toolbar click itself must return keyboard focus to the editor.
	next := strings.Index(report, "print(")
	d.view.SetSelection(next, next)
	h.redraw()
	h.clickLabeled(h.shared("desktop.science.chunk.current"))
	h.settleChain()
	if _, caret := d.view.SelectionOffsets(); client != p.science.client || len(v.history.items) != 3 ||
		v.history.items[2].summary != "[1] 42" || d.dirty() || caret != next || !d.view.Owns(h.driver.Snapshot().Focused) {
		t.Fatalf("the following run lost the session, its output or source focus: %.500s", p.science.console)
	}
}
