package workbench

import (
	"context"
	"crypto/sha256"
	"strconv"
	"strings"
	"unicode"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/editor/rope"
	"github.com/caovc/openide/desktop/internal/editorview"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
)

// Only the UI thread reads these. The requested positions belong to the
// project, while each adapter can bind them to different executable lines.
type debugBreakpointStatus struct {
	reports   map[string]map[int64]core.DebugBreakpoint
	rGroups   map[string]map[int64]*debugRPointGroup
	scripts   map[string]debugScriptVersion
	replacedR map[string]bool
	// Presence means the console already showed guidance for this
	// refusal. The value says whether it still fits the reported line.
	inlineBrace map[string]map[int64]bool
}

type debugScriptVersion struct {
	document, revision int
	edited             bool
	closed             *debugScriptDigest
	resend             bool
}

// Ark sources the saved code on launch. Document identity and revision
// suffice while a tab is open, with no need to scan the scripts at launch.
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

// Closing a clean tab is not an edit. Compare its decoded text on reopen
// without retaining the old document, keeping its editor alive, or reading
// the whole project. A fast reopen can start before the digest is ready.
type debugScriptDigest struct {
	ready chan struct{}
	sum   [sha256.Size]byte
	err   error
}

func debugScriptHash(text rope.Rope) ([sha256.Size]byte, error) {
	hash := sha256.New()
	_, err := text.WriteTo(hash)
	return [sha256.Size]byte(hash.Sum(nil)), err
}

func (digest *debugScriptDigest) matches(ctx context.Context, text rope.Rope) (bool, error) {
	select {
	case <-ctx.Done():
		return false, ctx.Err()
	case <-digest.ready:
	}
	if digest.err != nil {
		return false, digest.err
	}
	sum, err := debugScriptHash(text)
	return err == nil && sum == digest.sum, err
}

func (a *App) closingDebugScript(p *project, doc *document) {
	if len(p.debug.sessions) == 0 || doc.large || doc.scratch || scienceSource(p, doc) != &integrations.R || doc.dirty() {
		return
	}
	var digest *debugScriptDigest
	for _, s := range p.debug.sessions {
		if s.bindings.scripts == nil || s.sourceEdited(doc) {
			continue
		}
		if digest == nil {
			digest = &debugScriptDigest{ready: make(chan struct{})}
		}
		s.bindings.scripts[doc.path] = debugScriptVersion{document: doc.id, revision: doc.view.Revision(), closed: digest}
	}
	if digest != nil {
		text := doc.view.TextSnapshot()
		a.background(p, debugOperationTimeout, func(context.Context) func(*App) {
			digest.sum, digest.err = debugScriptHash(text)
			close(digest.ready)
			return nil
		})
	}
}

func (a *App) reopenedDebugScript(p *project, doc *document) {
	if len(p.debug.sessions) == 0 || doc.large || doc.scratch || scienceSource(p, doc) != &integrations.R {
		return
	}
	path, id, revision := doc.path, doc.id, doc.view.Revision()
	for _, s := range p.debug.sessions {
		digest := s.bindings.scripts[path].closed
		if digest == nil {
			continue
		}
		text := doc.view.TextSnapshot()
		a.background(p, debugOperationTimeout, func(ctx context.Context) func(*App) {
			same, err := digest.matches(ctx, text)
			return func(a *App) {
				current := p.docs.byPath(path)
				version := s.bindings.scripts[path]
				if !p.debug.hasSession(s) || version.closed != digest || current == nil ||
					current.id != id || current.view.Revision() != revision {
					return
				}
				if err != nil {
					a.backgroundFailed("debug_source", documentLogError(err))
				}
				if !same {
					a.invalidateSessionScript(p, s, path)
					return
				}
				a.bindReopenedDebugScript(p, s, current)
			}
		})
	}
}

// Either a normal open or a stack-frame reveal can finish verifying the
// script first. Restore any breakpoint changes made while it was unbound.
func (a *App) bindReopenedDebugScript(p *project, s *debugSession, doc *document) {
	resend := s.bindings.scripts[doc.path].resend
	s.bindings.scripts[doc.path] = debugScriptVersion{document: doc.id, revision: doc.view.Revision()}
	if resend {
		a.sendSessionBreakpoints(p, s, doc.path)
	}
}

