package workbench

import (
	"fmt"
	"strconv"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// Mark the single DAP result itself. Do not copy the expression, result
// or error into the transcript, the R command history or another session.
type debugConsoleResult struct {
	owner   *scienceDebugConsole
	frameID int64
	scalar  bool
}

func (a *App) consoleFrameResult(p *project) *debugWatchEntry {
	s, d := &p.science, &p.debug
	entry := d.watch.evaluated
	if entry == nil || entry.console == nil || s.debugging == nil || !a.hasPausedRDebugger(p) ||
		d.activeSession() != s.debugging || s.debugging.console != entry.console.owner ||
		!entry.console.owner.matches(p) || p.trust.asking || p.standalone || p.remote != nil ||
		entry.console.frameID != d.frames[d.vars.frame].ID {
		return nil
	}
	return entry
}

// A local expression must have been an ordinary, unambiguous loaded
// scalar before evaluation. Calls, hidden names and compound code (even
// when they produce a number) stay in the explicit debugger view.
func (d *debugState) canPreviewConsoleResult(expression string) bool {
	if len(expression) > 72 || !d.hasLocalFrame() || scienceRReservedWord(expression) {
		return false
	}
	atoms := scienceHelpEditorAtoms(expression)
	return len(atoms) == 1 && atoms[0].kind == scienceHelpEditorName &&
		atoms[0].text == expression && d.previewDebugScalar(expression) != nil
}

func (a *App) showConsoleFrameResult(p *project, shown *debugWatchEntry) {
	if shown == nil || a.consoleFrameResult(p) != shown {
		return
	}
	v := &p.science.panels
	if input := v.prompt.GetEditor(); input != nil && input.CompositionActive() {
		return
	}
	v.suggestions.close()
	p.scienceLayout.expanded = ""
	p.debug.section = debugSectionThreads
	a.openToolWindow(itemDebug)
}

// Share the fixed-height status row with Background Jobs, never taking
// space from the editor. With an active job keep the job's own controls.
func (a *App) drawConsoleFrameResult(c ui.C, p *project, entry *debugWatchEntry, compact bool) {
	d, lang := &p.debug, a.language()
	number := strconv.Itoa(d.vars.frame + 1)
	label := i18n.SharedFormat(lang, "desktop.science.debug.session.lastResult", map[string]string{"number": number})
	text := i18n.Shared(lang, "desktop.science.debug.evaluationResult")
	icon, color := icons.Variable, a.colors.Accent
	pending := d.pendingRExpression(entry)
	switch {
	case pending:
		text = i18n.Shared(lang, "desktop.science.debug.evaluating")
	case entry.failure != "":
		text = i18n.Shared(lang, "desktop.science.debug.session.draftError")
		icon, color = icons.CircleAlert, a.theme.Danger
	case entry.console.scalar && debugScalarLiteral(entry.typeName, entry.value):
		text = entry.expression + " = " + entry.value
		icon, color = a.debugRTypeIcon(entry.typeName)
	}
	hint := label + " · " + text
	editor := p.science.panels.prompt.GetEditor()
	disabled := editor != nil && editor.CompositionActive()
	key := fmt.Sprintf("console-result/%s/%d/%d/%s", d.activeSession().id, d.vars.selection, entry.console.frameID, entry.request)
	box := ui.Row(c.Part("console-result")).Height(shellHideSize).Items(ui.Center).PadX(5).Gap(5).Radius(a.theme.Metrics.RadiusItem()).
		HitWith(ui.ID(c.Key(key)), label, gfx.HitOptions{Role: gfx.RoleButton, Cursor: gfx.PointerCursorHand, Hint: hint}).
		Tooltip(hint).TooltipOn(ui.TooltipTop).Disabled(disabled)
	if compact {
		box.Width(shellHideSize).Shrink(0)
	} else {
		box.Grow(1).MinWidth(0)
	}
	a.chromeHover(box).Children(func() {
		if pending {
			ui.Spinner(c).Size(14, 14).Shrink(0)
		} else {
			ui.Icon(c, icon).Size(14, 14).Shrink(0).Color(color)
		}
		if !compact {
			if c.AtLeast(ui.Width(410)) {
				ui.Text(c, i18n.SharedFormat(lang, "desktop.science.debug.session.frameButton", map[string]string{"number": number})).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).Shrink(0)
			}
			ui.Text(c, text).Grow(1).MinWidth(0).Ellipsis().Color(a.colors.Text)
			ui.Icon(c, icons.ChevronRight).Size(14, 14).Shrink(0).Color(a.colors.Subtle)
		}
	})
	if !disabled && box.Clicked() {
		current := a.debugViewActionGuard(p)
		c.After(func() {
			if current() {
				a.showConsoleFrameResult(p, entry)
			}
		})
	}
}
