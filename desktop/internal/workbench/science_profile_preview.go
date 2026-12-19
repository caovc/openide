package workbench

import (
	"slices"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/ui"
)

// Describe what connecting enables, without implying a query has already run.
func scienceProfilePreviewHint(lang i18n.Language, target *integrations.Provider, id string) string {
	if target == &integrations.SAS {
		switch id {
		case itemScienceVariables:
			return i18n.Shared(lang, "desktop.science.profilePreview.libraries")
		case itemSciencePackages:
			return i18n.Shared(lang, "desktop.science.profilePreview.tasks")
		case itemScienceHelp:
			return i18n.Shared(lang, "desktop.science.profilePreview.flow")
		case itemScienceViewer:
			return i18n.Shared(lang, "desktop.science.profilePreview.results")
		}
	} else {
		switch id {
		case itemScienceVariables:
			return i18n.Shared(lang, "desktop.science.profilePreview.objects")
		case itemSciencePackages:
			return i18n.Shared(lang, "desktop.science.profilePreview.packages")
		case itemScienceHelp:
			return i18n.Shared(lang, "desktop.science.profilePreview.help")
		case itemScienceViewer:
			return i18n.Shared(lang, "desktop.science.profilePreview.viewer")
		case itemScienceHistory:
			return i18n.Shared(lang, "desktop.science.profilePreview.history")
		case itemSciencePlots:
			return i18n.Shared(lang, "desktop.science.profilePreview.plots")
		}
	}
	return i18n.SharedFormat(lang, "desktop.science.profilePreview.noSession", map[string]string{"name": target.Name})
}

// The SAS preset opens Log first. If both panes are visible, keep the
// session action in Console. A maximized Log hides even an open Console.
func (a *App) drawScienceProfilePreview(c ui.C, p *project, id string, target *integrations.Provider) {
	lang := a.language()
	action := id == itemScience || id == itemScienceLog &&
		(p.scienceLayout.expanded == id || !a.chrome.isOpen(catalogIndex[itemScience]))
	if !action {
		ui.Column(c).Fill().Center().PadX(shellContentPad).Gap(6).Children(func() {
			if icon := a.chromeItemIcon(catalogIndex[id]); icon != nil {
				ui.Icon(c, *icon).Size(24, 24).Color(a.colors.Subtle).Opacity(0.6)
			}
			ui.Paragraph(c, scienceProfilePreviewHint(lang, target, id), 3).FillWidth().TextCenter().Color(a.colors.Subtle)
		})
		return
	}

	var message, label string
	icon := icons.Play
	switch {
	case !slices.Contains(integrations.Providers(), target):
		message = i18n.Shared(lang, "desktop.science.profilePreview.windowsOnly")
		label = i18n.Shared(lang, "desktop.science.profilePreview.backToR")
		icon = icons.Undo2
	case p.science.client != nil || len(p.science.rSessions) > 1:
		message = i18n.SharedFormat(lang, "desktop.science.profilePreview.active", map[string]string{"name": p.science.active().Name})
		label = i18n.SharedFormat(lang, "desktop.science.profilePreview.switchTo", map[string]string{"name": target.Name})
		icon = icons.ArrowLeftRight
	default:
		message = i18n.SharedFormat(lang, "desktop.science.profilePreview.start", map[string]string{"name": target.Name})
		label = i18n.Shared(lang, "desktop.science.start")
	}
	ui.Column(c).Fill().Center().Background(a.colors.Editor).PadX(6).Gap(6).Children(func() {
		ui.Paragraph(c, message, 3).FillWidth().TextCenter().Color(a.colors.Text)
		button := ui.Button(c.Part("session"), label).Outline().Disabled(!a.canSwitchScienceProfile(p))
		if c.AtLeast(ui.Width(190)) {
			button = button.Icon(icon)
		}
		if button.Clicked() {
			c.After(a.scienceProfilePreviewAction(p, target))
		}
	})
}

// Capture the session the user saw. Trust and stop confirmations can outlive
// a layout, a project or even the interpreter that prompted the question.
func (a *App) scienceProfilePreviewAction(p *project, target *integrations.Provider) func() {
	s := &p.science
	source, client, draft := s.active(), s.client, s.panels.prompt.Text()
	generation := s.rGeneration
	current := func() bool {
		return a.canSwitchScienceProfile(p) && p.scienceProfile() == target && target != source &&
			s.rGeneration == generation && s.active() == source && s.client == client && s.panels.prompt.Text() == draft
	}
	return func() {
		if !current() {
			return
		}
		if !slices.Contains(integrations.Providers(), target) {
			a.switchScienceProfile(p, &integrations.R)
			return
		}
		valid := func() bool { return p.trust.allowed() && current() }
		a.requireProjectTrust(p, func() {
			if valid() {
				a.changeScienceIf(p, target, valid, func() {
					a.sendScience(p, datasession.Request{Op: "start"})
				})
			}
		})
	}
}
