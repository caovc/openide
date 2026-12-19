package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/editorview"
	"github.com/caovc/openide/integrations"
)

const pairedDocumentSource = "# Report\n\n```{r}\n42\n```\n"

func TestScienceRDocumentNotebookUsesSnapshot(t *testing.T) {
	h, _ := scienceConsoleHarness(t)
	for _, ext := range []string{".qmd", ".Rmd", ".ipynb"} {
		file := "report" + ext
		p, d := openSyncDocumentText(t, h, h.app.project.root, file, "{}")
		want := ""
		if ext == ".ipynb" {
			want = file
		}
		d.saving = true
		if got := savedRDocumentPath(p, d); got != want {
			t.Fatalf("saving %s: path %q, want %q", file, got, want)
		}
		d.saving = false
		if err := d.view.ApplyEdits([]editorview.TextEdit{{Range: editorview.Range{Start: 1, End: 1}, Text: " "}}); err != nil {
			t.Fatal(err)
		}
		if !d.dirty() || savedRDocumentPath(p, d) != want {
			t.Fatalf("wrong snapshot policy for %s", file)
		}
		d.saving = true
		if got := savedRDocumentPath(p, d); got != want {
			t.Fatalf("saving edited %s: path %q, want %q", file, got, want)
		}
		d.saving, d.conflicted = false, true
		if savedRDocumentPath(p, d) != "" {
			t.Fatal("accepted a document with a conflict")
		}
		d.conflicted = false
	}
}

func TestScienceRDocumentSessionPicker(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a := h.app
	p, d := openSyncDocumentText(t, h, a.project.root, "study.qmd", pairedDocumentSource)
	t.Cleanup(func() { a.closeScience(p) })
	h.redraw()
	automatic := h.shared("desktop.science.document.new")
	first := h.format("desktop.science.session.name", map[string]string{"index": "1"})
	current := h.format("desktop.science.document.current", map[string]string{"session": first})
	h.clickLabeled(automatic)
	h.popupClick(current)
	h.redraw()
	if d.usesDedicatedR() || !h.controlNamed(current) || s.client != nil || len(s.rSessions) != 0 {
		t.Fatal("choosing the current console started a process or did not change the execution target")
	}
	h.clickLabeled(current)
	h.popupClick(automatic)
	h.redraw()
	p.trust.codeAllowed.Store(false)
	if !d.usesDedicatedR() || a.selectScienceRDocumentSession(p, d) || len(s.rSessions) != 0 || s.client != nil {
		t.Fatal("untrusted document obtained an R session")
	}
	p.trust.codeAllowed.Store(true)
	a.showScienceSessionProfile(p, &integrations.R)
	for i := 1; i < rSessionLimit; i++ {
		if !a.addScienceRSession(p, "") {
			t.Fatal("failed to prepare manual consoles")
		}
	}
	s.panels.prompt.SetText("unfinished")
	if a.selectScienceRDocumentSession(p, d) || len(s.rSessions) != rSessionLimit || s.rDocumentRecord(d) != nil || s.panels.prompt.Text() != "unfinished" {
		t.Fatal("an exhausted session pool must not run in the active workspace")
	}
}

func pairedRDocumentHarness(t *testing.T) (*harness, *document, *datasession.Client) {
	t.Helper()
	h, s := scienceConsoleHarness(t)
	a := h.app
	p, d := openSyncDocumentText(t, h, a.project.root, "report.qmd", pairedDocumentSource)
	t.Cleanup(func() { a.closeScience(p) })
	a.showScienceSessionProfile(p, &integrations.R)
	if !a.selectScienceRDocumentSession(p, d) || s.rDocumentRecord(d) == nil {
		t.Fatal("missing paired session")
	}
	client := datasession.New(p.ctx, &integrations.R, p.root)
	s.client = client
	return h, d, client
}

