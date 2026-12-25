package workbench

import (
	"slices"
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/ui"
)

// Share command storage with Ctrl+R, but keep each surface's query and
// selection independent. The bounded history can roll over at the same length.
type scienceHistoryPane struct {
	query, applied   string
	snapshot, labels []string
	depths           []int
	list             ui.ListState
	preview          scienceTranscript
	confirming       bool
	file             *scienceHistoryFile
}

func (h *scienceHistoryPane) filter(history []string) {
	if h.query == h.applied && slices.Equal(history, h.snapshot) {
		return
	}
	h.applied, h.snapshot = h.query, slices.Clone(history)
	h.depths, h.labels = nil, nil
	needle := strings.ToLower(strings.TrimSpace(h.query))
	for i := len(history) - 1; i >= 0; i-- {
		if needle == "" || strings.Contains(strings.ToLower(history[i]), needle) {
			h.depths = append(h.depths, len(history)-i)
			h.labels = append(h.labels, truncateDisplayText(history[i], 180))
		}
	}
	h.list.Label = func(i int) string { return h.labels[i] }
	h.list.Select(0)
	h.list.ScrollTo(0, ui.ListStart)
}

func (a *App) editScienceHistory(p *project, depth int, insert bool) {
	v := &p.science.panels
	if p != a.project || p.science.active() != &integrations.R || depth < 1 || depth > len(v.history) {
		return
	}
	// A session may receive its first command before the prompt is painted.
	if v.prompt.GetEditor() == nil {
		v.prompt.SetText("")
	}
	editor := v.prompt.GetEditor()
	if editor.CompositionActive() {
		return
	}
	v.suggestions.close()
	v.search.open = false
	if insert {
		a.performed("science.history.insert", surfaceButton)
		editor.ReplaceRange(editor.Selection(), v.history[len(v.history)-depth])
		v.depth, v.draft = 0, ""
	} else {
		a.performed("science.history.recall", surfaceButton)
		v.recall(depth)
	}
	a.selectScienceTool(p, itemScience)
}

func (v *sciencePanels) canClearHistory() bool {
	editor := v.prompt.GetEditor()
	return v.historyPane.file == nil && len(v.history) != 0 && (editor == nil || !editor.CompositionActive())
}

func (v *sciencePanels) clearHistory() {
	if !v.canClearHistory() {
		return
	}
	// A recalled line belongs to history. Return to the user's unsent
	// draft and its caret before dropping the commands used for navigation.
	v.recall(0)
	v.history, v.draftCaret = nil, 0
	v.suggestions.close()
	v.search = scienceConsoleSearch{}
	v.historyPane = scienceHistoryPane{}
}

// A trust prompt can outlive the selected command or its R session.
func (a *App) runSelectedHistory(p *project, generation uint64, depth int, code string) {
	selected := func() bool {
		if a.project != p || a.closingProject || p.science.rGeneration != generation || p.scienceProfile() != &integrations.R ||
			p.science.active() != &integrations.R || p.science.busy {
			return false
		}
		v := &p.science.panels
		h := &v.historyPane
		i := h.list.Selected()
		return depth > 0 && depth <= len(v.history) && v.history[len(v.history)-depth] == code &&
			i >= 0 && i < len(h.depths) && h.depths[i] == depth && h.applied == h.query
	}
	if selected() {
		a.requireProjectTrust(p, func() {
			if selected() && p.trust.allowed() {
				a.selectScienceTool(p, itemScience)
				a.sendScience(p, datasession.Request{Op: "execute", Code: code})
			}
		})
	}
}

// The shell allows a 96-pixel pane including its header. Measure the whole
// history body (not the window) so changing the content cannot oscillate
// between the two layouts. Keep the actual command list in the dock.
type scienceHistoryLayout struct {
	short, details bool
}