// source() can open a helper in the debugger after launch. Remember the
// first edit even if this file had no tab or breakpoint at launch. A save
// or a closed tab cannot update the code already running in Ark.
func (a *App) invalidateDebugScript(p *project, doc *document) {
	if scienceSource(p, doc) != &integrations.R {
		return
	}
	for _, session := range p.debug.sessions {
		a.invalidateSessionScript(p, session, doc.path)
	}
}

func (a *App) invalidateSessionScript(p *project, session *debugSession, path string) {
	scripts := session.bindings.scripts
	if scripts == nil || scripts[path].edited {
		return
	}
	scripts[path] = debugScriptVersion{edited: true}
	if len(p.debug.breakpoints[path]) > 0 || session.until != nil && session.until.point.path == path {
		// Drop the old bindings once even if all breakpoints are above
		// the edit and the relocation below has no work to do.
		a.sendSessionBreakpoints(p, session, path)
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

// Same-named R scripts can be sourced from several directories. Keep
// their requested paths as identities and qualify only the labels that
// collide. The dialog counts names once for all its rows. A single edit
// or refusal needs only a scan up to the first match.
func (p *project) debugBreakpointFile(path string, counts map[string]int) string {
	name := debugFileName(path)
	if len(p.debug.breakpoints) < 2 || integrations.ForSource(path) != &integrations.R {
		return name
	}
	duplicate := counts[name] > 1
	if counts == nil {
		for other, points := range p.debug.breakpoints {
			if other != path && len(points) != 0 && debugFileName(other) == name {
				duplicate = true
				break
			}
		}
	}
	if !duplicate {
		return name
	}
	if relative, ok := projectRelative(p.root, path); ok {
		return relative
	}
	// An external script does not belong under the project root.
	return path
}

// Ark can leave new breakpoints unverified in code already loaded by
// source(), even on a later call to the same function. Remember evidence
// of a load when replacing the file's points, before discarding the old
// reports. Do not ascribe this to merely opening a source tab at startup.
func (s *debugSession) replacingRBreakpoints(d *debugState, path string) {
	if s.adapterID != integrations.R.DebugAdapterID {
		return
	}
	if len(d.breakpoints[path]) == 0 {
		delete(s.bindings.replacedR, path)
		return
	}
	if s.bindings.replacedR[path] {
		return
	}
	frames := s.view.frames
	if d.activeSession() == s {
		frames = d.frames
	}
	loaded := false
	for _, frame := range frames {
		if frame.SourcePath == path && frame.SourceReference == nil {
			loaded = true
			break
		}
	}
	if !loaded {
		for _, point := range s.bindings.reports[path] {
			if point.Verified {
				loaded = true
				break
			}
		}
	}
	if loaded {
		if s.bindings.replacedR == nil {
			s.bindings.replacedR = make(map[string]bool)
		}
		s.bindings.replacedR[path] = true
	}
}

// Core associates each asynchronous adapter report with its source request.
// Ignore unrelated kinds of breakpoint and lines the user has since removed.
// Report whether the refusal needs its line-specific guidance checked.
func (s *debugSession) reportBreakpoint(p *project, report *core.DebugBreakpoint) bool {
	if report == nil || report.RequestedLine == nil || report.SourcePath == "" || p.debug.muted {
		return false
	}
	path, line := report.SourcePath, *report.RequestedLine
	points := p.debug.breakpoints[path]
	at, found := breakpointIndex(points, line)
	if !found || points[at].disabled || s.sourcePathEdited(p, path) || s.ambiguousSource(path) != "" {
		return false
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
	previous := byLine[line]
	rejected := !b.Verified && b.Message != ""
	fresh := previous.Verified || b.Message != previous.Message
	if !rejected || fresh {
		delete(s.bindings.inlineBrace[path], line)
	}
	if rejected && fresh {
		p.debug.addOutput(p.debugBreakpointFile(path, nil) + ":" + strconv.FormatInt(line, 10) + "  " + b.Message)
	}
	byLine[line] = b
	if s.adapterID == integrations.R.DebugAdapterID {
		s.bindings.groupRPoint(path, points, points[at], previous, b)
	}
	// Ark can repeat the refusal while changing only the bound line.
	// An omitted line refers to the requested position.
	if b.Line != nil && *b.Line != line {
		if s.bindings.inlineBrace[path][line] {
			s.bindings.inlineBrace[path][line] = false
		}
		return false
	}
	return rejected && (fresh || previous.Line != nil && *previous.Line != line)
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

// Bound each expression separately so long conditions and watches leave
// room for the other fields on the row. Show line breaks and terminal
// controls as plain text, without changing the original expression.
func debugExpressionPreview(text string) string {
	left := 72
	var out strings.Builder
	for _, r := range text {
		if unicode.IsPrint(r) {
			if left == 0 {
				out.WriteRune('…')
				break
			}
			out.WriteRune(r)
			left--
			continue
		}
		quoted := strconv.QuoteRune(r)
		escaped := quoted[1 : len(quoted)-1]
		if len(escaped) > left {
			out.WriteRune('…')
			break
		}
		out.WriteString(escaped)
		left -= len(escaped)
	}
	return out.String()
}

// A conditional log point can have all three settings. Both the keyboard
// description and gutter hover show them without evaluating expressions.
func (a *App) debugBreakpointDetails(p *project, path string, point debugBreakpoint, summary string) string {
	if point.condition == "" && point.hitCondition == "" && point.logMessage == "" ||
		!(debugBreakpointEdit{path: path}).usesArk(p) {
		return summary
	}
	t := a.text.Debug.Breakpoint
	lines := []string{summary}
	if point.condition != "" {
		lines = append(lines, t.Condition+" · "+debugExpressionPreview(point.condition))
	}
	if point.hitCondition != "" {
		// Ark starts stopping or logging at this number of matches and
		// continues doing so on every later matching visit.
		lines = append(lines, t.HitCondition+" ≥ "+debugExpressionPreview(point.hitCondition))
	}
	if point.logMessage != "" {
		lines = append(lines, t.LogMessage+" · "+debugExpressionPreview(point.logMessage))
	}
	return strings.Join(lines, "\n")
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
	if other := s.ambiguousSource(path); other != "" {
		return a.ambiguousSourceMessage(other), a.colors.Warning
	}
	b := s.bindings.reports[path][point.line]
	switch debugBreakpointMark(b) {
	case editorview.BreakpointRejected:
		if s.bindings.inlineBrace[path][point.line] {
			return b.Message + "\n" + i18n.Shared(lang, "desktop.science.debug.inlineBrace"), a.colors.Warning
		}
		return b.Message, a.colors.Warning
	case editorview.BreakpointPending:
		if s.adapterID == integrations.R.DebugAdapterID && scienceDebugURIName(path) != path {
			return i18n.Shared(lang, "desktop.science.debug.pathPending"), a.colors.Warning
		}
		if s.adapterID == integrations.R.DebugAdapterID && b.RequestedLine != nil && s.bindings.replacedR[path] {
			return i18n.Shared(lang, "desktop.science.debug.breakpointAfterLoad"), a.colors.Warning
		}
		return i18n.Shared(lang, "desktop.debug.breakpoint.pending"), a.colors.Subtle
	}
	if s.bindings.rGroups != nil {
		line := verifiedRLine(b, point.line)
		if group := s.bindings.rGroups[path][line]; group.overlaps() {
			return a.rBreakpointOverlap(line) + " · " + a.rPointRequests(group), a.colors.Warning
		}
	}
	if b.Line != nil && *b.Line > 0 && *b.Line != point.line {
		if point.logMessage != "" && s.adapterID == integrations.R.DebugAdapterID {
			return i18n.SharedFormat(lang, "desktop.science.debug.logMoved", map[string]string{
				"line": strconv.FormatInt(*b.Line, 10),
			}), a.colors.Success
		}
		return i18n.SharedFormat(lang, "desktop.debug.breakpoint.moved", map[string]string{
			"line": strconv.FormatInt(*b.Line, 10),
		}), a.colors.Success
	}
	return i18n.Shared(lang, "desktop.debug.breakpoint.verified"), a.colors.Success
}