func TestScienceRDocumentSessionCloseGuards(t *testing.T) {
	h, d, client := pairedRDocumentHarness(t)
	a, p := h.app, h.app.project
	s := &p.science
	before, after := d.path, filepath.Join(p.root, "renamed.qmd")
	if err := os.Rename(before, after); err != nil {
		t.Fatal(err)
	}
	a.moveOpenDocuments(p, before, after)
	h.settleChain()
	if s.rDocumentRecord(d).document.path != "renamed.qmd" {
		t.Fatal("session retained the former document name")
	}
	// A running background job can outlive a tab, but this prompt must
	// not terminate its kernel.
	s.jobs.current = &datasession.ScienceJob{ID: 1, State: "running", Alive: true}
	s.jobs.paused = true
	a.closeDocument(p, d.id)
	h.settleChain()
	if len(a.prompts.queue) != 1 || len(a.prompts.queue[0].actions) != 2 ||
		a.prompts.queue[0].actions[0] != h.shared("desktop.science.document.keep") ||
		!strings.Contains(a.prompts.queue[0].text, "renamed.qmd") {
		t.Fatal("running job offered a destructive close or lost the renamed path")
	}
	back := 1
	a.answerPrompt(&back)
	if p.docs.find(d.id) != d || client.ArtifactContext().Err() != nil || d.rSessionClosing {
		t.Fatal("returning to a busy document closed the document or its process")
	}
	s.jobs = scienceJobs{}
	a.closeDocument(p, d.id)
	h.settleChain()
	if len(a.prompts.queue) != 1 || len(a.prompts.queue[0].actions) != 3 {
		t.Fatal("missing idle kernel decision")
	}
	a.restartActiveRSession(p, nil)
	replacement := datasession.New(p.ctx, &integrations.R, p.root)
	s.client = replacement
	stop := 0
	a.answerPrompt(&stop)
	if p.docs.find(d.id) != d || s.client != replacement || replacement.ArtifactContext().Err() != nil {
		t.Fatal("a stale close prompt stopped the replacement kernel")
	}
	a.closeDocument(p, d.id)
	h.settleChain()
	a.answerPrompt(&stop)
	h.settleChain()
	if p.docs.find(d.id) != nil || replacement.ArtifactContext().Err() == nil || len(s.rSessions) != 0 || s.client != nil {
		t.Fatal("closing the active paired session should return to the untouched project console")
	}
}

func TestScienceRDocumentSessionCloseDraft(t *testing.T) {
	h, d, client := pairedRDocumentHarness(t)
	a, p := h.app, h.app.project
	s := &p.science
	warning := h.shared("desktop.science.document.unsent")
	const private = "unsubmitted <- 42"
	confirm := func(warn bool) {
		t.Helper()
		if !a.confirmRDocumentClose(p, d) || len(a.prompts.queue) != 1 {
			t.Fatal("missing close prompt")
		}
		msg := a.prompts.queue[0].text
		if strings.Contains(msg, warning) != warn || strings.Contains(msg, private) {
			t.Fatal("draft warning did not describe the paired console privately")
		}
	}
	stop, back := 0, 2
	s.panels.prompt.SetText(private)
	confirm(true)
	s.panels.prompt.SetText(private + "\nprint(unsubmitted)")
	a.answerPrompt(&stop)
	if p.docs.find(d.id) != d || client.ArtifactContext().Err() != nil {
		t.Fatal("an earlier prompt discarded a later edit")
	}
	if !a.switchScienceRSession(p, 0) {
		t.Fatal("could not park the document")
	}
	confirm(true)
	a.answerPrompt(&back)
	away := s.rDocumentRecord(d).away
	away.prompt = ""
	s.panels.prompt.SetText(private)
	confirm(false)
	away.draft = private
	a.answerPrompt(&stop)
	if p.docs.find(d.id) != d || client.ArtifactContext().Err() != nil {
		t.Fatal("a stale prompt discarded the parked history draft")
	}
	confirm(true)
	a.answerPrompt(&stop)
	if p.docs.find(d.id) != nil || client.ArtifactContext().Err() == nil || s.panels.prompt.Text() != private {
		t.Fatal("stopping a parked console affected another draft")
	}
}

func TestScienceRDocumentSessionParkedReply(t *testing.T) {
	h, d, client := pairedRDocumentHarness(t)
	a, p := h.app, h.app.project
	s := &p.science
	s.busy = true
	d.rChunks = &scienceRChunks{
		owner: client, documentID: d.id, token: 1, path: d.path, revision: d.view.Revision(),
		run: &scienceRChunkRun{op: "execute", relative: "report.qmd", snapshot: d.view.TextSnapshot(),
			chunks: []datasession.RChunk{{Code: "42", Line: 3}, {Code: "stop('never run')", Line: 7}}},
	}
	if !a.switchScienceRSession(p, 0) {
		t.Fatal("could not park a running document")
	}
	req := datasession.Request{Op: "execute", Code: "42", ChunkDocument: d.id, ChunkToken: 1}
	a.deliverScienceResult(p, client, req, datasession.Response{OK: true, Output: "[1] 42\n"}, nil, nil)
	v := d.rChunks
	if !v.current(p, d) || v.ownsActive(p, d) || v.run != nil || !strings.Contains(v.result, "[1] 42") || s.console != "" || s.busy || s.client != nil {
		t.Fatal("parked completion lost output, dispatched a later block, or changed the foreground")
	}
	if !a.switchScienceRSession(p, 1) || !v.ownsActive(p, d) {
		t.Fatal("returning to the paired session lost its output")
	}
	a.restartActiveRSession(p, nil)
	if v.belongs(p, d) {
		t.Fatal("the previous kernel still owned the replacement session's output")
	}
}
