package workbench

import (
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/desktop/internal/treelist"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

const scienceConsoleVisibleRows = 7

func (a *App) scienceConsoleChoices(c ui.C, list *ui.ListState, count int, label, keys string, item func(int) scienceSuggestionRow, pick func(int), preview consoleSnapshotPreview) {
	if count == 0 {
		ui.Text(c, a.text.Console.NoMatches).Color(a.colors.Subtle).Pad(10)
		return
	}
	ui.List(c.Part("choices"), list, count, func(row ui.ListRow) {
		choice := item(row.Index)
		name, detail := choice.name, choice.detail
		box := a.scienceListRow(row)
		box.HitWith(box.N().ID, name, gfx.HitOptions{Role: gfx.RoleButton, SkipFocus: true})
		box.Children(func() {
			ui.Icon(row.C, choice.icon).Color(choice.color).Size(treelist.Icon, treelist.Icon).Shrink(0)
			ui.Text(row.C, name).Mono().Ellipsis().EllipsisTooltip(true).Grow(1).MinWidth(0).Color(a.colors.Text)
			if detail != "" {
				color := a.colors.Subtle
				if row.Selected() {
					color = a.colors.Text
				}
				ui.Text(row.C, detail).FontSize(a.theme.Metrics.FontSizeS).Ellipsis().EllipsisTooltip(true).MaxWidthPercent(42).Shrink(1).Color(color)
			}
		})
		if box.Clicked() {
			row.C.After(func() { pick(row.Index) })
		}
	}).Scrollbars().Label(label).FillWidth().Height(float32(min(count, scienceConsoleVisibleRows)) * (treelist.RowHeight + 4))
	if list.Selected() < 0 {
		list.Select(0)
	}
	a.scienceConsoleObjectPreview(c, preview)
	ui.Divider(c)
	ui.Row(c).FillWidth().Items(ui.Center).PadSides(5, 10, 5, 10).Children(func() {
		ui.Text(c, label).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).Ellipsis().Grow(1).MinWidth(0)
		ui.Text(c, keys).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).Ellipsis().EllipsisTooltip(true).MaxWidthPercent(95).Shrink(0)
	})
}

func (a *App) scienceSuggestions(c ui.C, s *scienceState, field ui.Box) {
	v := &s.panels
	m := &v.suggestions
	if !m.inCurrentFrame() {
		m.close()
		return
	}
	a.scienceConsoleSignature(c, s, field)
	if !m.open && m.ark == nil && m.members == nil {
		return
	}
	// A click on the completion button first focuses that button. The
	// prompt's focus request is applied only at the end of this paint.
	editor := v.editor
	if editor == nil || editor.String() != v.prompt.Text() || !(field.State().Focused || c.Canvas().FocusRequest() == v.fieldID) || !m.matches(editor) {
		m.close()
		return
	}
	if !m.open {
		return
	}
	a.showScienceSuggestions(c, field, m, s, a.consoleArkService(a.project) != nil, func(index int) {
		a.pickConsoleSuggestion(s, index)
	}, components.PopoverTop)
}

func (a *App) showScienceSuggestions(c ui.C, field ui.Box, m *scienceConsoleSuggestions, s *scienceState, attached bool, pick func(int), side components.PopoverSide) {
	lang := a.language()
	spec := ui.PopoverSpec{Side: side, Align: ui.Start, Offset: 4, Width: min(420, max(220, c.Bounds().Width-24)), Padding: 2, Instant: true, KeepOpenOnAnchor: true}
	if ui.Popover(c.Part("suggestions"), field, &m.open, spec, func() {
		label := i18n.Shared(lang, "desktop.science.console.suggestions")
		keys := i18n.Shared(lang, "desktop.science.console.suggestionKeys")
		if m.acceptEnter {
			keys = i18n.Shared(lang, "desktop.science.console.manualKeys")
		}
		ui.Column(c).FillWidth().Children(func() {
			preview := consoleSnapshotPreviewFor(lang, s, m.edits.Items, m.selectedSuggestion())
			if m.frameCurrent != nil {
				preview = a.debugCompletionPreview(a.project, m)
			}
			preview = consoleCandidateHintPreview(attached, preview, m.edits.Items, m.selectedSuggestion(), m.signature)
			a.scienceConsoleChoices(c, &m.list, len(m.edits.Items), label, keys, func(i int) scienceSuggestionRow {
				item := candidateForDisplay(attached, m.edits.Items[i], m.signature)
				if m.frameCurrent != nil && !attached && (item.Kind == integrations.ConsoleVariable || item.Kind == integrations.ConsoleColumn) {
					return a.debugCompletionRow(item)
				}
				source := item.Source
				if source == "" {
					source = i18n.Shared(lang, "desktop.science.console.global")
				}
				icon, name, detail := consoleSuggestionChoice(lang, item, source)
				return scienceSuggestionRow{icon, a.colors.Subtle, name, withConsoleNote(detail, item.Documentation)}
			}, pick, preview)
			m.syncSelection(c)
		})
	}) {
		m.close()
	}
}

