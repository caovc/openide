package workbench

import (
	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
	"github.com/1lck/Lithe-IDEA/desktop/internal/i18n"
	"github.com/1lck/Lithe-IDEA/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/ui"
)

func (a *App) scienceSessionActions(c ui.C, p *project) {
	s, lang := &p.science, a.language()
	provider := s.active()

	if list := integrations.Providers(); len(list) > 1 {
		for _, runtime := range list {
			if ui.Button(c.Key(runtime.Name), runtime.Name).Ghost().Disabled(runtime == provider || s.busy).Clicked() {
				c.After(func() { a.changeScience(p, runtime, func() { a.sendScience(p, datasession.Request{Op: "start"}) }) })
			}
		}
	} else {
		ui.Text(c, provider.Name).Color(a.colors.Accent).Shrink(0)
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
	if scienceSource(p, d) != nil {
		if _, clicked := a.toolIconButton(c.Part("run-line"), i18n.Shared(lang, "desktop.science.run"), icons.Play, false, s.busy); clicked {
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
		if _, clicked := a.toolIconButton(c.Part("start"), i18n.Shared(lang, "desktop.science.start"), icons.SquareTerminal, false, s.busy); clicked {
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
	provider := p.science.active()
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
