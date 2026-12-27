package workbench

import (
	"strconv"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/desktop/internal/shortcuts"
	"github.com/caovc/openide/integrations"
	"github.com/caovc/openide/integrations/rcode"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"
	"github.com/vivaui/viva/ui"
)

func (a *App) debugSelectionKeys() string {
	if key := a.scienceRScriptKey("science.run"); key.Valid() {
		return shortcuts.Keycaps(key)
	}
	return ""
}

func debugSelectionHint(lang i18n.Language, title, keys string) string {
	if keys == "" {
		return title
	}
	return i18n.SharedFormat(lang, "desktop.science.rExecution.actionKeys", map[string]string{"action": title, "keys": keys})
}

// A separate debugger also has an Evaluate Selection action. Make the
// destination of ordinary execution explicit while its frame is visible.
func (a *App) debugConsoleRunLabel(p *project, action string) string {
	if p.science.debugging == nil && a.hasPausedRDebugger(p) {
		return i18n.SharedFormat(a.language(), "desktop.science.debug.session.consoleAction", map[string]string{"action": action})
	}
	return action
}

type scienceRLabels struct {
	run, advance                                      keymap.Chord
	lang                                              i18n.Language
	expression, expressionHint, expressionTitle, keys string
	cell, cellHint, above, next                       string
}

// Line and column numbers are one-based and inclusive for display. Count
// Unicode characters only when identifying a statement within a short line.
func (v *scienceRPreview) location(lang i18n.Language, r rcode.Range) string {
	source := v.snapshot
	first, last := source.LineOf(r.Start), source.LineOf(max(r.Start, r.End-1))
	start, end := strconv.Itoa(first+1), strconv.Itoa(last+1)
	if first == last {
		lineStart := source.LineStart(first)
		if r.End-lineStart > 4096 {
			return start
		}
		line, _ := source.Substring(lineStart, r.End)
		start += ":" + strconv.Itoa(1+utf8.RuneCountInString(line[:r.Start-lineStart]))
		end += ":" + strconv.Itoa(utf8.RuneCountInString(line))
	}
	return i18n.SharedFormat(lang, "desktop.science.rExecution.location", map[string]string{"start": start, "end": end})
}

func (a *App) scienceRLabels(v *scienceRPreview, lang i18n.Language) *scienceRLabels {
	// Keymap and plugin ownership may change without an editor revision.
	run := a.scienceRScriptKey("science.run")
	var advance keymap.Chord
	if v.targets.Cells {
		advance = a.scienceRScriptKey("science.runCellAndAdvance")
	}
	l := &v.text
	if l.lang == lang && l.expressionTitle != "" && l.run == run && l.advance == advance {
		return l
	}
	*l = scienceRLabels{lang: lang, run: run, advance: advance}
	label := i18n.Shared(lang, "desktop.science.rExecution.expression")
	l.expressionTitle = i18n.Shared(lang, "desktop.science.rExecution.runExpression")
	if v.anchor != v.caret {
		label = i18n.Shared(lang, "desktop.science.rExecution.selection")
		l.expressionTitle = i18n.SharedFormat(lang, "desktop.science.menu.runSelection", map[string]string{"name": integrations.R.Name})
	}
	describe := func(title string, target rcode.Range) string {
		if target.End <= target.Start {
			return title
		}
		return i18n.SharedFormat(lang, "desktop.science.rExecution.actionRange", map[string]string{
			"action": title, "range": v.location(lang, target),
		})
	}
	if run.Valid() {
		l.keys = shortcuts.Keycaps(run)
	}
	l.expression = describe(label, v.targets.Expression)
	l.expressionHint = debugSelectionHint(lang, describe(l.expressionTitle, v.targets.Expression), l.keys)
	switch {
	case v.cancel != nil:
		l.expression = i18n.Shared(lang, "desktop.science.rExecution.scanning")
		l.expressionHint = l.expression
	case v.targets.Expression.Incomplete:
		l.expressionHint = i18n.Shared(lang, "desktop.science.rExecution.incomplete")
	case !v.targets.Expression.Ready():
		l.expression = i18n.Shared(lang, "desktop.science.rExecution.empty")
		l.expressionHint = i18n.Shared(lang, "desktop.science.rExecution.markers")
	}
	if v.targets.Cells {
		l.cell = describe(i18n.Shared(lang, "desktop.science.rExecution.cell"), v.targets.Cell)
		l.cellHint = describe(i18n.Shared(lang, "desktop.science.rExecution.runCell"), v.targets.Cell)
		if v.targets.Cell.Incomplete {
			l.cellHint = i18n.Shared(lang, "desktop.science.rExecution.incomplete")
		} else if !v.targets.Cell.Ready() {
			l.cell = i18n.Shared(lang, "desktop.science.rExecution.emptyCell")
		}
		l.above = describe(i18n.Shared(lang, "desktop.science.rExecution.runAbove"), v.targets.Above)
		l.next = i18n.Shared(lang, "desktop.science.rExecution.runNext")
		if advance.Valid() {
			l.next = debugSelectionHint(lang, l.next, shortcuts.Keycaps(advance))
		}
	}
	return l
}

