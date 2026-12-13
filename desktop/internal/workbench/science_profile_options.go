package workbench

import (
	"strconv"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/ui"
)

const scienceProfileOptionsMenu = "profile-options"

var scienceProfileWorkspaceTools = []string{
	itemProject, itemFind, itemStructure, itemTerminal,
	itemGit, itemDebug, itemAgents, itemProblems,
}

// Panel membership is separate from which tab is currently in front. Build
// both sections from the catalog so a hidden stripe button can be restored.
func (a *App) scienceProfileOptions(c ui.C, p *project) {
	lang := a.language()
	menu := &p.scienceLayout.menu
	enabled := a.canSwitchScienceProfile(p)
	open := *menu == scienceProfileOptionsMenu
	button, clicked := a.toolIconButton(c, i18n.Shared(lang, "desktop.science.profile.options"), icons.PanelsTopLeft, open, !enabled)
	if clicked {
		open = !open
		*menu = scienceProfileOptionsMenu
	}
	if !open || !enabled {
		if *menu == scienceProfileOptionsMenu {
			*menu = ""
		}
		return
	}

	provider := p.scienceProfile()
	title := i18n.Shared(lang, "desktop.science.profile.layoutR")
	if provider == &integrations.SAS {
		title = i18n.Shared(lang, "desktop.science.profile.layoutSAS")
	}
	analysis := make([]string, 0, len(scienceTools))
	for _, id := range scienceTools {
		if scienceProfileSupports(provider, id) {
			analysis = append(analysis, id)
		}
	}

	bounds := c.Bounds()
	spec := ui.PopoverSpec{Width: min(368, max(1, bounds.Width-16)), Align: ui.End, Padding: 10, ConsumeOutsidePress: true}
	columns := 2
	if spec.Width < 324 {
		columns = 1
	}
	// The script and notebook row sits outside the scrolling tool list.
	reserve := float32(158)
	if provider == &integrations.R {
		reserve = 196
	}
	var changed, workPick string
	var visible, reset bool
	ui.Popover(c, button, &open, spec, func() {
		ui.Column(c.Part("panels")).FillWidth().Gap(7).Children(func() {
			ui.Row(c.Part("heading")).FillWidth().Height(24).Items(ui.Center).Gap(7).PadX(3).Children(func() {
				ui.Icon(c, icons.PanelsTopLeft).Size(16, 16).Color(a.theme.Primary)
				ui.Text(c, title).Bold().Grow(1).MinWidth(0).Ellipsis()
			})
			ui.Divider(c)
			if provider == &integrations.R {
				if picked := a.scienceWorkPresetRow(c, p); picked != "" {
					workPick = picked
					open = false
				}
			}
			ui.Scroll(c.Part("tools")).Scrollbars().FillWidth().MaxHeight(max(66, bounds.Height-reserve)).PadX(4).Gap(8).Children(func() {
				group := func(k ui.C, label string, tools []string) {
					if id, show := a.scienceProfilePanelGroup(k, label, tools, columns); id != "" {
						changed, visible = id, show
					}
				}
				group(c.Part("analysis"), i18n.Shared(lang, "desktop.science.profile.analysis"), analysis)
				group(c.Part("workspace"), i18n.Shared(lang, "desktop.science.profile.workspace"), scienceProfileWorkspaceTools)
			})
			ui.Divider(c)
			ui.Row(c.Part("actions")).FillWidth().Items(ui.Center).Gap(4).Children(func() {
				reset = ui.Button(c.Part("reset"), i18n.Shared(lang, "desktop.science.profile.reset")).Small().Ghost().Icon(icons.RotateCcw).Clicked()
				ui.Spacer(c)
				if ui.Button(c.Part("done"), i18n.Shared(lang, "desktop.science.profile.done")).Small().Clicked() || reset {
					open = false
				}
			})
		})
	})
	if !open {
		*menu = ""
	}
	if workPick != "" || changed != "" || reset {
		c.After(func() {
			if a.project != p || p.scienceProfile() != provider || !a.canSwitchScienceProfile(p) {
				return
			}
			switch {
			case workPick != "":
				a.switchScienceWork(p, workPick)
			case reset:
				a.restoreScienceLayout(p)
			default:
				a.setScienceProfileTool(p, changed, visible)
			}
		})
	}
}

func (a *App) scienceProfilePanelGroup(c ui.C, label string, tools []string, columns int) (string, bool) {
	count := 0
	for _, id := range tools {
		if !a.chrome.isHidden(catalogIndex[id]) {
			count++
		}
	}
	var changed string
	var visible bool
	ui.Column(c).FillWidth().Shrink(0).Gap(2).Children(func() {
		ui.Row(c.Part("summary")).FillWidth().Height(22).Items(ui.Center).Children(func() {
			ui.Text(c, label).Bold().Color(a.colors.Subtle).FontSize(a.theme.Metrics.FontSizeS).Grow(1).MinWidth(0).Ellipsis()
			ui.Text(c, strconv.Itoa(count)+" / "+strconv.Itoa(len(tools))).Mono().Color(a.colors.Subtle).FontSize(a.theme.Metrics.FontSizeS)
		})
		for start := 0; start < len(tools); start += columns {
			ui.Row(c.KeyInt(start)).FillWidth().Height(26).Items(ui.Center).Gap(8).Children(func() {
				for _, id := range tools[start:min(start+columns, len(tools))] {
					index := catalogIndex[id]
					shown := !a.chrome.isHidden(index)
					if ui.Checkbox(c.Key(id), &shown, a.toolTitle(a.chrome.catalog[index])).Grow(1).Basis(0).MinWidth(0).Changed() {
						changed, visible = id, shown
					}
				}
			})
		}
	})
	return changed, visible
}