func (a *App) drawScienceHistory(c ui.C, p *project) {
	v, lang := &p.science.panels, a.language()
	h := &v.historyPane
	clearLabel := i18n.Shared(lang, "desktop.science.history.clear")
	key := c.Part("history")
	layout := ui.State[scienceHistoryLayout](key, "layout")
	ui.Container(key).Fill().Clip().Background(a.colors.Editor).Draw(func(dc *ui.DrawContext) {
		minHeight := float32(2*logToolbarHeight + 60)
		if dc.Rect.Width < 228 {
			minHeight += logToolbarHeight
		}
		if short := dc.Rect.Height < minHeight; layout.short != short {
			layout.short, layout.details = short, false
			dc.Canvas.RequestFrame()
		}
	}).Children(func() {
		// The reset button appears only after typing. Reserve its footprint
		// when deciding whether file actions can share the search row.
		stacked := !layout.short && !c.AtLeast(ui.Width(228))
		var trigger ui.Box
		height := float32(logToolbarHeight)
		if layout.short {
			height = 32
		}
		actions := func() {
			ui.Spacer(c)
			if a.historyFileButtons(c, p) {
				layout.details = false
			}
			if _, clicked := a.toolIconButton(c.Part("clear"), clearLabel, icons.Eraser, false, !v.canClearHistory()); clicked {
				layout.details = false
				h.confirming = true
			}
		}
		ui.Row(c.Part("filter-bar")).FillWidth().Height(height).Shrink(0).PadX(8).Items(ui.Center).Gap(4).Children(func() {
			search := i18n.Shared(lang, "desktop.science.console.historySearch")
			ui.TextField(c.Part("filter"), &h.query, search, search).Icon(icons.Search).Tooltip(search).Width(360).MinWidth(0).Shrink(1)
			if h.query != "" {
				if _, clicked := a.toolIconButton(c.Part("reset"), i18n.Shared(lang, "desktop.science.history.clearSearch"), icons.X, false, false); clicked {
					layout.details = false
					h.query = ""
				}
			}
			if layout.short {
				label := i18n.Shared(lang, "desktop.science.history.details")
				var clicked bool
				trigger, clicked = a.toolIconButton(c.Part("details"), label, icons.Ellipsis, layout.details, false)
				if clicked {
					layout.details = !layout.details
				}
			} else if !stacked {
				actions()
			}
		})
		if stacked {
			ui.Row(c.Part("history-files")).FillWidth().Height(logToolbarHeight).Shrink(0).PadX(8).Items(ui.Center).Gap(4).Children(actions)
		}
		ui.Divider(c)
		h.filter(v.history)
		if len(h.depths) == 0 {
			a.scienceListEmpty(c, false, len(v.history), i18n.Shared(lang, "desktop.science.history.empty"))
		} else {
			list := ui.List(c.Part("commands"), &h.list, len(h.depths), func(row ui.ListRow) {
				a.scienceListRow(row).Children(func() {
					ui.Text(row.C, strconv.Itoa(len(v.history)-h.depths[row.Index]+1)).Mono().Width(30).Color(a.colors.Subtle)
					ui.Text(row.C, h.labels[row.Index]).Mono().Grow(1).MinWidth(0).Ellipsis().Color(a.colors.Text)
				})
			}).Label(a.text.Tools.ScienceHistory).Scrollbars().FillWidth().MinHeight(0).Shrink(1)
			if layout.short {
				list.Grow(1)
			} else {
				list.HeightPercent(47)
			}
			if h.list.Selected() < 0 {
				h.list.Select(0)
			}
		}
		selection := func() {
			i := h.list.Selected()
			if i < 0 || i >= len(h.depths) {
				return
			}
			a.drawHistorySelection(c, p, layout, h.depths[i])
		}
		if !layout.short {
			selection()
			return
		}
		if !layout.details {
			return
		}
		spec := ui.PopoverSpec{Side: components.PopoverTop, Align: ui.End, Offset: 4, Padding: 4, Width: min(400, max(1, c.Bounds().Width-16)), ConsumeOutsidePress: true}
		ui.Popover(c.Part("history-actions"), trigger, &layout.details, spec, func() {
			ui.Row(c.Part("history-files")).FillWidth().Height(logToolbarHeight).PadX(8).Items(ui.Center).Gap(4).Children(func() {
				ui.Text(c, a.text.Tools.ScienceHistory).Bold().MinWidth(0).Shrink(1).Ellipsis()
				actions()
			})
			if i := h.list.Selected(); i >= 0 && i < len(h.depths) {
				ui.Container(c.Part("selection")).FillWidth().Height(min(194, max(80, c.Bounds().Height-120))).Clip().Children(selection)
			}
		})
	})
	if !h.confirming {
		return
	}
	ui.Modal(c.Part("confirm"), &h.confirming, clearLabel, ui.ModalSpec{Description: i18n.Shared(lang, "desktop.science.history.confirm"), Width: 420}, func() {}, func() {
		if ui.Button(c.Part("cancel"), i18n.Shared(lang, "ui.cancel")).Outline().Clicked() {
			h.confirming = false
		}
		if ui.Button(c.Part("accept"), clearLabel).Destructive().Disabled(!v.canClearHistory()).Clicked() {
			a.performed("science.history.clear", surfaceButton)
			c.After(v.clearHistory)
		}
	})
}

