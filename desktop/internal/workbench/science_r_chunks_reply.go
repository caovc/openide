package workbench

import (
	"errors"
	"regexp"
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/editor/rope"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
)

var (
	scienceRChunkHeader   = regexp.MustCompile(`^\s*\{r(\s*[, ].*)?\}$`)
	scienceRChunkForeign  = regexp.MustCompile(`[,\s]['"\x60]?(engine|child)['"\x60]?\s*=`)
	scienceRChunkOption   = regexp.MustCompile(`(?m)^[ \t]*#\|[ \t]*(.*[,{][ \t]*)?['"\x60]?(engine|child)['"\x60]?[ \t]*[:=]`)
	scienceRChunkEvalKey  = regexp.MustCompile(`(?i)(^|[,\s{])['"\x60]?eval['"\x60]?[ \t]*[:=]`)
	scienceRChunkEvalTrue = regexp.MustCompile(`(?i)^[ \t]*true[ \t]*([,}]|$)`)
	scienceRChunkRawHTML  = regexp.MustCompile(`(?i)^<(pre|script|style|textarea)([\s>]|$)`)
)

type scienceRChunkGuard struct {
	source rope.Rope
	closed map[int]int
}

// A session may be running an older document reader, or the file on
// disk may have changed around an unchanged body. Scan the editor once
// per lookup to disallow commented examples and nested fences.
func newScienceRChunkGuard(source rope.Rope) scienceRChunkGuard {
	return scienceRChunkGuard{source: source, closed: scienceRChunkFences(source.String(), nil)}
}

// The outline also needs the spans hidden inside multiline HTML. Report
// byte offsets without altering the source used to verify executable code.
func scienceRChunkFences(input string, hidden func(int, int)) map[int]int {
	fences := make(map[int]int)
	var fence, html string
	var open, number, offset int
	var front bool
	for line := range strings.SplitSeq(input, "\n") {
		number++
		from := offset
		offset += len(line) + 1
		trimmed := strings.TrimRight(line, " \t\r")
		if number == 1 && trimmed == "---" {
			front = true
			continue
		}
		if front {
			front = trimmed != "---" && trimmed != "..."
			continue
		}
		text := strings.TrimLeft(trimmed, " ")
		indented := len(trimmed)-len(text) > 3
		if fence != "" {
			if !indented && strings.HasPrefix(text, fence) && strings.Trim(text, fence[:1]) == "" {
				fences[open] = number
				fence = ""
			}
			continue
		}
		if html != "" {
			_, rest, found := strings.Cut(strings.ToLower(line), html)
			if hidden != nil {
				if !found {
					hidden(from, from+len(line))
				} else if html == "-->" {
					hidden(from, from+strings.Index(line, "-->"))
				}
			}
			if found && strings.LastIndex(rest, "<!--") <= strings.LastIndex(rest, "-->") {
				html = ""
			} else if found {
				html = "-->"
			}
			continue
		}
		if !indented && (strings.HasPrefix(text, "```") || strings.HasPrefix(text, "~~~")) {
			width := len(text) - len(strings.TrimLeft(text, text[:1]))
			open, fence = number, text[:width]
			continue
		}
		if !indented && strings.HasPrefix(text, "<") {
			if tag := scienceRChunkRawHTML.FindStringSubmatch(text); tag != nil {
				end := "</" + strings.ToLower(tag[1]) + ">"
				_, rest, closed := strings.Cut(strings.ToLower(text), end)
				if !closed {
					html = end
					continue
				}
				line = rest
			}
		}
		if strings.LastIndex(line, "<!--") > strings.LastIndex(line, "-->") {
			html = "-->"
		}
	}
	return fences
}

// For a known closed fence, exclude foreign engines and child documents
// consistently in local editor actions and the Structure panel.
func scienceRChunkBody(source rope.Rope, open, close int) (header, body string, ok bool) {
	text := strings.TrimSpace(source.Line(open - 1))
	header = strings.TrimSpace(strings.TrimLeft(text, "`"))
	if !strings.HasPrefix(text, "```") || !scienceRChunkHeader.MatchString(header) || scienceRChunkForeign.MatchString(header) {
		return "", "", false
	}
	body, _ = source.Substring(source.LineStart(open), source.LineStart(close-1))
	return header, body, !scienceRChunkOption.MatchString(body)
}

// The session identifies the chunks. Verify each returned range against
// the saved editor snapshot before sending any code. A stale path, range,
// or body rejects the whole batch, including otherwise valid earlier blocks.
func (guard scienceRChunkGuard) matches(item datasession.RChunk) bool {
	source := guard.source
	if item.Line < 1 || item.Line >= item.EndLine || guard.closed[item.Line] != item.EndLine || len(item.Code) > scienceRChunkCodeLimit {
		return false
	}
	start := strings.TrimSpace(source.Line(item.Line - 1))
	header := strings.TrimLeft(start, "`")
	if !strings.HasPrefix(start, "```") ||
		!scienceRChunkHeader.MatchString(header) || scienceRChunkForeign.MatchString(header) {
		return false
	}
	body, _ := source.Substring(source.LineStart(item.Line), source.LineStart(item.EndLine-1))
	// The editor preserves Windows line endings. R's read-only lookup
	// normalizes them before returning the body.
	body = strings.ReplaceAll(body, "\r\n", "\n")
	return strings.TrimSuffix(body, "\n") == item.Code && !scienceRChunkOption.MatchString(body)
}

