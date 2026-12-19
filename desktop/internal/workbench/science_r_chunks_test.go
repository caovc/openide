package workbench

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/editor/rope"
	"github.com/caovc/openide/desktop/internal/shortcuts"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"
	"github.com/vivaui/viva/ui"
)

const scienceRChunkReport = "---\nformat: html\n---\n# Flowers\n\n" +
	"```{r setup}\npetals <- c(2, 4, 6)\n```\n\n" +
	"```{python}\nforeign <- 1\n```\n\n" +
	"```{r}\n```\n\n" +
	"```{r summary}\nscore <- mean(petals)\nprint(score)\n```\n\n" +
	"```{r check}\nstop('missing species')\n```\n\n" +
	"```{r next}\nlater <- 7\n```\n\nEnd\n"

func TestScienceRChunksLookup(t *testing.T) {
	snapshot := rope.FromString(scienceRChunkReport)
	run := scienceRChunkRun{snapshot: snapshot, relative: "report.qmd", op: "chunksAbove", caret: strings.Index(scienceRChunkReport, "stop(")}
	first := datasession.RChunk{Line: 6, EndLine: 8, Label: "setup", Code: "petals <- c(2, 4, 6)"}
	second := datasession.RChunk{Line: 17, EndLine: 20, Label: "summary", Code: "score <- mean(petals)\nprint(score)"}
	above := &datasession.ChunksAbove{Path: run.relative, Line: 23, Chunks: []datasession.RChunk{first, {Line: 14, EndLine: 15}, second}}
	reply := datasession.Response{OK: true, ChunksAbove: above}
	if items, ok := run.lookup(reply); !ok || !slices.Equal(items, []datasession.RChunk{first, second}) {
		t.Fatalf("ordered R chunks were lost: %+v", items)
	}
	windows := rope.FromString(strings.ReplaceAll(scienceRChunkReport, "\n", "\r\n"))
	if !newScienceRChunkGuard(windows).matches(second) {
		t.Fatal("the normalized lookup did not match the multiline CRLF source")
	}
	for _, invalid := range []datasession.RChunk{
		first, {Line: 10, EndLine: 12, Code: "foreign <- 1"}, {Line: 17, EndLine: 20, Code: "stale <- 1"},
		{Line: 22, EndLine: 24, Code: "stop('missing species')"}, {Line: 16, EndLine: 20}, {Line: 17, EndLine: 9999},
	} {
		above.Chunks = []datasession.RChunk{first, invalid}
		if items, ok := run.lookup(reply); ok || len(items) != 0 {
			t.Fatalf("invalid second block retained executable input: %+v", invalid)
		}
	}
	run.op, run.caret = "chunkSource", strings.Index(scienceRChunkReport, "print(score)")
	chunk := &datasession.ChunkSource{Path: run.relative, RChunk: second, Found: true, Runnable: true, Closed: true, Engine: "r"}
	reply = datasession.Response{OK: true, ChunkSource: chunk}
	if items, ok := run.lookup(reply); !ok || !slices.Equal(items, []datasession.RChunk{second}) {
		t.Fatalf("current R block unavailable: %+v", items)
	}
	chunk.Path = "different.qmd"
	if _, ok := run.lookup(reply); ok {
		t.Fatal("another document supplied runnable code")
	}
	chunk.Path, chunk.Engine = run.relative, "python"
	if items, _ := run.lookup(reply); len(items) != 0 {
		t.Fatal("foreign code was accepted")
	}
	for _, header := range []string{"```{r, engine='python'}", "```{r, child = 'other.Rmd'}", "````{r}", "    ```{r}"} {
		if newScienceRChunkGuard(rope.FromString(header + "\nx\n```")).matches(datasession.RChunk{Line: 1, EndLine: 3, Code: "x"}) {
			t.Fatalf("unsafe header accepted: %q", header)
		}
	}
	for _, code := range []string{"#| child: notes.Rmd", "#| engine: python", "#| \"engine\": python", "#| 'child': notes.Rmd"} {
		if newScienceRChunkGuard(rope.FromString("```{r}\n" + code + "\n```")).matches(datasession.RChunk{Line: 1, EndLine: 3, Code: code}) {
			t.Fatalf("unsafe body option accepted: %q", code)
		}
	}
}

