package workbench

import (
	"slices"

	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
	"github.com/1lck/Lithe-IDEA/desktop/internal/i18n"
	"github.com/1lck/Lithe-IDEA/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/ui"
)

func (a *App) scienceHeader(c ui.C, p *project) {
	s, lang := &p.science, a.language()
	provider := s.active()
	if s.tab == "" {
		s.tab = "console"
	}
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
	if s.busy {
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
	}
	if s.client == nil {
		if _, clicked := a.toolIconButton(c.Part("start"), i18n.Shared(lang, "desktop.science.start"), icons.SquareTerminal, false, s.busy); clicked {
			c.After(func() { a.sendScience(p, datasession.Request{Op: "start"}) })
		}
	} else {
		if _, clicked := a.toolIconButton(c.Part("restart"), i18n.Shared(lang, "desktop.science.restart"), icons.RotateCcw, false, s.busy); clicked {
			c.After(func() {
				a.changeScience(p, provider, func() { a.sendScience(p, datasession.Request{Op: "start"}) })
			})
		}
		if _, clicked := a.toolIconButton(c.Part("stop"), i18n.Shared(lang, "desktop.science.stop"), icons.Square, false, false); clicked {
			c.After(func() { a.changeScience(p, provider, nil) })
		}
	}
	if _, clicked := a.toolIconButton(c.Part("plugins"), i18n.Shared(lang, "desktop.science.install"), icons.Settings, false, false); clicked {
		c.After(func() { a.openPluginSettings(surfaceButton) })
	}
}

func (a *App) drawScience(c ui.C, p *project) {
	s, lang := &p.science, a.language()
	provider := s.active()
	tabs := []string{"console", "log", "variables", "table", "plots"}
	labels := []string{i18n.Shared(lang, "desktop.science.console"), i18n.Shared(lang, "desktop.science.log"), i18n.Shared(lang, "desktop.science.variables"), i18n.Shared(lang, "desktop.science.table"), i18n.Shared(lang, "desktop.science.plots")}
	if provider.Widgets {
		tabs = append(tabs, "viewer")
		labels = append(labels, i18n.Shared(lang, "desktop.science.viewer"))
	}
	if provider.Packages {
		tabs = append(tabs, "packages")
		labels = append(labels, i18n.Shared(lang, "desktop.science.packages"))
	}
	if provider.Help {
		tabs = append(tabs, "help")
		labels = append(labels, i18n.Shared(lang, "desktop.science.help"))
	}
	ui.Row(c.Part("tabs")).FillWidth().Shrink(0).PadX(8).Children(func() {
		a.toolTabsWith(c.Part("switch"), slices.Index(tabs, s.tab), labels, func(i int) {
			s.tab = tabs[i]
			s.panels.focusConsole = s.tab == "console"
			if s.tab == "packages" && s.packages == nil && !s.busy {
				a.sendScience(p, datasession.Request{Op: "packages"})
			}
			if s.tab == "variables" && s.objects == nil && !s.busy && s.client != nil {
				a.sendScience(p, datasession.Request{Op: "objects"})
			}
		})
	})
	ui.Divider(c)
	ui.Column(c.Part("content")).FillWidth().Grow(1).Shrink(1).MinHeight(0).Clip().Children(func() {
		switch s.tab {
		case "table":
			a.drawScienceGrid(c.Part("table"), p)
		case "plots":
			a.drawSciencePlots(c.Part("plots"), p)
		case "viewer":
			a.drawScienceWidget(c.Part("widget"), p)
		default:
			a.drawSciencePanels(c.Part("panels"), p)
		}
	})
}