// Keep this check independent of the installed reader. A batch can omit
// eval or set it once to true, without evaluating any R or YAML expressions.
func scienceRChunkBatchEnabled(header, body string) bool {
	found := false
	enabled := func(line string) bool {
		key := scienceRChunkEvalKey.FindStringIndex(line)
		if key == nil {
			return true
		}
		if found {
			return false
		}
		found = true
		tail := line[key[1]:]
		return scienceRChunkEvalTrue.MatchString(tail) && !scienceRChunkEvalKey.MatchString(tail)
	}
	if !enabled(header) {
		return false
	}
	for line := range strings.SplitSeq(body, "\n") {
		if field, ok := strings.CutPrefix(strings.TrimLeft(line, " \t"), "#|"); ok && !enabled(field) {
			return false
		}
	}
	return true
}

func (run *scienceRChunkRun) lookup(reply datasession.Response) ([]datasession.RChunk, bool) {
	if run.span != rChunksAtCursor && run.op != "chunksAbove" {
		return nil, false
	}
	line := run.span.lookupLine(run.snapshot, run.caret)
	if run.op == "chunkSource" {
		item := reply.ChunkSource
		if item == nil || item.Path != run.relative {
			return nil, false
		}
		if !item.Found || !item.Runnable || item.Truncated || !item.Closed || item.Engine != "r" {
			return nil, true
		}
		if item.Line > line || item.EndLine < line || !newScienceRChunkGuard(run.snapshot).matches(item.RChunk) {
			return nil, false
		}
		if strings.TrimSpace(item.Code) == "" {
			return nil, true
		}
		return []datasession.RChunk{item.RChunk}, true
	}
	above := reply.ChunksAbove
	if run.op != "chunksAbove" || above == nil || above.Path != run.relative || above.Line != line {
		return nil, false
	}
	var items []datasession.RChunk
	guard := newScienceRChunkGuard(run.snapshot)
	previous, after := 0, 0
	if run.span == rChunksBelow {
		after = run.snapshot.LineOf(run.caret) + 1
	}
	for _, item := range above.Chunks {
		if item.Line <= previous || item.EndLine >= line || !guard.matches(item) {
			return nil, false
		}
		previous = item.EndLine
		// A caret on either fence or in its body excludes the whole chunk.
		// Validate the entire response before dispatch, including earlier code.
		if item.Line <= after {
			continue
		}
		if !scienceRChunkBatchEnabled(run.snapshot.Line(item.Line-1), item.Code) {
			continue
		}
		if strings.TrimSpace(item.Code) != "" {
			items = append(items, item)
		}
	}
	return items, true
}

// A parked session can complete the current block. It must not dispatch
// the rest of a batch or change the foreground console, plots or cursor.
func (a *App) archiveScienceRChunk(p *project, client *datasession.Client, req datasession.Request, reply datasession.Response, err error) {
	d := p.docs.find(req.ChunkDocument)
	if d == nil || d.rChunks == nil || req.ChunkToken == 0 || d.rChunks.token != req.ChunkToken ||
		client == nil || d.rChunks.owner != client {
		return
	}
	v := d.rChunks
	run := v.run
	if run == nil || req.Op != run.op {
		return
	}
	v.run = nil
	if err != nil || a.project != p || a.closingProject || !p.trust.allowed() ||
		!scienceRChunkDocument(p, d) || !v.current(p, d) || !run.snapshot.Same(d.view.TextSnapshot()) ||
		req.Op != "execute" || len(run.chunks) == 0 || run.chunks[0].Code != req.Code {
		return
	}
	a.storeScienceRChunkResult(v, run.chunks[0], reply)
}