func TestScienceRChunksCommentsAndEvaluation(t *testing.T) {
	// Simulate an older reader returning source from inside a comment,
	// a quoted YAML override or a non-evaluating chunk.
	for _, tc := range []struct {
		prefix, header, body string
		manual               bool
	}{
		{"Intro <!--", "```{r}", "x <- 1", false},
		{"<!--x--> <!--", "```{r}", "x <- 1", false},
		{"<!--", " ```{r}", "x <- 1", false},
		{"Title", "```{r}", "#| \"engine\": python\nx <- 1", false},
		{"Title", "```{r}", "#| 'child': notes.Rmd\nx <- 1", false},
		{"<pre><!--\n-->", "```{r}", "x <- 1", false},
		{"Title", "```{r, 'engine'='python'}", "x <- 1", false},
		{"Title", "```{r, `child`='script.Rmd'}", "x <- 1", false},
		{"Title", "```{r}", "#| {engine: python}\nx <- 1", false},
		{"Title", "```{r}", "#| {echo: true, 'child': script.Rmd}\nx <- 1", false},
		{"Title", "```{r}", "#| engine = 'python'\nx <- 1", false},
		{"Title", "```{r}", "#| `child` = 'other.Rmd'\nx <- 1", false},
		{"Title", "```{r manual, eval=FALSE}", "x <- 1", true},
		{"Title", "```{r}", "#| eval: false\nx <- 1", true},
		{"Title", "```{r, \"eval\"=FALSE}", "x <- 1", true},
		{"Title", "```{r}", "#| {eval: false}\nx <- 1", true},
		{"Title", "```{r}", "#| echo = FALSE, eval = FALSE\nx <- 1", true},
		{"Title", "```{r}", "#| eval:\n#|   false\nx <- 1", true},
		{"Title", "```{r}", "#| eval: !!bool false\nx <- 1", true},
		{"Title", "```{r, eval=(FALSE)}", "x <- 1", true},
		{"Title", "```{r}", "#| eval: !expr FALSE\nx <- 1", true},
		{"Title", "```{r, eval=TRUE && FALSE}", "x <- 1", true},
		{"Title", "```{r, eval=TRUE}", "#| eval: false\nx <- 1", true},
		{"Title", "```{r}", "#| {eval: false, eval: true}\nx <- 1", true},
	} {
		source := tc.prefix + "\n" + tc.header + "\n" + tc.body + "\n```\n-->\n"
		run := scienceRChunkRun{snapshot: rope.FromString(source), relative: "report.qmd", op: "chunkSource", caret: strings.Index(source, "x <-")}
		start := 2 + strings.Count(tc.prefix, "\n")
		item := datasession.RChunk{Line: start, EndLine: start + 2 + strings.Count(tc.body, "\n"), Code: tc.body}
		current := &datasession.ChunkSource{RChunk: item, Found: true, Path: run.relative, Closed: true, Engine: "r", Runnable: true}
		got, _ := run.lookup(datasession.Response{OK: true, ChunkSource: current})
		if (len(got) == 1) != tc.manual {
			t.Fatalf("current chunk mismatch for %q: %+v", source, got)
		}
		run.op, run.caret = "chunksAbove", len(source)
		above := &datasession.ChunksAbove{Path: run.relative, Line: run.snapshot.LineCount(), Chunks: []datasession.RChunk{item}}
		got, _ = run.lookup(datasession.Response{OK: true, ChunksAbove: above})
		if len(got) != 0 {
			t.Fatalf("excluded block reached batch for %q", source)
		}
	}
}

