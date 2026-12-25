package workbench

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/editorview"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
)

// A summary is plain, virtual text on the closing fence. Keep only a
// short first line. The output panel retains the transcript and plots.
const scienceRInlineRunes = 88

var scienceRInlineColor = regexp.MustCompile(`\x1b\[[0-9;:]*m`)

func scienceRChunkSnippet(reply datasession.Response) string {
	if reply.Interrupted {
		return ""
	}
	text := reply.Output
	if reply.Error != "" || !reply.OK {
		text = reply.Error
	} else if text == "" {
		text = reply.Log
		if text == "" {
			text = reply.Diagnostics
		}
	}
	const scanLimit = 4096
	more := len(text) > scanLimit
	text = text[:min(len(text), scanLimit)]
	if strings.Contains(text, "\x1b") {
		text = scienceRInlineColor.ReplaceAllString(text, "")
	}
	text, rest, _ := strings.Cut(strings.TrimSpace(text), "\n")
	more = more || rest != ""
	// Do not display terminal links, directional overrides or controls
	// alongside executable source. A generic status remains available.
	var out strings.Builder
	count := 0
	for _, r := range strings.TrimSpace(text) {
		if count == scienceRInlineRunes {
			more = true
			break
		}
		if r == '\t' {
			r = ' '
		}
		if r == utf8.RuneError || !unicode.IsPrint(r) {
			return ""
		}
		out.WriteRune(r)
		count++
	}
	if more && count > 0 {
		out.WriteRune('…')
	}
	return out.String()
}

type scienceRChunkNotes struct {
	lang    i18n.Language
	running int
	layer   *editorview.FallbackLineAnnotations
}

func (record scienceRChunkRecord) inlineNote(lang i18n.Language) editorview.LineAnnotation {
	note := editorview.LineAnnotation{Line: record.end - 1, Text: record.summary, Icon: icons.SquareTerminal}
	switch {
	case record.interrupted:
		note.Icon, note.Text = icons.Square, i18n.Shared(lang, "desktop.science.chunkInline.interrupted")
	case record.errorLine > 0:
		note.Icon = icons.CircleAlert
		if note.Text == "" {
			note.Text = i18n.Shared(lang, "desktop.science.chunkInline.error")
		}
	case record.widget.owner != nil:
		note.Icon, note.Text = icons.AppWindow, i18n.Shared(lang, "desktop.science.chunkInline.widget")
		if record.summary != "" {
			note.Text += " · " + record.summary
		}
	case len(record.plots) > 0:
		note.Icon = icons.Image
		note.Text = i18n.SharedFormat(lang, "desktop.science.chunkInline.plots", map[string]string{"count": strconv.Itoa(len(record.plots))})
		if record.summary != "" {
			note.Text += " · " + record.summary
		}
	case note.Text == "":
		note.Icon, note.Text = icons.CircleCheck, i18n.Shared(lang, "desktop.science.chunkInline.completed")
	}
	return note
}

func (a *App) scienceRChunkAnnotations(p *project, d *document) *editorview.FallbackLineAnnotations {
	v := d.rChunks
	if v == nil || len(v.history.items) == 0 || a.project != p || a.closingProject || d.rSessionClosing ||
		!scienceRReportDocument(p, d) || d.conflicted || d.view.IsComposing() || !p.trust.allowed() ||
		d.view.Revision() != v.revision || !v.ownsActive(p, d) || p.science.active() != &integrations.R {
		return nil
	}
	// A picker can target a different session before it starts. Keep
	// parked outputs in history but never project them onto a new target.
	if v.owner != nil && d.usesDedicatedR() {
		if rec := p.science.rDocumentRecord(d); rec == nil || rec != p.science.activeRRecord() {
			return nil
		}
	}
	running := 0
	if v.run != nil && len(v.run.chunks) > 0 {
		running = v.run.chunks[0].Line
	}
	h, lang := &v.history, a.language()
	if cached := h.inline; cached != nil && cached.lang == lang && cached.running == running {
		return cached.layer
	}
	var rows []editorview.LineAnnotation
	for _, item := range h.items {
		if item.line > 0 && item.end > item.line && item.line != running {
			rows = append(rows, item.inlineNote(lang))
		}
	}
	notes := &scienceRChunkNotes{lang: lang, running: running}
	if len(rows) > 0 {
		notes.layer = editorview.NewFallbackLineAnnotations(rows)
	}
	h.inline = notes
	return notes.layer
}