func (a *App) scienceRExecutionBar(c ui.C, p *project, d *document) {
	if d.rChunks != nil && d.view != nil {
		d.view.SetFallbackLineAnnotations(a.scienceRChunkAnnotations(p, d))
	}
	if scienceRChunkDocument(p, d) {
		a.scienceRChunksBar(c, p, d)
		return
	}
	if d.large || d.view == nil || d.view.ReadOnly() || scienceSource(p, d) != &integrations.R {
		return
	}
	preview := a.scienceRPreview(p, d, false)
	lang := a.language()
	l := a.scienceRLabels(preview, lang)
	ready := !d.view.IsComposing() && !a.closingProject && !p.trust.asking && !p.science.busy && !p.science.sasFlowView.locked()
	keys := l.keys
	var selected scienceDebugSelection
	if p.science.debugging != nil {
		// The kernel is reserved. Only the selected document can offer
		// an explicit frame evaluation in place of ordinary execution.
		keys = ""
		if shown, ok := a.selectedDebugCode(p); ok && shown.doc == d && shown.inCurrentRSession(p) {
			selected = shown
			keys = a.debugSelectionKeys()
		}
	}
	button := func(mode scienceRunMode, icon gfx.Icon, title, caption, tooltip string) {
		k := c.KeyInt(int(mode))
		on := ready && preview.available(mode)
		evaluate := mode == scienceRunExpression && selected.doc != nil
		if evaluate {
			on = !p.debug.busyRLocals()
			icon, title = icons.SquareDashedMousePointer, selected.label(lang)
			caption, tooltip = title, debugSelectionHint(lang, title, keys)
		} else if p.science.debugging != nil {
			tooltip = i18n.Shared(lang, "desktop.science.debug.session.reserved")
		} else {
			tooltip = a.debugConsoleRunLabel(p, tooltip)
		}
		if preview.targets.Cells && !c.AtLeast(ui.Width(335)) {
			caption = ""
		}
		box := ui.Row(k).Height(24).Items(ui.Center).PadX(5).Gap(5).Shrink(0).Radius(a.theme.Metrics.RadiusItem())
		// Keep the hit stable while the caret moves within one expression.
		// A new range, source revision, frame or interpreter needs a new press.
		target := struct {
			document, revision int
			path               string
			session            scienceSessionTarget
			generation, trust  uint64
			code               rcode.Range
			enabled            bool
		}{document: d.id, revision: d.view.Revision(), path: d.path, generation: p.science.rGeneration, trust: p.trust.revision, code: preview.target(mode), enabled: on, session: scienceSessionTarget{client: p.science.client}}
		if evaluate {
			target.session.key = selected.controlKey()
		}
		hit := actionTargetID(c, "script-run/"+strconv.Itoa(int(mode)), target)
		box = box.HitWith(hit, title, gfx.HitOptions{Role: gfx.RoleButton, Cursor: gfx.PointerCursorHand}).
			Tooltip(tooltip).TooltipOn(ui.TooltipBottom).Disabled(!on)
		if caption != "" {
			box = box.Shrink(1).MinWidth(26)
		}
		a.chromeHover(box).Children(func() {
			color := a.colors.Subtle
			if evaluate && on {
				color = a.colors.Accent
			} else if mode == scienceRunExpression && on {
				color = a.colors.Success
			}
			ui.Icon(k, icon).Size(14, 14).Shrink(0).Color(color)
			if caption != "" {
				ui.Text(k, caption).Color(a.colors.Text).FontSize(a.theme.Metrics.FontSizeS).MinWidth(0).Ellipsis()
			}
		})
		if on && box.Clicked() {
			// FocusBind only observes a changed document ID. Clicking this
			// button leaves that ID unchanged but steals keyboard focus.
			// Return it explicitly so the next shortcut goes to the editor.
			if !d.hit.IsZero() {
				c.Canvas().RequestFocusOnce(d.hit)
			}
			if evaluate {
				c.After(func() { a.evaluateScienceSelection(p, selected, false) })
				return
			}
			c.After(func() {
				if a.project == p && p.selectedDocument(d.group) == d && d.rRun == preview && d.view != nil &&
					p.science.rGeneration == target.generation && p.trust.revision == target.trust && p.science.debugging == nil &&
					p.science.client == target.session.client && d.path == target.path && d.view.Revision() == target.revision {
					anchor, caret := d.view.SelectionOffsets()
					if !preview.matches(d.view.TextSnapshot(), anchor, caret) {
						return
					}
					p.docs.group = d.group
					a.focusDocument(d.id)
					a.runSciencePart(p, d, mode)
				}
			})
		}
	}
	ui.Container(c).Row().FillWidth().Height(28).Shrink(0).PadX(4).Gap(2).Items(ui.Center).Clip().Children(func() {
		debug := a.scriptDebugAction(p, d)
		inlineDebug := debug.key != "" && c.AtLeast(ui.Width(440)) && (!preview.targets.Cells || c.AtLeast(ui.Width(550)))
		button(scienceRunExpression, icons.Play, l.expressionTitle, l.expression, l.expressionHint)
		if preview.targets.Cells {
			ui.Row(c).Size(1, 14).Shrink(0).Background(a.colors.Line)
			button(scienceRunCell, icons.Braces, i18n.Shared(lang, "desktop.science.rExecution.runCell"), l.cell, a.scienceRScriptHint("science.runCell", l.cellHint))
			ui.Spacer(c)
			var above, advance string
			if c.AtLeast(ui.Width(795)) || !inlineDebug && c.AtLeast(ui.Width(590)) {
				above = i18n.Shared(lang, "desktop.science.rExecution.above")
				advance = i18n.Shared(lang, "desktop.science.rExecution.advance")
			}
			button(scienceRunAbove, icons.ArrowUp, i18n.Shared(lang, "desktop.science.rExecution.runAbove"), above, a.scienceRScriptHint("science.runCellsAbove", l.above))
			button(scienceRunNext, icons.ArrowDownToLine, i18n.Shared(lang, "desktop.science.rExecution.runNext"), advance, l.next)
		} else if c.AtLeast(ui.Width(260)) {
			ui.Spacer(c)
			if keys != "" {
				ui.Text(c, keys).Color(a.colors.Subtle).FontSize(a.theme.Metrics.FontSizeS).Shrink(0).PadX(6)
			}
		}
		if inlineDebug {
			a.scriptDebugButton(c, p, debug)
			debug = scienceScriptDebug{}
		}
		a.scienceRSectionMenu(c, p, d, ready && preview.available(scienceRunFile), debug)
		ui.Row(c).Absolute().Left(0).Right(0).Bottom(0).Height(1).Background(a.colors.Line)
	})
}
