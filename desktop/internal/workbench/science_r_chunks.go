package workbench

import (
	"path/filepath"
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/editor/rope"
	"github.com/caovc/openide/desktop/internal/editorview"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"
)

const (
	scienceRChunkDocumentLimit = 1 << 20
	scienceRChunkCodeLimit     = 256 << 10
)

// A document owns its own output. The original snapshot and any queued
// bodies are held only while a lookup or execution is outstanding.
type scienceRChunks struct {
	token, generation uint64
	owner             *datasession.Client
	documentID        int
	revision          int
	path              string
	run               *scienceRChunkRun
	engine            *datasession.RenderEngine
	render            *scienceRRender
	preview           *scienceRRenderResult
	renderLog         bool
	logOpen           bool
	savingPreview     bool
	scienceCellOutput
	history   scienceRChunkHistory
	errorLine int
}

// Current and Above ask the reader about the caret. All and Below ask
// for complete fences through EOF, then select a range in the verified
// editor snapshot. This works with readers predating Run Below.
type rChunkSpan uint8

const (
	rChunksAtCursor rChunkSpan = iota
	rChunksAll
	rChunksBelow
)

type scienceRChunkRun struct {
	generation     uint64
	snapshot       rope.Rope
	anchor, caret  int
	relative, op   string
	chunks         []datasession.RChunk
	span           rChunkSpan
	preview        bool
	format         scienceRRenderFormat
	refocus        bool
	stopAfterBlock bool
}

// The reader returns chunks ending strictly before its requested line.
// One line past the snapshot includes a final fence even without an EOL.
// Keep the actual caret separate for focus and source-change checks.
func (span rChunkSpan) lookupLine(source rope.Rope, caret int) int {
	if span != rChunksAtCursor {
		return source.LineCount() + 1
	}
	return source.LineOf(caret) + 1
}

func scienceRChunkDocument(p *project, d *document) bool {
	return scienceRReportDocument(p, d) && !d.view.ReadOnly()
}

// A read-only report can still be navigated. Editing, execution and
// replies use the stricter check above.
func scienceRReportDocument(p *project, d *document) bool {
	if p == nil || p.standalone || p.remote != nil || d == nil || d.virtual || d.scratch ||
		d.large || d.view == nil {
		return false
	}
	ext := filepath.Ext(d.path)
	return strings.EqualFold(ext, ".qmd") || strings.EqualFold(ext, ".Rmd")
}

func (v *scienceRChunks) current(p *project, d *document) bool {
	return v.belongs(p, d) && d.view.Revision() == v.revision
}

func (v *scienceRChunks) clear() {
	v.resetPanel()
	v.history = scienceRChunkHistory{}
}

// Report shortcuts apply only to the focused source editor. Resolve
// conflicts identically for keystrokes, button hints and compact menus.
var scienceRChunkDefaults = [...]struct {
	part, op string
	key      keymap.Chord
}{
	{"run", "chunkSource", keymap.Chord{Modifiers: keymap.Primary | gfx.ModifierShift, Key: gfx.KeyEnter}},
	{"above", "chunksAbove", keymap.Chord{Modifiers: keymap.Primary | gfx.ModifierShift | gfx.ModifierAlt, Char: 'p'}},
	{"below", "chunksBelow", keymap.Chord{Modifiers: keymap.Primary | gfx.ModifierShift | gfx.ModifierAlt, Char: 'n'}},
	{"all", "chunksAll", scienceRunAllChord},
	{"insert", "", keymap.Chord{Modifiers: keymap.Primary | gfx.ModifierAlt, Char: 'i'}},
}

func (a *App) scienceRChunkKey(part string) keymap.Chord {
	for _, action := range scienceRChunkDefaults {
		if action.part == part {
			return a.scienceDocumentKey("science.chunk."+part, action.key)
		}
	}
	return keymap.Chord{}
}

func (a *App) scienceRChunkShortcut(p *project, event gfx.KeyEvent) bool {
	if event.Modifiers&keymap.Primary == 0 || a.closingProject {
		return false
	}
	d := a.selectedEditorDocument()
	if !scienceRChunkDocument(p, d) || !d.view.Owns(event.Target) || d.view.IsComposing() {
		return false
	}
	pressed, ok := keymap.FromEvent(event)
	if !ok {
		return false
	}
	for _, action := range scienceRChunkDefaults {
		if action.key != pressed || a.scienceRChunkKey(action.part) != pressed {
			continue
		}
		if event.Repeat && (action.part == "all" || action.part == "below" || action.part == "above") {
			return true
		}
		a.performed("science.chunk."+action.part, surfaceShortcut)
		if action.part == "insert" {
			a.insertScienceRChunk(p, d)
		} else {
			a.startScienceRChunks(p, d, action.op)
		}
		return true
	}
	return false
}

// Wrap the selection, or put the caret on an empty source line. Fences
// belong on their own lines even when inserting in the middle of prose.
func (a *App) insertScienceRChunk(p *project, d *document) {
	if a.project != p || !scienceRChunkDocument(p, d) || a.selectedEditorDocument() != d ||
		a.closingProject || d.view.IsComposing() {
		return
	}
	from, to := d.view.Selection()
	if to-from > scienceRChunkCodeLimit {
		a.operationRejected("science_chunk", "selection_limit")
		a.notify(i18n.Shared(a.language(), "desktop.science.tooLarge"))
		return
	}
	source := d.view.TextSnapshot()
	body, _ := source.Substring(from, to)
	width := 3
	for line := range strings.SplitSeq(body, "\n") {
		line = strings.TrimSpace(line)
		width = max(width, len(line)-len(strings.TrimLeft(line, "`"))+1)
	}
	fence := strings.Repeat("`", width)
	eol := "\n"
	if d.view.LineEnding() == "crlf" {
		eol = "\r\n"
	}
	head := fence + "{r}" + eol
	if from > 0 && source.ByteAt(from-1) != '\n' {
		head = eol + head
	}
	if !strings.HasSuffix(body, "\n") {
		body += eol
	}
	text := head + body + fence
	if to == source.Len() || source.ByteAt(to) != '\n' && source.ByteAt(to) != '\r' {
		text += eol
	}
	edit := editorview.TextEdit{Range: editorview.Range{Start: from, End: to}, Text: text}
	if err := d.view.ApplyEdits([]editorview.TextEdit{edit}); err != nil {
		a.operationFailed("insert_r_chunk", err)
		return
	}
	at := from + len(head)
	d.view.SetSelection(at, at)
}