func TestScienceRChunksBatchOptIn(t *testing.T) {
	for _, tc := range []struct{ header, body string }{
		{"```{r, eval=TRUE, echo=FALSE}", "x <- 1"},
		{"```{r}", "#| {echo: false, eval: true}\nx <- 1"},
		{"```{r}", "eval <- FALSE\nx <- 1"},
	} {
		snapshot := rope.FromString(tc.header + "\n" + tc.body + "\n```\nEnd")
		item := datasession.RChunk{Line: 1, EndLine: snapshot.LineCount() - 1, Code: tc.body}
		run := scienceRChunkRun{op: "chunksAbove", relative: "report.qmd", snapshot: snapshot, caret: snapshot.Len()}
		above := &datasession.ChunksAbove{Path: run.relative, Line: snapshot.LineCount(), Chunks: []datasession.RChunk{item}}
		if got, ok := run.lookup(datasession.Response{OK: true, ChunksAbove: above}); !ok || len(got) != 1 {
			t.Fatalf("enabled block rejected: %q", snapshot.String())
		}
	}
}

func TestScienceRChunksRouting(t *testing.T) {
	req := datasession.Request{Op: "chunkSource", Path: "report.qmd", Line: 7, ChunkToken: 15, ChunkDocument: 3}
	data, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(data, &got); err != nil || got["line"] != float64(7) || got["path"] != "report.qmd" ||
		got["code"] != nil || got["ChunkDocument"] != nil || got["ChunkToken"] != nil || got["chunkToken"] != nil || got["chunkDocument"] != nil {
		t.Fatalf("invalid document lookup request %s: %v", data, err)
	}
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	p, d := openSyncDocumentText(t, h, h.app.project.root, "report.qmd", scienceRChunkReport)
	req.ChunkDocument = d.id
	at := strings.Index(scienceRChunkReport, "petals <-")
	d.view.SetSelection(at, at)
	v := &scienceRChunks{token: req.ChunkToken, path: d.path, generation: p.science.rGeneration, revision: d.view.Revision()}
	d.rChunks = v
	run := &scienceRChunkRun{op: req.Op, relative: req.Path, snapshot: d.view.TextSnapshot(), anchor: at, caret: at}
	v.run = run
	reply := datasession.Response{OK: true, ChunkSource: &datasession.ChunkSource{
		Found: true, Runnable: true, Closed: true, Engine: "r", Path: req.Path,
		RChunk: datasession.RChunk{Line: 6, EndLine: 8, Code: "petals <- c(2, 4, 6)"},
	}}
	stale := req
	stale.ChunkToken--
	h.app.receiveScienceRChunk(p, stale, reply, nil)
	if v.run != run {
		t.Fatal("stale lookup consumed a newer request")
	}
	d.view.SetSelection(0, 0)
	h.app.receiveScienceRChunk(p, req, reply, nil)
	if v.run != nil || p.science.client != nil {
		t.Fatal("execution followed a moved caret")
	}
	d.view.SetSelection(at, at)
	v.run = &scienceRChunkRun{op: "execute", snapshot: run.snapshot, anchor: at, caret: at,
		chunks: []datasession.RChunk{reply.ChunkSource.RChunk, {Line: 17, EndLine: 20, Code: "stop('late')"}}}
	execute := datasession.Request{Op: "execute", Code: reply.ChunkSource.Code, ChunkDocument: d.id, ChunkToken: v.token}
	h.app.receiveScienceRChunk(p, execute, datasession.Response{Interrupted: true, Error: "interrupted"}, nil)
	if v.run != nil || p.science.client != nil || v.errorLine != 7 || !strings.Contains(v.result, "interrupted") {
		t.Fatal("interruption advanced to another chunk or lost the source location")
	}
	v.run = run
	p.science.rGeneration++
	h.app.receiveScienceRChunk(p, req, reply, nil)
	if v.run != nil || p.science.client != nil {
		t.Fatal("execution followed a switched session")
	}
}

