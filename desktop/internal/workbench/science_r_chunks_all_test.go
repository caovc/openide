package workbench

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/editor/rope"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// Keep the very last fence at EOF, with no trailing newline.
const scienceRAllReport = "# Report\n" +
	"```{r setup}\nturn <- if (exists('turn')) turn + 1 else 1\n```\n" +
	"```{python}\nforeign <- 1\n```\n" +
	"```{r manual, eval=FALSE}\nmanual <- 1\n```\n" +
	"```{r summary}\nprint(turn + 40)\n```"

func TestScienceRChunksAllLookup(t *testing.T) {
	run := scienceRChunkRun{op: "chunksAbove", span: rChunksAll, relative: "report.Rmd", snapshot: rope.FromString(scienceRAllReport)}
	first := datasession.RChunk{Line: 2, EndLine: 4, Code: "turn <- if (exists('turn')) turn + 1 else 1"}
	last := datasession.RChunk{Line: 11, EndLine: 13, Code: "print(turn + 40)"}
	above := &datasession.ChunksAbove{Path: run.relative, Line: 14, Chunks: []datasession.RChunk{
		first, {Line: 8, EndLine: 10, Code: "manual <- 1"}, last,
	}}
	reply := datasession.Response{OK: true, ChunksAbove: above}
	if got, ok := run.lookup(reply); !ok || !slices.Equal(got, []datasession.RChunk{first, last}) {
		t.Fatalf("whole-document run skipped the final fence or included disabled content: %+v", got)
	}
	run.span = rChunksAtCursor
	if _, ok := run.lookup(reply); ok {
		t.Fatal("Run Above accepted whole-document results at the beginning of the document")
	}
	run.span, above.Line = rChunksAll, 1
	if _, ok := run.lookup(reply); ok {
		t.Fatal("Run All accepted a partial result for the cursor position")
	}
	above.Line, above.Chunks[2].Code = 14, "print(turn + 90)"
	if got, ok := run.lookup(reply); ok || len(got) != 0 {
		t.Fatal("a stale final body did not reject the entire run")
	}
}

func TestScienceRChunksAllShortcutScope(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	p, d := openSyncDocumentText(t, h, h.app.project.root, "report.Rmd", scienceRAllReport)
	h.app.applyProjectTrust(p, false)
	h.redraw()
	event := gfx.KeyEvent{Target: d.hit, Modifiers: ui.Primary | gfx.ModifierAlt, Text: "r"}
	if event.Target.IsZero() {
		t.Fatal("missing source editor")
	}
	original := d.path
	for _, suffix := range []string{".ipynb", ".R", ".md"} {
		d.path = original + suffix
		if h.app.scienceRChunkShortcut(p, event) {
			t.Fatalf("chunk shortcut intercepted %s", suffix)
		}
	}
	d.path = original
	if !h.app.scienceRChunkShortcut(p, event) || !p.trust.asking || p.science.client != nil {
		t.Fatal("Run All did not check trust before starting R")
	}
	h.app.answerPrompt(nil)
}

func TestScienceRChunksAllStopAfterSwitchOrClose(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a := h.app
	p, d := openSyncDocumentText(t, h, a.project.root, "report.qmd", scienceRAllReport)
	a.showScienceSessionProfile(p, &integrations.R)
	if !a.selectScienceRDocumentSession(p, d) {
		t.Fatal("missing dedicated session")
	}
	s := &p.science
	client := datasession.New(p.ctx, &integrations.R, p.root)
	s.client = client
	t.Cleanup(func() { a.closeScience(p) })
	v := &scienceRChunks{path: d.path, revision: d.view.Revision(), documentID: d.id, owner: client}
	d.rChunks = v
	first := datasession.RChunk{Line: 2, EndLine: 4, Code: "turn <- if (exists('turn')) turn + 1 else 1"}
	last := datasession.RChunk{Line: 11, EndLine: 13, Code: "print(turn + 40)"}
	arm := func() datasession.Request {
		t.Helper()
		anchor, caret := d.view.SelectionOffsets()
		v.token++
		v.beginChunkOutput(1)
		v.run = &scienceRChunkRun{
			generation: s.rGeneration, op: "execute", span: rChunksAll, relative: "report.qmd",
			anchor: anchor, caret: caret, snapshot: d.view.TextSnapshot(), chunks: []datasession.RChunk{first, last},
		}
		return datasession.Request{Op: "execute", Code: first.Code, ChunkToken: v.token, ChunkDocument: d.id}
	}
	finish := func(req datasession.Request, output string) {
		t.Helper()
		a.receiveScienceRChunk(p, req, datasession.Response{OK: true, Output: output}, nil)
		if v.run != nil || s.busy || !strings.Contains(v.result, output) || !v.ownsActive(p, d) {
			t.Fatal("a completed block was dropped or a second block started")
		}
	}
	req := arm()
	if !a.switchScienceRSession(p, 0) || !a.switchScienceRSession(p, 1) || s.client != client {
		t.Fatal("did not restore the same dedicated client")
	}
	finish(req, "returned")
	for _, backFirst := range []bool{false, true} {
		req = arm()
		if !a.confirmRDocumentClose(p, d) || !d.rSessionClosing {
			t.Fatal("missing close prompt")
		}
		back := len(a.prompts.queue[0].actions) - 1
		if backFirst {
			a.answerPrompt(&back)
		}
		finish(req, "closed")
		if !backFirst {
			a.answerPrompt(&back)
		}
	}
}

