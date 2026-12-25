package workbench

import (
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/editorview"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
)

// Only the UI thread reads these. The requested positions belong to the
// project, while each adapter can bind them to different executable lines.
type debugBreakpointStatus struct {
	reports map[string]map[int64]core.DebugBreakpoint
	scripts map[string]debugScriptVersion
}

type debugScriptVersion struct {
	document, revision int
	edited             bool
}

// Ark sources the saved code on launch. Record document identities and
// revision counters only. Keeping a copy of each script would retain text
// even after a tab closes.
func (s *debugSession) captureDebugScripts(p *project) {
	if s.adapterID != integrations.R.DebugAdapterID {
		return
	}
	s.bindings.scripts = make(map[string]debugScriptVersion)
	for _, doc := range p.docs.list {
		if scienceSource(p, doc) == &integrations.R {
			s.bindings.scripts[doc.path] = debugScriptVersion{document: doc.id, revision: doc.view.Revision()}
		}
	}
}

// source() can open a helper in the debugger after launch. Remember the
// first edit even if this file had no tab or breakpoint at launch. A save
// or a closed tab cannot update the code already running in Ark.
func (a *App) invalidateDebugScript(p *project, doc *document) {
	for _, session := range p.debug.sessions {
		scripts := session.bindings.scripts
		if scripts == nil || scripts[doc.path].edited || scienceSource(p, doc) != &integrations.R {
			continue
		}
		scripts[doc.path] = debugScriptVersion{edited: true}
		if len(p.debug.breakpoints[doc.path]) > 0 {
			// Drop the old bindings once even if all breakpoints are above
			// the edit and the relocation below has no work to do.
			a.sendSessionBreakpoints(p, session, doc.path)
		}
	}
}

func (s *debugSession) sourceEdited(doc *document) bool {
	if s == nil || doc == nil || doc.view == nil {
		return false
	}
	version, ok := s.bindings.scripts[doc.path]
	return ok && (version.edited || doc.id != version.document || doc.view.Revision() != version.revision)
}

func (s *debugSession) sourcePathEdited(p *project, path string) bool {
	return s != nil && s.bindings.scripts != nil && (s.bindings.scripts[path].edited || s.sourceEdited(p.docs.byPath(path)))
}

// Core associates each asynchronous adapter report with its source request.
// Ignore unrelated kinds of breakpoint and lines the user has since removed.
func (s *debugSession) reportBreakpoint(p *project, report *core.DebugBreakpoint) {
	if report == nil || report.RequestedLine == nil || report.SourcePath == "" || p.debug.muted {
		return
	}
	path, line := report.SourcePath, *report.RequestedLine
	points := p.debug.breakpoints[path]
	at, found := breakpointIndex(points, line)
	if !found || points[at].disabled || s.sourcePathEdited(p, path) {
		return
	}
	if s.bindings.reports == nil {
		s.bindings.reports = make(map[string]map[int64]core.DebugBreakpoint)
	}
	byLine := s.bindings.reports[path]
	if byLine == nil {
		byLine = make(map[int64]core.DebugBreakpoint)
		s.bindings.reports[path] = byLine
	}
	// A short script can exit before the user opens the dialog. Keep the
	// refusal in that session's bounded console as well.
	b := *report
	b.Message = strings.TrimSpace(b.Message)
	if !b.Verified && b.Message != "" && b.Message != byLine[line].Message {
		p.debug.addOutput(debugFileName(path) + ":" + strconv.FormatInt(line, 10) + "  " + b.Message)
	}
	byLine[line] = b
}

func debugBreakpointMark(b core.DebugBreakpoint) editorview.BreakpointStatus {
	if b.Verified {
		return editorview.BreakpointSet
	}
	if b.Message != "" {
		return editorview.BreakpointRejected
	}
	return editorview.BreakpointPending
}

func (a *App) breakpointStatus(p *project, path string, point debugBreakpoint) (string, gfx.Color) {
	s := p.debug.activeSession()
	if point.disabled {
		return i18n.Shared(a.language(), "native.disabled.variant2"), a.colors.Text
	}
	if p.debug.muted {
		return "", gfx.Color{}
	}
	lang := a.language()
	if s == nil {
		if integrations.ForSource(path) == &integrations.R {
			return i18n.Shared(lang, "desktop.debug.breakpoint.pending"), a.colors.Subtle
		}
		return "", gfx.Color{}
	}
	if s.sourcePathEdited(p, path) {
		return i18n.Shared(lang, "desktop.debug.breakpoint.changed"), a.colors.Warning
	}
	b := s.bindings.reports[path][point.line]
	switch debugBreakpointMark(b) {
	case editorview.BreakpointRejected:
		return b.Message, a.colors.Warning
	case editorview.BreakpointPending:
		return i18n.Shared(lang, "desktop.debug.breakpoint.pending"), a.colors.Subtle
	}
	if b.Line != nil && *b.Line > 0 && *b.Line != point.line {
		return i18n.SharedFormat(lang, "desktop.debug.breakpoint.moved", map[string]string{
			"line": strconv.FormatInt(*b.Line, 10),
		}), a.colors.Success
	}
	return i18n.Shared(lang, "desktop.debug.breakpoint.verified"), a.colors.Success
}