func TestScienceRChunksStartup(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	p, d := openSyncDocumentText(t, h, h.app.project.root, "report.qmd", scienceRChunkReport)
	s := &p.science
	s.provider, s.busy = &integrations.R, true
	d.rChunks = &scienceRChunks{
		token: 1, generation: s.rGeneration, revision: d.view.Revision(), path: d.path,
		run: &scienceRChunkRun{op: "renderEngine", relative: "report.qmd", snapshot: d.view.TextSnapshot()},
	}
	req := datasession.Request{Op: "renderEngine", Path: "report.qmd", ChunkToken: 1, ChunkDocument: d.id, Silent: true}
	info := &datasession.RenderEngine{Path: req.Path, Format: "html", Engine: "quarto"}
	h.app.receiveScience(p, req, datasession.Response{
		OK: true, Output: "Welcome\n", Log: "Project warning\n", RenderEngine: info,
		Objects:      []datasession.Object{{Name: "restored"}},
		ConsoleIndex: &integrations.ConsoleIndex{Members: []integrations.ConsoleMember{{Name: "restored"}}},
	}, nil)
	if s.busy || d.rChunks.run != nil || d.rChunks.engine != info || !strings.Contains(s.console, "Welcome\nProject warning\n") ||
		len(s.objects) != 1 || s.objects[0].Name != "restored" || len(s.consoleIndex.Members) != 1 || s.consoleIndex.Members[0].Name != "restored" {
		t.Fatalf("incomplete startup: %q objects=%v members=%v", s.console, s.objects, s.consoleIndex.Members)
	}
}

func TestScienceRChunksEditor(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	// A toolbar click can normally auto-save on focus loss. Keep this
	// document deliberately dirty through both presses.
	h.app.settings.DisableAutoSave = true
	const source = "文档\r\nexample <- 42\r\n"
	p, d := openSyncDocumentText(t, h, h.app.project.root, "report.Rmd", source)
	h.app.applyProjectTrust(p, false)
	from := strings.Index(source, "example")
	d.view.SetSelection(from, len(source)-2)
	h.redraw()
	h.clickLabeled(h.shared("desktop.science.chunk.insert"))
	if got := d.view.TextSnapshot().String(); got != "文档\r\n```{r}\r\nexample <- 42\r\n```\r\n" {
		t.Fatalf("selection was not wrapped: %q", got)
	}
	h.clickLabeled(h.shared("desktop.science.chunk.current"))
	if !d.dirty() || p.trust.asking || p.science.client != nil {
		t.Fatalf("dirty chunk requested execution: dirty=%v trust=%v client=%v", d.dirty(), p.trust.asking, p.science.client != nil)
	}
	if !d.view.Undo() || d.view.TextSnapshot().String() != source || d.dirty() {
		t.Fatalf("insertion was not a single local edit: %q", d.view.TextSnapshot().String())
	}
	d.view.SetSelection(from, from)
	h.redraw()
	if !d.view.Owns(h.driver.Snapshot().Focused) {
		rect, ok := d.view.CaretRect()
		if !ok {
			t.Fatal("missing source caret")
		}
		h.click(center(rect))
		d.view.SetSelection(from, from)
		h.redraw()
	}
	if err := h.driver.Key(gfx.KeyEnter, ui.Primary|ui.Shift); err != nil {
		t.Fatal(err)
	}
	h.settleChain()
	if !p.trust.asking || p.science.client != nil {
		t.Fatal("run shortcut did not honor project trust")
	}
	h.app.answerPrompt(nil)
	_, ordinary := openSyncDocumentText(t, h, p.root, "other.md", source)
	h.redraw()
	if _, ok := h.findPageHit(h.shared("desktop.science.chunk.insert")); ok || ordinary.rChunks != nil {
		t.Fatal("ordinary Markdown acquired R actions")
	}
}

func TestScienceRChunksShortcutConflicts(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a := h.app
	a.applyProjectTrust(a.project, false)
	p, d := openSyncDocumentText(t, h, a.project.root, "keys.Rmd", scienceRChunkReport)
	focusRScript(t, h, d, strings.Index(scienceRChunkReport, "score <-"))
	before := a.settings.Keymap
	target := h.driver.Snapshot().Focused
	for _, action := range scienceRChunkDefaults {
		key := action.key
		event := gfx.KeyEvent{Target: target, Key: key.Key, Modifiers: key.Modifiers}
		if key.Char != 0 {
			event.Text = strings.ToUpper(string(key.Char))
		}
		if a.scienceRChunkKey(action.part) != key || !strings.Contains(a.scienceRChunkHint(action.part, "action"), shortcuts.Keycaps(key)) {
			t.Fatalf("missing report shortcut hint for %s", action.part)
		}
		a.settings.Keymap = before.With("editor.find", []keymap.Chord{key})
		if a.scienceKey(event).Handled || a.scienceRChunkKey(action.part).Valid() || a.scienceRChunkHint(action.part, "action") != "action" {
			t.Fatalf("report action %s shadowed a user binding", action.part)
		}
		a.settings.Keymap = before
	}
	if d.dirty() || p.trust.asking || p.science.client != nil {
		t.Fatal("a reassigned shortcut attempted to edit or run a document")
	}
	scienceConsoleChord(t, h, ui.Primary|gfx.ModifierAlt|ui.Shift, 'p')
	if !p.trust.asking || p.science.client != nil {
		t.Fatal("running the preceding chunks did not ask for project trust")
	}
	a.answerPrompt(nil)
}

func TestScienceRChunksSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 runs mixed-language source through a real R session")
	}
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.app.settings.Science.DisableRAutoStart = true
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "study.Rproj"), []byte("Version: 1.0\nbad field\n"), 0600); err != nil {
		t.Fatal(err)
	}
	h.open(root)
	p, d := openSyncDocumentText(t, h, root, "report.qmd", scienceRChunkReport)
	d.rSessionMode = rDocumentUseCurrent
	t.Cleanup(func() { h.app.closeScience(p) })
	s := &p.science
	move := func(part string) {
		at := strings.Index(scienceRChunkReport, part)
		d.view.SetSelection(at, at)
		h.redraw()
	}
	has := func(name string) bool {
		return slices.ContainsFunc(s.objects, func(o datasession.Object) bool { return o.Name == name })
	}
	move("petals <-")
	if s.client != nil {
		t.Fatal("the first lookup must start its own session")
	}
	h.clickLabeled(h.shared("desktop.science.chunk.inspect"))
	h.settleChain()
	v := d.rChunks
	if v == nil || v.engine == nil || v.engine.Format != "html" || v.engine.Path != "report.qmd" || has("petals") {
		t.Fatalf("render lookup was unavailable or executed code: %q", s.console)
	}
	if !strings.Contains(s.console, "Malformed .Rproj field on line 2") || strings.Count(s.console, "The R Foundation for Statistical Computing") != 1 {
		t.Fatalf("first lookup lost the R session banner or project warning: %q", s.console)
	}
	h.clickLabeled(h.shared("desktop.science.chunk.current"))
	h.settleChain()
	if !has("petals") || has("score") || has("foreign") || v.run != nil || v.errorLine != 0 {
		t.Fatalf("current chunk ran its neighbors or failed: %q", s.console)
	}
	move("foreign")
	before := s.console
	h.clickLabeled(h.shared("desktop.science.chunk.current"))
	h.settleChain()
	if has("foreign") || s.console != before {
		t.Fatal("Python block reached R")
	}
	focusRScript(t, h, d, strings.Index(scienceRChunkReport, "stop("))
	scienceConsoleChord(t, h, ui.Primary|gfx.ModifierAlt|ui.Shift, 'p')
	if !has("score") || has("later") || has("foreign") || v.run != nil || v.errorLine != 0 ||
		!strings.Contains(v.result, "[1] 4") || strings.Contains(v.result, "missing species") {
		t.Fatalf("run above shortcut included the current block or missed its predecessors: %q", v.result)
	}
	move("End")
	h.clickLabeled(h.shared("desktop.science.chunk.above"))
	h.settleChain()
	if !has("score") || has("later") || has("foreign") || v.errorLine != 23 || v.run != nil ||
		!strings.Contains(v.result, "[1] 4") || !strings.Contains(v.result, "missing species") {
		t.Fatalf("above did not stop at failed chunk: %q / %q", v.result, s.console)
	}
	h.clickLabeled(h.shared("desktop.science.chunk.jump"))
	_, at := d.view.SelectionOffsets()
	if at != strings.Index(scienceRChunkReport, "stop(") {
		t.Fatalf("error jump landed at byte %d", at)
	}
	before = s.console
	h.clickLabeled(h.shared("desktop.science.chunk.clear"))
	if v.result != "" || v.errorLine != 0 || s.console != before || d.dirty() || d.view.TextSnapshot().String() != scienceRChunkReport {
		t.Fatal("clearing chunk output modified the console or document")
	}
}
