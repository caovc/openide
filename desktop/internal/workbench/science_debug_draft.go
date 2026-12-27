package workbench

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
)

// A paused console never submits to the ordinary R prompt. The explicit
// frame action uses the same one-shot evaluator as an editor selection.
type debugConsoleDraft struct {
	session                              *debugSession
	frame                                int
	frameID                              int64
	selection, serial, generation, trust uint64
	editor                               *text.Editor
	source, expression                   string
	span                                 text.Range
	caret                                int
}

func (a *App) consoleDraftTarget(p *project) (debugConsoleDraft, bool) {
	s, d := &p.science, &p.debug
	if s.debugging == nil || !a.hasPausedRDebugger(p) || d.activeSession() != s.debugging ||
		!s.debugging.console.matches(p) || p.standalone || p.remote != nil {
		return debugConsoleDraft{}, false
	}
	v := &s.panels
	editor := v.prompt.GetEditor()
	if editor == nil {
		return debugConsoleDraft{}, false
	}
	span, source := editor.Selection(), editor.String()
	expression := source
	if span.Start != span.End {
		// Viva counts runes. A blank explicit selection must never fall back
		// to executing the rest of a multi-line draft.
		expression = source[editor.ByteOffset(span.Start):editor.ByteOffset(span.End)]
	}
	draft := debugConsoleDraft{
		session: s.debugging, frame: d.vars.frame, frameID: d.frames[d.vars.frame].ID, selection: d.vars.selection, serial: d.vars.sourceSerial,
		generation: s.rGeneration, trust: p.trust.revision, editor: editor, source: source, expression: strings.TrimSpace(expression),
		span: span, caret: editor.Caret(),
	}
	return draft, draft.expression != "" && !p.trust.asking && !d.busyRLocals() && !v.search.open && !editor.CompositionActive() && editor.SelectionCount() == 1
}

func (a *App) evaluateConsoleDraft(p *project, shown debugConsoleDraft) {
	if current, ok := a.consoleDraftTarget(p); !ok || current != shown {
		return
	}
	if len(shown.expression) > scienceCodeLimit {
		a.notify(i18n.Shared(a.language(), "desktop.science.tooLarge"))
		return
	}
	v := &p.science.panels
	v.suggestions.close()
	v.focusConsole = true
	result := &debugConsoleResult{owner: shown.session.console, frameID: shown.frameID, scalar: p.debug.canPreviewConsoleResult(shown.expression)}
	entry := a.evaluateDebugOnce(p, shown.expression, false)
	entry.console = result
}

func (a *App) debugConsoleDraftNotice(p *project) string {
	lang := a.language()
	if draft, ready := a.consoleDraftTarget(p); ready && draft.span.Start != draft.span.End {
		if keys := a.debugSelectionKeys(); keys != "" {
			return i18n.SharedFormat(lang, "desktop.science.debug.session.selectionKeys", map[string]string{
				"number": strconv.Itoa(draft.frame + 1), "keys": keys,
			})
		}
	}
	return i18n.Shared(lang, "desktop.science.debug.session.draft")
}

func (a *App) debugConsoleDraftButton(c ui.C, p *project, draft debugConsoleDraft, enabled bool) bool {
	if draft.session == nil {
		return false
	}
	// Neither the draft nor its potentially sensitive selection belongs in
	// a widget ID. Invalidate held presses on text, IME and target changes.
	version := ui.State[struct {
		source   string
		revision uint64
	}](c, "draft-revision")
	if version.source != draft.source {
		version.source = draft.source
		version.revision++
	}
	key := fmt.Sprintf("draft/%s/%d/%d/%d/%d/%d/%d/%d/%d/%d/%t", draft.session.id, draft.frameID, draft.selection, draft.serial, draft.generation, draft.trust, version.revision, draft.span.Start, draft.span.End, draft.caret, enabled)
	number := strconv.Itoa(draft.frame + 1)
	lang := a.language()
	title := i18n.SharedFormat(lang, "desktop.science.debug.session.evaluateDraft", map[string]string{"number": number})
	if draft.span.Start != draft.span.End {
		title = i18n.SharedFormat(lang, "desktop.science.debug.session.evaluateSelection", map[string]string{"number": number})
	}
	hint := title
	if enabled && draft.span.Start != draft.span.End {
		hint = debugSelectionHint(lang, title, a.debugSelectionKeys())
	}
	color := a.colors.Accent
	if !enabled {
		color = a.colors.Subtle
	}
	box := ui.Row(c.Part("frame")).Height(shellHideSize).PadX(5).Gap(4).Items(ui.Center).Shrink(0).Radius(a.theme.Metrics.RadiusItem()).
		HitWith(ui.ID(c.Key(key)), title, gfx.HitOptions{Role: gfx.RoleButton, Cursor: gfx.PointerCursorHand, Hint: hint}).
		Tooltip(hint).TooltipOn(ui.TooltipTop).Disabled(!enabled)
	a.chromeHover(box).Children(func() {
		ui.Icon(c, icons.SquareDashedMousePointer).Size(14, 14).Shrink(0).Color(color)
	})
	if enabled && box.Clicked() {
		c.After(func() { a.evaluateConsoleDraft(p, draft) })
	}
	return true
}
