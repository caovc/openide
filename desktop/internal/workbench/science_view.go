package workbench

import (
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

type scienceHeaderButton struct {
	part, label, hint string
	icon              gfx.Icon
	tint              gfx.Color
	disabled          bool
	run               func()
}

func (a *App) scienceSessionActions(c ui.C, p *project, showButtons, compactStatus bool) {
	s, lang := &p.science, a.language()
	// The console tab already names its language, including layout previews.
	provider := p.scienceProfile()
	if provider != s.active() {
		if !compactStatus {
			ui.Spacer(c)
		}
		return
	}
	status, color := i18n.Shared(lang, "desktop.science.notStarted"), a.colors.Subtle
	if s.interrupting {
		status, color = i18n.Shared(lang, "desktop.science.interrupting"), a.colors.Accent
	} else if s.live != nil && s.live.input != nil && !s.live.input.sending {
		status, color = i18n.Shared(lang, "desktop.science.input.waiting"), a.colors.Warning
	} else if s.busy {
		status, color = i18n.Shared(lang, "desktop.science.busy"), a.colors.Accent
	} else if s.client != nil {
		status, color = i18n.Shared(lang, "desktop.science.running"), a.colors.Success
	}
	if label := a.rSessionHeader(lang, s, status); label != "" {
		status = label
	}
	if compactStatus {
		ui.Row(c).Size(13, shellHideSize).Shrink(0).Center().
			HitWith(ui.ID(c.Part("status")), status, gfx.HitOptions{Role: gfx.RoleStatus, SkipFocus: true}).
			Tooltip(status).Children(func() {
			ui.Icon(c, icons.CircleDot).Size(13, 13).Color(color)
		})
		return
	}
	ui.Icon(c, icons.CircleDot).Size(13, 13).Color(color)
	ui.Text(c, status).Color(a.colors.Subtle).FontSize(a.theme.Metrics.FontSizeS).Ellipsis()
	ui.Spacer(c)
	if !showButtons {
		return
	}
	for _, action := range a.scienceSessionButtons(p) {
		action := action
		var clicked bool
		if action.hint != "" {
			clicked = a.runToolButtonWithHint(c.Part(action.part), action.label, action.hint, action.icon, action.tint, action.disabled)
		} else {
			clicked = a.runToolButton(c.Part(action.part), action.label, action.icon, action.tint, action.disabled)
		}
		if clicked {
			c.After(action.run)
		}
	}
}

// scienceSessionButtons is the console header's session actions. A narrow
// header draws the same actions from the overflow menu.
func (a *App) scienceSessionButtons(p *project) []scienceHeaderButton {
	s, lang := &p.science, a.language()
	provider := p.scienceProfile()
	if provider != s.active() {
		return nil
	}
	var buttons []scienceHeaderButton
	d := a.selectedEditorDocument()
	if source := scienceSource(p, d); source != nil {
		label := i18n.Shared(lang, "desktop.science.run")
		hint, disabled := label, s.busy
		if source == &integrations.R && !d.large {
			preview := a.scienceRPreview(p, d, false)
			hint = preview.labels(lang).expressionHint
			disabled = disabled || !preview.available(scienceRunExpression) || d.view.IsComposing()
		}
		buttons = append(buttons, scienceHeaderButton{
			part: "run-line", label: label, hint: hint, icon: icons.Play, tint: a.colors.Success, disabled: disabled,
			run: func() { a.runScience(p, d, false) },
		})
		buttons = append(buttons, scienceHeaderButton{
			part: "run-file", label: i18n.Shared(lang, "desktop.science.runFile"), icon: icons.FileCode, tint: a.colors.Success, disabled: s.busy,
			run: func() { a.runScience(p, d, true) },
		})
		if canDebugScienceFile(p, d) {
			buttons = append(buttons, scienceHeaderButton{
				part: "debug-file", label: i18n.Shared(lang, "desktop.science.debug"), icon: icons.Bug, tint: a.colors.Success,
				disabled: p.debug.activeSession() != nil || p.debug.preparing,
				run:      func() { a.debugScienceFile(p, d) },
			})
		}
	}
	if s.client == nil {
		icon := icons.CircleDot
		if item := a.chromeItemIcon(catalogIndex[itemScience]); item != nil {
			icon = *item
		}
		buttons = append(buttons, scienceHeaderButton{
			part: "start", label: i18n.Shared(lang, "desktop.science.start"), icon: icon, tint: a.colors.Success, disabled: s.busy,
			run: func() { a.sendScience(p, datasession.Request{Op: "start"}) },
		})
	} else {
		if s.busy && s.interrupt != nil {
			hint := i18n.Shared(lang, "desktop.science.interruptHint")
			icon := icons.CircleSlash
			if s.interrupting {
				hint, icon = i18n.Shared(lang, "desktop.science.interrupting"), icons.LoaderCircle
			}
			handle := s.interrupt
			buttons = append(buttons, scienceHeaderButton{
				part: "interrupt", label: i18n.Shared(lang, "desktop.science.interrupt"), hint: hint,
				icon: icon, tint: a.colors.Warning, disabled: s.interrupting,
				run: func() { a.interruptScience(p, handle, surfaceButton) },
			})
		}
		buttons = append(buttons, scienceHeaderButton{
			part: "restart", label: i18n.Shared(lang, "desktop.science.restart"), icon: icons.RotateCcw, tint: a.colors.Accent, disabled: s.busy,
			run: func() {
				a.changeScience(p, provider, func() { a.sendScience(p, datasession.Request{Op: "start"}) })
			},
		})
		buttons = append(buttons, scienceHeaderButton{
			part: "stop", label: i18n.Shared(lang, "desktop.science.stop"), icon: icons.Square, tint: a.theme.Danger,
			run: func() { a.changeScience(p, provider, nil) },
		})
	}
	return buttons
}

func (a *App) scienceSessionMenu(c ui.C, menu *ui.MenuItems, p *project) {
	buttons := a.scienceSessionButtons(p)
	if len(buttons) == 0 {
		return
	}
	for _, action := range buttons {
		action := action
		row := menu.Item(action.label).Icon(action.icon).Disabled(action.disabled)
		if !action.disabled && row.Clicked() {
			c.After(func() {
				if a.project == p && p.scienceProfile() == p.science.active() {
					action.run()
				}
			})
		}
	}
	menu.Separator()
}

func (a *App) drawScience(c ui.C, p *project, id string) {
	provider := p.scienceProfile()
	if provider != p.science.active() {
		a.drawScienceProfilePreview(c, p, id, provider)
		return
	}
	if id == itemScienceHistory {
		if provider == &integrations.R {
			a.drawScienceHistory(c, p)
		} else {
			a.panelMessage(c, i18n.Shared(a.language(), "desktop.science.unsupported"), a.colors.Subtle)
		}
		return
	}
	if provider == &integrations.SAS {
		switch id {
		case itemScienceVariables:
			a.drawSASLibraries(c, p)
			return
		case itemSciencePackages:
			a.drawSASTasks(c, p)
			return
		case itemScienceHelp:
			a.drawSASFlow(c, p)
			return
		case itemScienceViewer:
			a.drawSASResults(c, p)
			return
		case itemScienceLog:
			a.drawSASLog(c, p)
			return
		}
	}
	if (id == itemSciencePackages && !provider.Packages) || (id == itemScienceHelp && !provider.Help) || (id == itemScienceViewer && !provider.Widgets) {
		a.panelMessage(c, i18n.Shared(a.language(), "desktop.science.unsupported"), a.colors.Subtle)
		return
	}
	switch id {
	case itemSciencePlots:
		a.drawSciencePlots(c, p)
	case itemScienceViewer:
		a.drawScienceWidget(c, p)
	default:
		a.drawSciencePanels(c, p, id)
	}
}
