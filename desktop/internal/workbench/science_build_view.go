package workbench

import (
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

type scienceBuildAction struct {
	title, tip string
	icon       gfx.Icon
}

func scienceBuildActions(lang i18n.Language) [6]scienceBuildAction {
	return [6]scienceBuildAction{
		rBuildSource:   {i18n.Shared(lang, "desktop.science.build.source"), i18n.Shared(lang, "desktop.science.build.sourceTip"), icons.Archive},
		rBuildBinary:   {i18n.Shared(lang, "desktop.science.build.binary"), i18n.Shared(lang, "desktop.science.build.binaryTip"), icons.Box},
		rBuildCheck:    {i18n.Shared(lang, "desktop.science.build.check"), i18n.Shared(lang, "desktop.science.build.checkTip"), icons.ListChecks},
		rBuildInstall:  {i18n.Shared(lang, "desktop.science.build.install"), i18n.Shared(lang, "desktop.science.build.installTip"), icons.PackagePlus},
		rBuildTest:     {i18n.Shared(lang, "desktop.science.build.test"), i18n.Shared(lang, "desktop.science.build.testTip"), icons.FlaskConical},
		rBuildDocument: {i18n.Shared(lang, "desktop.science.build.document"), i18n.Shared(lang, "desktop.science.build.documentTip"), icons.BookOpen},
	}
}

// The R group uses the same splitter, disclosure arrow, focusable rows and
// Run console as the other build systems. Keep their tree accessible in a
// mixed workspace even if the tool window is shorter than the task list.
func (a *App) scienceBuildPane(c ui.C, p *project, r *scienceBuildState, only bool) {
	lang := a.language()
	title := i18n.Shared(lang, "desktop.science.build.title")
	identity := r.pkg.name + "  " + r.pkg.version
	ui.Row(c.Part("header")).FillWidth().Height(panelHeaderHeight).Shrink(0).Items(ui.Center).PadX(6).Gap(5).Children(func() {
		if a.buildArrow(c, title, true, !r.folded) {
			r.folded = !r.folded
		}
		ui.Icon(c, icons.RConsole).Size(16, 16).Shrink(0).Color(a.colors.Accent)
		if c.AtLeast(ui.Width(250)) {
			ui.Text(c, title).Weight(gfx.WeightSemibold).Shrink(0)
		}
		ui.Text(c, identity).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).Grow(1).MinWidth(0).Ellipsis().EllipsisTooltip(true)
		if r.output != "" {
			if _, clicked := a.toolIconButton(c.Part("output"), i18n.Shared(lang, "desktop.science.build.output"), icons.FolderOpen, false, false); clicked {
				path := r.output
				c.After(func() {
					a.performed("science.build.reveal", surfaceButton)
					a.revealPath(path)
				})
			}
		}
	})
	if !r.folded {
		list := ui.Scroll(c.Part("tasks")).Scrollbars().FillWidth().MinHeight(0).Shrink(1)
		if only {
			list.Grow(1)
		} else {
			list.Height(202)
		}
		list.Children(func() {
			ui.Column(c).FillWidth().PadX(6).PadY(2).Children(func() {
				disabled := p.build.operation != nil || r.choosing || p.trust.asking || a.closingProject
				for i, action := range scienceBuildActions(lang) {
					task := scienceBuildTask(i)
					k := c.KeyInt(i)
					if task == rBuildTest {
						ui.Row(k.Part("devtools")).FillWidth().Height(buildRowHeight).PadX(8).Items(ui.Center).Children(func() {
							ui.Text(c, i18n.Shared(lang, "desktop.science.build.devtools")).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).MinWidth(0).Ellipsis()
						})
					}
					button := ui.Row(k).FillWidth().Height(28).Shrink(0).Items(ui.Center).Gap(8).PadX(8).
						HitWith(ui.ID(k), action.title, gfx.HitOptions{Role: gfx.RoleButton, Cursor: gfx.PointerCursorHand}).
						Radius(a.theme.Metrics.RadiusItem()).Hover(ui.Look{}.Background(a.colors.Hover)).Pressed(ui.Look{}.Background(a.colors.Active)).
						Tooltip(action.tip).Disabled(disabled)
					button.Children(func() {
						ui.Icon(c, action.icon).Size(15, 15).Shrink(0).Color(a.colors.Subtle)
						ui.Text(c, action.title).MinWidth(0).Grow(1).Ellipsis().EllipsisTooltip(true)
					})
					if button.Clicked() && !disabled {
						c.After(func() {
							a.performed("science.build.task", surfaceButton)
							a.requestScienceBuild(p, r.pkg, task)
						})
					}
				}
			})
		})
	}
	if !only {
		ui.Divider(c)
	}
}