func consoleSuggestionChoice(lang i18n.Language, item integrations.ConsoleSuggestion, source string) (gfx.Icon, string, string) {
	detail := item.Type
	if detail == "" {
		detail = item.Detail
	}
	switch item.Kind {
	case integrations.ConsoleSlot:
		text := source + " · " + i18n.Shared(lang, "desktop.science.console.slot")
		if detail != "" {
			text += " · " + detail
		}
		return icons.Component, item.Label, text
	case integrations.ConsoleColumn:
		if detail == "" {
			detail = i18n.Shared(lang, "desktop.science.console.column")
		}
		return icons.Columns2, item.Label, source + " · " + detail
	case integrations.ConsoleFunction:
		text := source + " · " + i18n.Shared(lang, "desktop.science.console.function")
		if item.Detail != "" {
			text += " · " + item.Detail
		}
		return icons.SquareFunction, item.Label, text
	case integrations.ConsoleArgument:
		text := source + " · " + i18n.Shared(lang, "desktop.science.console.argument")
		if item.Detail != "" {
			text += " · " + item.Detail
		}
		return icons.Variable, item.Label, text
	case integrations.ConsoleExport:
		text := source
		if detail != "" {
			text += " · " + detail
		}
		return icons.Variable, item.Label, text
	case integrations.ConsolePackageName:
		return icons.Package, item.Label, i18n.Shared(lang, "desktop.science.console.package")
	case integrations.ConsoleHistory:
		return icons.History, item.Label, i18n.Shared(lang, "desktop.science.console.recent")
	default:
		if detail == "" {
			detail = i18n.Shared(lang, "desktop.science.console.variable")
		}
		return icons.Variable, item.Label, source + " · " + detail
	}
}

// scienceConsoleSignature shows the usage line and short help returned for this
// draft. When that answer names the active parameter, the usage line highlights
// it. A missing language service, or an answer with no active parameter, leaves
// the usage line as one unhighlighted run.
func (a *App) scienceConsoleSignature(c ui.C, s *scienceState, field ui.Box) {
	v := &s.panels
	sig := &v.suggestions.signature
	if !sig.shown || sig.label == "" {
		return
	}
	// The open completion list already shows this answer on the selected
	// candidate. A second popover would compete with that list for focus.
	if v.suggestions.open {
		return
	}
	if editor := v.editor; !sig.current(editor) || v.prompt.Text() != editor.String() || a.consoleArkService(a.project) == nil {
		sig.hide()
		return
	}
	if !(field.State().Focused || c.Canvas().FocusRequest() == v.fieldID) {
		return
	}
	a.showScienceSignature(c, field, sig)
}

func (a *App) showScienceSignature(c ui.C, field ui.Box, sig *consoleSignature) {
	lang := a.language()
	title := i18n.Shared(lang, "desktop.semantics.signatureHelp")
	width := min(signatureHelpMaxWidth, max(signatureHelpMinWidth, c.Bounds().Width-24))
	spec := ui.PopoverSpec{Side: components.PopoverTop, Align: ui.Start, Offset: 4, Width: width, Padding: 8, Instant: true, KeepOpenOnAnchor: true}
	if ui.Popover(c.Part("signature"), field, &sig.shown, spec, func() {
		ui.Column(c).FillWidth().Gap(4).
			HitWith(ui.ID(c.Part("signature-card")), title, gfx.HitOptions{Role: gfx.RoleGroup, SkipFocus: true}).
			Children(func() {
				ui.Text(c, i18n.Shared(lang, "desktop.science.console.signature.help")).FontSize(11).Color(a.colors.Subtle)
				// A long default or identifier may consume the whole line. Give
				// it a wrapping row while keeping the function name in view.
				const activePadding, contextWidth = 3, 64
				inlineRoom := width - 2*(spec.Padding+activePadding) - contextWidth
				wide := sig.highlighted != "" && c.Canvas().TextWidthStyle(sig.highlighted, gfx.TextStyle{
					Mono: true, Size: 12, Weight: gfx.WeightBold,
				}) > inlineRoom
				if sig.highlighted == "" || wide {
					ui.Text(c, sig.label).Mono().FillWidth().Ellipsis().EllipsisTooltip(true).FontSize(12).Color(a.colors.Text)
					if wide {
						ui.Text(c.Part("active-param"), sig.highlighted).Mono().FillWidth().FontSize(12).Weight(gfx.WeightBold).
							Color(a.colors.Text).PadX(activePadding).PadY(1).Radius(3).Background(a.colors.Active).
							LineHeight(17).MaxLines(3).EllipsisTooltip(true)
					}
				} else {
					ui.Row(c).FillWidth().Items(ui.Center).Gap(0).Clip().Children(func() {
						a.drawSignatureParameter(c, sig.prefix, sig.highlighted, sig.suffix)
					})
				}
				if sig.parameterDoc != "" {
					ui.Wrap(c, sig.parameterDoc).FillWidth().FontSize(12).LineHeight(17).Color(a.colors.Text)
				}
				if sig.documentation != "" && sig.documentation != sig.parameterDoc {
					ui.Wrap(c, sig.documentation).FillWidth().FontSize(11).LineHeight(16).Color(a.colors.Subtle)
				}
			})
	}) {
		sig.hide()
	}
}

