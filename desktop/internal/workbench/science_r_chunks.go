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
	"github.com/vivaui/viva/ui"
)

const (
	scienceRChunkDocumentLimit = 1 << 20
	scienceRChunkCodeLimit     = 256 << 10
)

// A document owns its own output. The original snapshot and any queued
// bodies are held only while a lookup or execution is outstanding.
type scienceRChunks struct {
	token, generation uint64
	revision          int
	path              string
	run               *scienceRChunkRun
	engine            *datasession.RenderEngine
	render            *scienceRRender
	preview           *scienceRRenderResult
	renderLog         bool
	logOpen           bool
	savingPreview     bool
	result            string
	output            scienceTranscript
	errorLine         int
}

type scienceRChunkRun struct {
	snapshot      rope.Rope
	anchor, caret int
	relative, op  string
	chunks        []datasession.RChunk
	preview       bool
}

func scienceRChunkDocument(p *project, d *document) bool {
	if p == nil || p.standalone || p.remote != nil || d == nil || d.virtual || d.scratch ||
		d.large || d.view == nil || d.view.ReadOnly() {
		return false
	}
	ext := filepath.Ext(d.path)
	return strings.EqualFold(ext, ".qmd") || strings.EqualFold(ext, ".Rmd")
}

func (v *scienceRChunks) current(p *project, d *document) bool {
	return v != nil && v.generation == p.science.rGeneration && d.path == v.path &&
		d.view != nil && d.view.Revision() == v.revision
}

func (v *scienceRChunks) clear() {
	v.output.clear(&v.result)
	v.renderLog, v.logOpen = false, false
	v.errorLine = 0
}

func (a *App) scienceRChunkShortcut(p *project, event gfx.KeyEvent) bool {
	insert := event.Modifiers == ui.Primary|gfx.ModifierAlt && strings.EqualFold(event.Text, "i")
	current := event.Modifiers == ui.Primary|ui.Shift && event.Key == gfx.KeyEnter
	if !insert && !current {
		return false
	}
	d := a.selectedEditorDocument()
	if !scienceRChunkDocument(p, d) || !d.view.Owns(event.Target) || d.view.IsComposing() {
		return false
	}
	if insert {
		a.performed("science.chunk.insert", surfaceShortcut)
		a.insertScienceRChunk(p, d)
	} else {
		a.performed("science.chunk.run", surfaceShortcut)
		a.startScienceRChunks(p, d, "chunkSource")
	}
	return true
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
	preview := op == "previewHTML"
	if preview {
		op = "renderEngine"
	}
	if preview && p.science.render != nil || d.rChunks.current(p, d) && d.rChunks.render != nil {
		a.operationRejected("science_render", "busy")
		a.notify(i18n.Shared(a.language(), "desktop.science.render.busy"))
		return
	}
	if p.science.busy {
		a.operationRejected("science_chunk", "busy")
		a.notify(i18n.Shared(a.language(), "desktop.science.busy"))
		return
	}
	path, revision := d.path, d.view.Revision()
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
		req.Line = source.LineOf(caret) + 1
	case "renderEngine":
	default:
		return
	}
	client, provider, generation := p.science.client, p.science.active(), p.science.rGeneration
	valid := func() bool {
		if a.project != p || a.closingProject || !p.trust.allowed() || p.science.busy || p.science.sasFlowView.locked() ||
			p.science.client != client || p.science.rGeneration != generation || p.science.active() != provider ||
			a.selectedEditorDocument() != d || !scienceRChunkDocument(p, d) || d.path != path ||
			d.view.Revision() != revision || !source.Same(d.view.TextSnapshot()) ||
			d.view.IsComposing() || d.dirty() || d.saving || d.conflicted {
			return false
		}
		left, right := d.view.SelectionOffsets()
		return op == "renderEngine" || left == anchor && right == caret
	}
	run := func() {
		a.showScienceSessionProfile(p, &integrations.R)
		if p.scienceProfile() != &integrations.R || p.science.active() != &integrations.R {
			return
		}
		if op != "renderEngine" {
			a.ensureScienceLayout(p)
		}
		if !d.rChunks.current(p, d) {
			var token uint64
			if d.rChunks != nil {
				token = d.rChunks.token
			}
			d.rChunks = &scienceRChunks{token: token, generation: p.science.rGeneration, path: path, revision: revision}
		}
		v := d.rChunks
		v.run = &scienceRChunkRun{snapshot: source, anchor: anchor, caret: caret, relative: relative, preview: preview}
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
	v.token++
	v.run.op = req.Op
	req.ChunkDocument, req.ChunkToken = d.id, v.token
	a.sendScience(p, req)
	if !p.science.busy {
		v.run = nil
	}
}