// Exercise Viva's container queries with the real editor splitter. The
// window itself is still wide, only the right editor is at its minimum.
func narrowRChunkEditor(t *testing.T, h *harness) (*project, *document) {
	t.Helper()
	root := h.app.project.root
	openSyncDocumentText(t, h, root, "notes.txt", "Review the report\n")
	p, d := openSyncDocumentText(t, h, root, "report.qmd", historyReport)
	h.rightClickAt(h.tabHit(d.name))
	h.clickNamed(h.shared("desktop.contextMenu.split"))
	h.clickNamed(h.shared("desktop.contextMenu.splitMoveRight"))
	h.settleChain()
	layout := p.terms.layout
	if layout == nil || !layout.row || layout.second == nil || !layout.second.contains(d.group) {
		t.Fatal("report was not moved into a right-hand group")
	}
	layout.state.Ratio = 0.999
	v := &scienceRChunks{path: d.path, revision: d.view.Revision(), generation: p.science.rGeneration}
	d.rChunks = v
	v.beginChunkOutput(1)
	h.app.storeScienceRChunkResult(v, datasession.RChunk{Line: 7, EndLine: 9, Label: "check", Code: "stop('missing species')"}, datasession.Response{Error: "missing species"})
	h.redraw()
	h.settleChain()
	var bounds gfx.Rect
	for _, g := range h.app.term.groups {
		if g.id == d.group {
			bounds = g.body
		}
	}
	if bounds.Width < editorGroupMinWidth-1 || bounds.Width > editorGroupMinWidth+1 {
		t.Fatalf("unexpected minimum editor bounds: %v", bounds)
	}
	left := bounds.X
	for _, label := range []string{
		h.shared("desktop.science.chunk.current"), h.shared("desktop.science.document.new"),
		h.shared("desktop.science.chunk.jump"), h.shared("desktop.science.chunkHistory.open"),
		h.shared("desktop.science.chunk.more"),
	} {
		r := h.pageHit(label).Bounds
		if r.X < left || r.Right() > bounds.Right()+1 || r.Width < 22 {
			t.Fatalf("control %q overlaps another action or exceeds the 160 px editor: %v within %v", label, r, bounds)
		}
		left = r.Right()
	}
	h.clickLabeled(h.shared("desktop.science.chunk.more"))
	for _, label := range []string{
		h.shared("desktop.science.chunk.above"), h.shared("desktop.science.chunkBelow.run"), h.shared("desktop.science.chunkAll.run"),
		h.shared("desktop.science.chunk.insert"), h.shared("desktop.science.render.preview"),
		h.shared("desktop.science.chunk.inspect"), h.shared("desktop.science.chunk.clear"),
	} {
		h.popupHit(label)
	}
	return p, d
}

func TestScienceRChunksNarrowEditor(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	p, d := narrowRChunkEditor(t, h)
	h.popupClick(h.shared("desktop.science.chunk.clear"))
	h.settleChain()
	if v := d.rChunks; v.result != "" || len(v.history.items) != 0 || d.dirty() || p.science.client != nil {
		t.Fatal("clearing output from More modified the source or ran a command")
	}
	h.app.applyProjectTrust(p, false)
	h.redraw()
	for _, label := range []string{h.shared("desktop.science.chunkAll.run"), h.shared("desktop.science.chunkBelow.run")} {
		h.clickLabeled(h.shared("desktop.science.chunk.more"))
		h.popupClick(label)
		h.settleChain()
		if !p.trust.asking || p.science.client != nil {
			t.Fatalf("%s in the overflow menu did not require project trust", label)
		}
		h.app.answerPrompt(nil)
		h.settleChain()
	}
}

func TestScienceRChunksAllSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 runs an entire saved report with Ark")
	}
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	p, d := openSyncDocumentText(t, h, h.app.project.root, "report.Rmd", scienceRAllReport)
	t.Cleanup(func() { h.app.closeScience(p) })
	d.view.SetSelection(0, 0)
	h.redraw()
	var previous uint64
	check := func(output string) {
		t.Helper()
		// A previous result remains visible while the next lookup runs.
		// Observe completion of this submission, including the last reply
		// and session readiness, instead of pumping a fixed number of turns.
		defer func() {
			if !t.Failed() {
				return
			}
			v := d.rChunks
			if v != nil {
				t.Logf("chunk token=%d previous=%d pending=%v history=%d errorLine=%d owned=%v current=%v", v.token, previous, v.run != nil, len(v.history.items), v.errorLine, v.ownsActive(p, d), v.current(p, d))
			}
			t.Logf("busy=%v trusted=%v active=%v focused=%v composing=%v conflict=%v saving=%v dirty=%v shortcut=%v", h.app.scienceRDocumentBusy(p, d), p.trust.allowed(), h.app.selectedEditorDocument() == d, d.view.Owns(h.driver.Snapshot().Focused), d.view.IsComposing(), d.conflicted, d.saving, d.dirty(), h.app.scienceRChunkKey("all"))
		}()
		h.awaitWithin(45*time.Second, "a fresh completed Run All batch for "+output, func() bool {
			v := d.rChunks
			return v != nil && v.token > previous && v.run == nil && !h.app.scienceRDocumentBusy(p, d)
		})
		v := d.rChunks
		if v.errorLine != 0 || len(v.history.items) != 2 ||
			v.history.items[0].line != 2 || v.history.items[1].line != 11 || !strings.Contains(v.result, output) {
			t.Fatalf("unexpected batch result, wanted %q, received %q", output, v.result)
		}
		previous = v.token
		if anchor, caret := d.view.SelectionOffsets(); anchor != 0 || caret != 0 || d.dirty() || !d.view.Owns(h.driver.Snapshot().Focused) {
			t.Fatal("Run All changed the source, caret or editor focus")
		}
		for _, obj := range p.science.objects {
			if obj.Name == "manual" || obj.Name == "foreign" {
				t.Fatalf("ran excluded code from %s", obj.Name)
			}
		}
	}
	h.clickLabeled(h.shared("desktop.science.chunkAll.run"))
	check("[1] 41")
	if handled, err := h.driver.ShortcutChord(ui.Primary|gfx.ModifierAlt, 'r'); err != nil || !handled {
		t.Fatalf("Run All shortcut: handled=%v err=%v", handled, err)
	}
	check("[1] 42")
}

func TestScienceRChunksBelowLookup(t *testing.T) {
	for _, eol := range []string{"\n", "\r\n"} {
		run := scienceRChunkRun{op: "chunksAbove", span: rChunksBelow, relative: "analysis.qmd", snapshot: rope.FromString(strings.ReplaceAll(scienceRAllReport, "\n", eol))}
		first := datasession.RChunk{Line: 2, EndLine: 4, Code: "turn <- if (exists('turn')) turn + 1 else 1"}
		last := datasession.RChunk{Line: 11, EndLine: 13, Code: "print(turn + 40)"}
		reply := datasession.Response{OK: true, ChunksAbove: &datasession.ChunksAbove{Path: run.relative, Line: 14, Chunks: []datasession.RChunk{
			first, {Line: 8, EndLine: 10, Code: "manual <- 1"}, last,
		}}}
		for line := 1; line <= 13; line++ {
			run.caret = run.snapshot.LineStart(line - 1)
			var want []datasession.RChunk
			if line < 2 {
				want = append(want, first)
			}
			if line < 11 {
				want = append(want, last)
			}
			if got, ok := run.lookup(reply); !ok || !slices.Equal(got, want) {
				t.Fatalf("below line %d with %q must exclude the current fences and disabled chunks: %+v", line, eol, got)
			}
		}
		run.caret = run.snapshot.LineStart(2)
		reply.ChunksAbove.Chunks[0].Code = "changed <- TRUE"
		if got, ok := run.lookup(reply); ok || len(got) != 0 {
			t.Fatal("a changed earlier body was ignored when verifying Run Below")
		}
	}
}

func TestScienceRChunksBelowSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 runs the chunks below the cursor through Ark")
	}
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.app.settings.Science.DisableRAutoStart = true
	h.open(t.TempDir())
	source := "```{r here}\nstop('wrong block')\n```\n" +
		"```{python}\nstop('foreign')\n```\n" +
		"```{r off}\n#| eval: false\nstop('disabled')\n```\n" +
		"```{r next}\ncount <- if (exists('count',inherits=FALSE)) count+1 else 1\n```\n" +
		"```{r last}\nprint(count+80)\n```"
	p, d := openSyncDocumentText(t, h, h.app.project.root, "report.qmd", source)
	t.Cleanup(func() { h.app.closeScience(p) })
	at := strings.Index(source, "wrong block")
	focusRScript(t, h, d, at)
	var previous uint64
	check := func(output string) {
		t.Helper()
		h.awaitWithin(45*time.Second, "a completed Run Below batch for "+output, func() bool {
			v := d.rChunks
			return v != nil && v.token > previous && v.run == nil && !h.app.scienceRDocumentBusy(p, d)
		})
		v := d.rChunks
		if v.errorLine != 0 || len(v.history.items) != 2 || v.history.items[0].line != 11 || v.history.items[1].line != 14 || !strings.Contains(v.result, output) {
			t.Fatalf("unexpected Run Below output %q, expected %q", v.result, output)
		}
		previous = v.token
		if anchor, caret := d.view.SelectionOffsets(); anchor != at || caret != at || d.dirty() || !d.view.Owns(h.driver.Snapshot().Focused) {
			t.Fatal("Run Below changed the source, caret or editor focus")
		}
	}
	h.clickLabeled(h.shared("desktop.science.chunkBelow.run"))
	check("[1] 81")
	scienceConsoleChord(t, h, ui.Primary|gfx.ModifierAlt|ui.Shift, 'n')
	check("[1] 82")
}