// consoleSnapshotPreview is the variable-panel text already stored for the
// highlighted completion. A data-frame-like object contributes its type and
// its stored dimensions; any other object contributes its short summary.
type consoleSnapshotPreview struct {
	typeName, value string
}

// consoleSnapshotPreviewFor reads the current object snapshot. It does not
// evaluate the draft, and a member after "$", "@" or "[[" keeps the name Ark
// already returned. An entry removed from that snapshot contributes no preview.
func consoleSnapshotPreviewFor(lang i18n.Language, s *scienceState, items []integrations.ConsoleSuggestion, selected int) consoleSnapshotPreview {
	// During a shared stop the last global snapshot can contain a
	// different object with the exact same name as a local binding.
	if s == nil || s.debugging != nil || len(items) == 0 {
		return consoleSnapshotPreview{}
	}
	if selected < 0 || selected >= len(items) {
		selected = 0
	}
	name := consoleSuggestionObjectName(items[selected])
	if name == "" {
		return consoleSnapshotPreview{}
	}
	object, ok := consoleSnapshotObject(s, name)
	if !ok {
		return consoleSnapshotPreview{}
	}
	return consoleObjectPreview(lang, object)
}

// candidateForDisplay keeps a language-server note. While Ark is attached, a
// signatureHelp answer replaces the parameter hint, and a local candidate
// does not show the static formals string in its place.
func candidateForDisplay(attached bool, item integrations.ConsoleSuggestion, sig consoleSignature) integrations.ConsoleSuggestion {
	if !attached || item.Kind != integrations.ConsoleFunction {
		return item
	}
	name := strings.TrimSuffix(item.Label, "()")
	if sig.shown && sig.candidate == name && sig.label != "" {
		item.Detail = sig.label
		if sig.documentation != "" || item.Documentation == "" {
			item.Documentation = sig.candidateHelp()
		}
		return item
	}
	if item.Source != "Ark" {
		item.Detail = ""
	}
	return item
}

// consoleCandidateHintPreview shows the selected function's parameter hint
// when the object snapshot has nothing to preview. Attached sessions show the
// signatureHelp usage and its short help. Detached sessions show the static
// formals string already stored on the candidate.
func consoleCandidateHintPreview(attached bool, preview consoleSnapshotPreview, items []integrations.ConsoleSuggestion, selected int, sig consoleSignature) consoleSnapshotPreview {
	if preview.typeName != "" || preview.value != "" || len(items) == 0 {
		return preview
	}
	if selected < 0 || selected >= len(items) {
		selected = 0
	}
	item := items[selected]
	if item.Kind != integrations.ConsoleFunction {
		return preview
	}
	name := strings.TrimSuffix(item.Label, "()")
	if attached {
		if sig.shown && sig.candidate == name && sig.label != "" {
			return consoleSnapshotPreview{typeName: sig.candidateHelp(), value: sig.label}
		}
		return preview
	}
	if item.Source != "Ark" && item.Detail != "" {
		return consoleSnapshotPreview{value: item.Detail}
	}
	return preview
}

func consoleSuggestionObjectName(item integrations.ConsoleSuggestion) string {
	switch item.Kind {
	case integrations.ConsoleSlot, integrations.ConsoleColumn, integrations.ConsoleHistory, integrations.ConsoleArgument, integrations.ConsolePackageName:
		return ""
	}
	name := item.Label
	if item.Kind == integrations.ConsoleFunction {
		name = strings.TrimSuffix(name, "()")
	}
	if name == "" || strings.Contains(name, "::") || strings.Contains(name, "$") || strings.Contains(name, "[") {
		return ""
	}
	return name
}