func (a *App) startScienceRChunks(p *project, d *document, op string) {
	if a.project != p || !scienceRChunkDocument(p, d) || a.selectedEditorDocument() != d ||
		p.trust.asking || a.closingProject || d.view.IsComposing() || p.science.sasFlowView.locked() {
		return
	}
	format := rRenderHTML
	switch op {
	case "renderWord":
		format = rRenderWord
	case "renderPDF":
		format = rRenderPDF
	}
	preview := op == "previewHTML" || format != rRenderHTML
	span := rChunksAtCursor
	switch {
	case preview:
		op = "renderEngine"
	case op == "chunksAll":
		span, op = rChunksAll, "chunksAbove"
	case op == "chunksBelow":
		span, op = rChunksBelow, "chunksAbove"
	}
	if preview && p.science.render != nil || d.rChunks.current(p, d) && d.rChunks.render != nil {
		a.operationRejected("science_render", "busy")
		a.notify(i18n.Shared(a.language(), "desktop.science.render.busy"))
		return
	}
	if a.scienceRDocumentBusy(p, d) {
		a.operationRejected("science_chunk", "busy")
		a.notify(i18n.Shared(a.language(), "desktop.science.busy"))
		return
	}
	path, revision, mode := d.path, d.view.Revision(), d.rSessionMode
	relative, ok := projectRelative(p.root, path)
	if !ok || d.dirty() || d.saving || d.conflicted {
		a.operationRejected("science_chunk", "save_required")
		a.notify(i18n.Shared(a.language(), "desktop.science.chunk.save"))
		return
	}
	source := d.view.TextSnapshot()
	if source.Len() > scienceRChunkDocumentLimit {
		a.operationRejected("science_chunk", "document_limit")
		a.notify(i18n.Shared(a.language(), "desktop.science.chunk.limit"))
		return
	}
	anchor, caret := d.view.SelectionOffsets()
	req := datasession.Request{Op: op, Path: relative, Silent: true}
	switch op {
	case "chunkSource", "chunksAbove":
		req.Line = span.lookupLine(source, caret)
	case "renderEngine":
	default:
		return
	}
	client, provider, generation := p.science.client, p.science.active(), p.science.rGeneration
	valid := func() bool {
		if a.project != p || a.closingProject || !p.trust.allowed() || a.scienceRDocumentBusy(p, d) || p.science.sasFlowView.locked() ||
			p.science.client != client || p.science.rGeneration != generation || p.science.active() != provider ||
			a.selectedEditorDocument() != d || !scienceRChunkDocument(p, d) || d.path != path || d.rSessionMode != mode ||
			d.view.Revision() != revision || !source.Same(d.view.TextSnapshot()) ||
			d.view.IsComposing() || d.dirty() || d.saving || d.conflicted {
			return false
		}
		left, right := d.view.SelectionOffsets()
		return op == "renderEngine" || left == anchor && right == caret
	}
	run := func() {
		a.showScienceSessionProfile(p, &integrations.R)
		if !a.selectScienceRDocumentSession(p, d) {
			return
		}
		if op != "renderEngine" {
			a.ensureScienceLayout(p)
		}
		if !d.rChunks.current(p, d) || !d.rChunks.ownsActive(p, d) {
			var token uint64
			if d.rChunks != nil {
				token = d.rChunks.token
				d.rChunks.releaseThumbnail()
			}
			d.rChunks = &scienceRChunks{token: token, generation: p.science.rGeneration, path: path, revision: revision, documentID: d.id}
		}
		v := d.rChunks
		v.generation = p.science.rGeneration
		v.run = &scienceRChunkRun{
			generation: p.science.rGeneration,
			snapshot:   source, anchor: anchor, caret: caret, relative: relative, preview: preview, format: format,
			span: span, refocus: op != "renderEngine",
		}
		a.sendScienceRChunk(p, d, req)
	}
	a.requireProjectTrust(p, func() {
		if !valid() {
			return
		}
		if provider != &integrations.R {
			a.changeScienceIf(p, &integrations.R, valid, run)
		} else {
			run()
		}
	})
}

func (a *App) sendScienceRChunk(p *project, d *document, req datasession.Request) {
	v := d.rChunks
	if req.Op == "execute" && d.usesDedicatedR() {
		rec := p.science.rDocumentRecord(d)
		path := savedRDocumentPath(p, d)
		if path == "" || path != v.run.relative || rec == nil || rec != p.science.activeRRecord() || !v.ownsActive(p, d) {
			v.run = nil
			return
		}
		req.ChunkPath = path
	}
	v.token++
	v.run.op = req.Op
	req.ChunkDocument, req.ChunkToken = d.id, v.token
	a.sendScience(p, req)
	if !p.science.busy {
		v.run = nil
	} else {
		v.owner, v.documentID = p.science.client, d.id
	}
}