func (a *App) storeScienceRChunkResult(v *scienceRChunks, item datasession.RChunk, reply datasession.Response) bool {
	lang := a.language()
	omitted := i18n.Shared(lang, "desktop.science.truncated")
	record := scienceRChunkRecord{line: item.Line, end: item.EndLine, plots: reply.Plots}
	record.summary, record.interrupted = scienceRChunkSnippet(reply), reply.Interrupted
	record.label, record.source = scienceRChunkLocation(item)
	if reply.OK && reply.Error == "" && !reply.Interrupted && reply.Widget != "" && v.owner != nil && a.project != nil {
		p := a.project
		d := p.docs.find(v.documentID)
		if d != nil && d.rChunks == v && v.current(p, d) {
			record.widget = a.recordCellWidget(p, d, v.owner, &reply, v.generation == p.science.rGeneration)
		}
	}
	scienceAppend(&record.text, scienceRChunkTitle(lang, item.Line, record.label), omitted)
	scienceAppend(&record.text, reply.Output, omitted)
	scienceAppend(&record.text, reply.Log, omitted)
	scienceAppend(&record.text, reply.Diagnostics, omitted)
	if !reply.OK || reply.Interrupted || reply.Error != "" {
		if reply.Error != "" {
			if !reply.Interrupted {
				// An R error may quote source or an arbitrary object value.
				// Only the document and console own the actual diagnostic.
				reason := "R chunk execution error"
				if strings.HasPrefix(reply.Error, "<text>:") {
					reason = "R chunk syntax error"
				}
				a.operationFailed("science_chunk", errors.New(reason))
			}
			scienceAppend(&record.text, "! "+reply.Error, omitted)
		}
		record.errorLine = record.source
	}
	if v.history.put(record) {
		v.showChunkOutput(0, omitted)
	} else {
		v.appendChunkOutput(record, omitted)
	}
	return record.errorLine == 0
}

// An ordinary execute still owns console history, plots, interruption,
// input and objects. Advance the document queue only after that response
// has been accepted and only in the session that issued the lookup.
func (a *App) receiveScienceRChunk(p *project, req datasession.Request, reply datasession.Response, err error) {
	d := p.docs.find(req.ChunkDocument)
	if d == nil || d.rChunks == nil || req.ChunkToken == 0 || d.rChunks.token != req.ChunkToken {
		return
	}
	v := d.rChunks
	run := v.run
	if run == nil || req.Op != run.op {
		return
	}
	v.run = nil
	if err != nil || a.project != p || a.closingProject || !p.trust.allowed() || p.science.busy ||
		p.science.active() != &integrations.R || p.scienceProfile() != &integrations.R || p.science.sasFlowView.locked() ||
		!scienceRChunkDocument(p, d) || !v.current(p, d) || !v.ownsActive(p, d) || !run.snapshot.Same(d.view.TextSnapshot()) {
		return
	}
	lang := a.language()
	changed := i18n.Shared(lang, "desktop.science.chunk.changed")
	if req.Op == "execute" {
		if len(run.chunks) == 0 || run.chunks[0].Code != req.Code {
			return
		}
		if !a.storeScienceRChunkResult(v, run.chunks[0], reply) {
			return
		}
		run.chunks = run.chunks[1:]
		if len(run.chunks) == 0 {
			return
		}
	} else if !reply.OK || reply.Interrupted {
		if reply.Error != "" && a.selectedEditorDocument() == d {
			a.operationFailed("science_chunk_lookup", errors.New("R document lookup failed during "+run.op))
			a.notifyError(reply.Error)
		}
		return
	}
	// The client can be parked and restored before a reply arrives.
	// Keep a completed block, but never resume a queue or start a render
	// across a session switch or an outstanding close confirmation.
	if run.generation != p.science.rGeneration || d.rSessionClosing || run.stopAfterBlock ||
		a.selectedEditorDocument() != d || d.view.IsComposing() || d.dirty() || d.saving || d.conflicted {
		return
	}
	if req.Op == "renderEngine" {
		if info := reply.RenderEngine; info != nil && info.Path == run.relative {
			v.engine = info
			if info.Engine == "" {
				a.operationRejected("science_chunk", "missing_renderer")
			} else if run.preview {
				a.startScienceRRender(p, d, v, run)
			}
		} else {
			a.operationRejected("science_chunk", "render_source_changed")
			a.notify(changed)
		}
		return
	}
	anchor, caret := d.view.SelectionOffsets()
	if anchor != run.anchor || caret != run.caret {
		a.operationRejected("science_chunk", "cursor_changed")
		a.notify(changed)
		return
	}
	if req.Op != "execute" {
		items, valid := run.lookup(reply)
		if !valid {
			a.operationRejected("science_chunk", "source_changed")
			a.notify(changed)
			return
		}
		if len(items) == 0 {
			a.operationRejected("science_chunk", "no_code")
			if run.span == rChunksAll {
				a.notify(i18n.Shared(lang, "desktop.science.chunkAll.none"))
			} else if run.span == rChunksBelow {
				a.notify(i18n.Shared(lang, "desktop.science.chunkBelow.none"))
			} else if req.Op == "chunksAbove" {
				a.notify(i18n.Shared(lang, "desktop.science.chunk.noneAbove"))
			} else {
				a.notify(i18n.Shared(lang, "desktop.science.chunk.noCode"))
			}
			return
		}
		v.beginChunkOutput(run.snapshot.LineOf(run.caret) + 1)
		run.chunks = items
	}
	v.run = run
	a.sendScienceRChunk(p, d, datasession.Request{Op: "execute", Code: run.chunks[0].Code, Complete: true})
}