func consoleSnapshotObject(s *scienceState, name string) (datasession.Object, bool) {
	if object, ok := consoleObjectNamed(s.objects, name); ok {
		return object, true
	}
	return consoleObjectNamed(s.panels.objects.builtins, name)
}

func consoleObjectNamed(objects []datasession.Object, name string) (datasession.Object, bool) {
	for i := range objects {
		if objects[i].Name == name {
			return objects[i], true
		}
	}
	return datasession.Object{}, false
}

func consoleObjectPreview(lang i18n.Language, object datasession.Object) consoleSnapshotPreview {
	if object.Table {
		dims := object.Summary
		if dims == "" {
			dims = i18n.SharedFormat(lang, "desktop.science.grid.size", map[string]string{
				"rows":    strconv.Itoa(object.Rows),
				"columns": strconv.Itoa(object.Columns),
			})
		}
		return consoleSnapshotPreview{typeName: object.Type, value: dims}
	}
	return consoleSnapshotPreview{value: object.Summary}
}

func (a *App) scienceConsoleObjectPreview(c ui.C, preview consoleSnapshotPreview) {
	if preview.typeName == "" && preview.value == "" {
		return
	}
	small := a.theme.Metrics.FontSizeS
	ui.Column(c).FillWidth().PadX(10).PadY(4).Gap(2).Children(func() {
		if preview.typeName != "" {
			ui.Wrap(c, preview.typeName).FillWidth().FontSize(small).LineHeight(16).Color(a.colors.Subtle)
		}
		if preview.value != "" {
			ui.Wrap(c, preview.value).FillWidth().FontSize(small).LineHeight(16).Color(a.colors.Text)
		}
	})
}

// withConsoleNote puts the language server's documentation at the end of a row.
func withConsoleNote(detail, documentation string) string {
	note := truncateDisplayText(documentation, 180)
	if note == "" {
		return detail
	}
	if detail == "" {
		return note
	}
	return detail + " · " + note
}

func (a *App) scienceHistory(c ui.C, v *sciencePanels) {
	h, lang := &v.search, a.language()
	title := i18n.Shared(lang, "desktop.science.panels.history")
	anchor, clicked := a.toolIconButton(c.Part("history"), title, icons.History, h.open, len(v.history) == 0)
	if clicked {
		v.openHistory()
	}
	if !h.open {
		return
	}
	h.id = ui.ID(c.Part("history-filter"))
	spec := ui.PopoverSpec{Side: components.PopoverTop, Align: ui.End, Width: 460, Padding: 4, Instant: true, InitialFocusID: h.id}
	ui.Popover(c.Part("history-menu"), anchor, &h.open, spec, func() {
		label := i18n.Shared(lang, "desktop.science.console.historySearch")
		keys := i18n.Shared(lang, "desktop.science.console.historyKeys")
		ui.Column(c).FillWidth().Gap(4).Children(func() {
			field := ui.TextField(c, &h.field, label, label, ui.WithID(h.id)).Icon(icons.Search).FillWidth()
			v.filterHistory()
			a.scienceConsoleChoices(c, &h.list, len(h.depths), title, keys, func(i int) scienceSuggestionRow {
				return scienceSuggestionRow{icons.History, a.colors.Subtle, truncateDisplayText(v.history[len(v.history)-h.depths[i]], 96), ""}
			}, func(i int) { v.pickHistory(i, false) }, consoleSnapshotPreview{})
			if field.Submitted() {
				c.After(func() { v.pickHistory(h.list.Selected(), false) })
			}
		})
	})
}

func (a *App) scienceHintButton(c ui.C, s *scienceState) {
	if s.active() != &integrations.R {
		return
	}
	v, lang := &s.panels, a.language()
	label := i18n.Shared(lang, "desktop.science.console.hintButton")
	tooltip := label + "   " + i18n.Shared(lang, "desktop.science.console.hintShortcut")
	if a.consoleArkService(a.project) != nil {
		tooltip += "\n" + scienceConsoleSignatureHint(lang)
	}
	if _, clicked := a.iconButtonWithTooltip(c.Part("complete"), label, tooltip, icons.Braces, v.suggestions.open, false); clicked {
		c.After(func() {
			v.editor = v.prompt.GetEditor()
			v.search.open = false
			v.focusConsole = true
			a.manualScienceSuggestions(s)
		})
	}
}
