package workbench

import (
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/ui"
)

func (a *App) scienceSessionActions(c ui.C, p *project) {
	s, lang := &p.science, a.language()
	// The console tab already names its language, including layout previews.
	provider := p.scienceProfile()
	if provider != s.active() {
		ui.Spacer(c)
		return
	}
	status, color := i18n.Shared(lang, "desktop.science.notStarted"), a.colors.Subtle
	if s.interrupting {
		status, color = i18n.Shared(lang, "desktop.science.interrupting"), a.colors.Accent
	} else if s.busy {
		status, color = i18n.Shared(lang, "desktop.science.busy"), a.colors.Accent
	} else if s.client != nil {
		status, color = i18n.Shared(lang, "desktop.science.running"), a.colors.Success
	}
	ui.Icon(c, icons.CircleDot).Size(13, 13).Color(color)
	ui.Text(c, status).Color(a.colors.Subtle).FontSize(a.theme.Metrics.FontSizeS).Ellipsis()
	ui.Spacer(c)
	d := a.selectedEditorDocument()
	if source := scienceSource(p, d); source != nil {
		label := i18n.Shared(lang, "desktop.science.run")
		hint, disabled := label, s.busy
		if source == &integrations.R && !d.large {
			preview := a.scienceRPreview(p, d, false)
			hint = preview.labels(lang).expressionHint
			disabled = disabled || !preview.available(scienceRunExpression) || d.view.IsComposing()
		}
		if _, clicked := a.iconButtonWithTooltip(c.Part("run-line"), label, hint, icons.Play, false, disabled); clicked {
			c.After(func() { a.runScience(p, d, false) })
		}
		if _, clicked := a.toolIconButton(c.Part("run-file"), i18n.Shared(lang, "desktop.science.runFile"), icons.FileCode, false, s.busy); clicked {
			c.After(func() { a.runScience(p, d, true) })
		}
		if canDebugScienceFile(p, d) {
			if _, clicked := a.toolIconButton(c.Part("debug-file"), i18n.Shared(lang, "desktop.science.debug"), icons.Bug, false, p.debug.activeSession() != nil || p.debug.preparing); clicked {
				c.After(func() { a.debugScienceFile(p, d) })
			}
		}
	}
	if s.client == nil {
		if _, clicked := a.toolIconButton(c.Part("start"), i18n.Shared(lang, "desktop.science.start"), *a.chromeItemIcon(catalogIndex[itemScience]), false, s.busy); clicked {
			c.After(func() { a.sendScience(p, datasession.Request{Op: "start"}) })
		}
	} else {
		a.scienceInterruptButton(c.Part("interrupt"), p)
		if _, clicked := a.toolIconButton(c.Part("restart"), i18n.Shared(lang, "desktop.science.restart"), icons.RotateCcw, false, s.busy); clicked {
			c.After(func() {
				a.changeScience(p, provider, func() { a.sendScience(p, datasession.Request{Op: "start"}) })
			})
		}
		if _, clicked := a.toolIconButton(c.Part("stop"), i18n.Shared(lang, "desktop.science.stop"), icons.Square, false, false); clicked {
			c.After(func() { a.changeScience(p, provider, nil) })
		}
	}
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