func (a *App) drawHistorySelection(c ui.C, p *project, layout *scienceHistoryLayout, depth int) {
	v, lang := &p.science.panels, a.language()
	h := &v.historyPane
	code := v.history[len(v.history)-depth]
	ui.Divider(c)
	label := i18n.Shared(lang, "desktop.science.history.preview")
	ui.Row(c.Part("actions")).FillWidth().Height(logToolbarHeight).PadX(8).Gap(4).Items(ui.Center).Shrink(0).Children(func() {
		if c.AtLeast(ui.Width(228)) {
			ui.Text(c, label).Color(a.colors.Subtle).Ellipsis().Grow(1).MinWidth(0).FontSize(a.theme.Metrics.FontSizeS)
		} else {
			ui.Spacer(c)
		}
		if _, clicked := a.toolIconButton(c.Part("recall"), i18n.Shared(lang, "desktop.science.history.recall"), icons.RConsole, false, false); clicked {
			layout.details = false
			c.After(func() { a.editScienceHistory(p, depth, false) })
		}
		if _, clicked := a.toolIconButton(c.Part("insert"), i18n.Shared(lang, "desktop.science.history.insert"), icons.TextCursorInput, false, false); clicked {
			layout.details = false
			c.After(func() { a.editScienceHistory(p, depth, true) })
		}
		if _, clicked := a.toolIconButton(c.Part("copy"), i18n.Shared(lang, "desktop.science.history.copy"), icons.Copy, false, false); clicked {
			layout.details = false
			a.performed("science.history.copy", surfaceButton)
			c.After(func() { a.copyMenuText(code) })
		}
		run := i18n.Shared(lang, "desktop.science.history.run")
		button := ui.Button(c.Part("run"), run).Ghost().Icon(icons.Play).Shrink(0).Disabled(p.science.busy)
		if c.AtLeast(ui.Width(404)) {
			button.Small()
		} else {
			button.IconOnly().Size(shellHideSize, shellHideSize).Tooltip(run)
		}
		if button.Clicked() {
			layout.details = false
			a.performed("science.history.run", surfaceButton)
			generation := p.science.rGeneration
			c.After(func() { a.runSelectedHistory(p, generation, depth, code) })
		}
	})
	if h.preview.source != code {
		if previous := h.preview.code; previous != nil && previous.cancel != nil {
			previous.cancel()
		}
		h.preview.wrap = true
		h.preview.sync(code, "")
		h.preview.code = nil
		a.colorScienceCode(p, &h.preview, code, 0, 0)
		h.preview.view.Selection.Clear()
		h.preview.view.ScrollTo(0)
	}
	a.scienceOutput(c.Part("preview"), p, &h.preview, code, "", label, "")
}
