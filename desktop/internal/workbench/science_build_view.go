package workbench

import (
	"strconv"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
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
		a.scienceBuildSessionHeader(c, p, r)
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
		a.scienceBuildLocations(c, p, r)
		list := ui.Scroll(c.Part("tasks")).Scrollbars().FillWidth().MinHeight(0).Shrink(1)
		if only {
			list.Grow(1)
		} else {
			list.Height(272)
		}
		list.Children(func() {
			ui.Column(c).FillWidth().PadX(6).PadY(2).Children(func() {
				disabled := a.scienceBuildBusy(p)
				a.scienceBuildSessionRows(c, p, r, disabled)
				for i, action := range scienceBuildActions(lang) {
					task := scienceBuildTask(i)
					k := c.KeyInt(i)
					if task == rBuildTest {
						ui.Row(k.Part("devtools")).FillWidth().Height(buildRowHeight).PadX(8).Items(ui.Center).Children(func() {
							ui.Text(c, i18n.Shared(lang, "desktop.science.build.devtools")).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).MinWidth(0).Ellipsis()
						})
					}
					if a.scienceBuildActionRow(k, action, disabled) {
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

func (a *App) scienceBuildSessionHeader(c ui.C, p *project, r *scienceBuildState) {
	lang := a.language()
	title, tip := i18n.Shared(lang, "desktop.science.build.readLog"), i18n.Shared(lang, "desktop.science.build.readTip")
	if p.science.active() != &integrations.R || p.scienceProfile() != &integrations.R {
		tip = i18n.Shared(lang, "desktop.science.build.switchR")
	}
	if r.session.token != 0 && r.session.current(p) && p.science.busy {
		ui.Spinner(c).Size(14, 14).Shrink(0)
	}
	if _, clicked := a.iconButtonWithTooltip(c.Part("log"), title, tip, icons.Search, false, !a.canScienceBuildSession(p, r)); clicked {
		c.After(func() {
			a.performed("science.build.log", surfaceButton)
			a.requestScienceBuildSession(p, r, scienceBuildChooseLog)
		})
	}
}

func (a *App) scienceBuildActionRow(c ui.C, action scienceBuildAction, disabled bool) bool {
	button := ui.Row(c).FillWidth().Height(28).Shrink(0).Items(ui.Center).Gap(8).PadX(8).
		HitWith(ui.ID(c), action.title, gfx.HitOptions{Role: gfx.RoleButton, Cursor: gfx.PointerCursorHand}).
		Radius(a.theme.Metrics.RadiusItem()).Hover(ui.Look{}.Background(a.colors.Hover)).Pressed(ui.Look{}.Background(a.colors.Active)).
		Tooltip(action.tip).Disabled(disabled)
	button.Children(func() {
		ui.Icon(c, action.icon).Size(15, 15).Shrink(0).Color(a.colors.Subtle)
		ui.Text(c, action.title).MinWidth(0).Grow(1).Ellipsis().EllipsisTooltip(true)
	})
	return button.Clicked() && !disabled
}

func (a *App) scienceBuildSessionRows(c ui.C, p *project, r *scienceBuildState, taskDisabled bool) {
	lang := a.language()
	path := i18n.SharedFormat(lang, "desktop.science.build.root", map[string]string{"path": p.root})
	ui.Row(c.Part("root")).FillWidth().Height(buildRowHeight).PadX(8).Items(ui.Center).Children(func() {
		ui.Text(c, path).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).MinWidth(0).Ellipsis().EllipsisTooltip(true)
	})
	disabled := !a.canScienceBuildSession(p, r)
	load := scienceBuildAction{i18n.Shared(lang, "desktop.science.build.load"), i18n.Shared(lang, "desktop.science.build.loadTip"), icons.PackageOpen}
	if p.science.active() != &integrations.R || p.scienceProfile() != &integrations.R {
		load.tip = i18n.Shared(lang, "desktop.science.build.switchR")
	}
	if a.scienceBuildActionRow(c.Key("load"), load, disabled) {
		c.After(func() {
			a.performed("science.build.load", surfaceButton)
			a.requestScienceBuildSession(p, r, scienceBuildLoad)
		})
	}
	if r.session.failedEntry(p) != nil {
		find := scienceBuildAction{i18n.Shared(lang, "desktop.science.build.findFailure"), i18n.Shared(lang, "desktop.science.build.failureTip"), icons.Search}
		if a.scienceBuildActionRow(c.Key("locate"), find, disabled) {
			c.After(func() {
				a.performed("science.build.locate", surfaceButton)
				a.requestScienceBuildSession(p, r, scienceBuildRunLog)
			})
		}
	}
	// Keep file actions in view when Build shares a column with plots.
	d := p.selectedDocument(p.docs.group)
	f := a.scienceBuildFileFor(p, d)
	var test, peer scienceBuildAction
	if f.current != "" {
		test, peer = f.actions(lang)
		if a.scienceBuildActionRow(c.Key("peer"), peer, d.view.IsComposing() || p.trust.asking) {
			c.After(func() {
				a.performed("science.build.peer", surfaceButton)
				a.useScienceBuildFile(p, d, f, false)
			})
		}
	}
	ui.Row(c.Part("separate")).FillWidth().Height(buildRowHeight).PadX(8).Items(ui.Center).Children(func() {
		ui.Text(c, i18n.Shared(lang, "desktop.science.build.separate")).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).MinWidth(0).Ellipsis().EllipsisTooltip(true)
	})
	if f.current != "" && a.scienceBuildActionRow(c.Key("test-file"), test, taskDisabled || d.view.IsComposing()) {
		c.After(func() {
			a.performed("science.build.testFile", surfaceButton)
			a.useScienceBuildFile(p, d, f, true)
		})
	}
}

func (a *App) scienceBuildLocations(c ui.C, p *project, r *scienceBuildState) {
	v := &r.session
	source := v.source
	if source == nil || !v.current(p) || len(source.Locations) == 0 {
		return
	}
	lang := a.language()
	title := i18n.Shared(lang, "desktop.science.build.links")
	if v.partial {
		title = i18n.Shared(lang, "desktop.science.build.truncated")
	}
	ui.Row(c.Part("locations-heading")).FillWidth().Height(panelHeaderHeight).Shrink(0).PadX(8).Items(ui.Center).Children(func() {
		ui.Text(c, title).Weight(gfx.WeightSemibold).MinWidth(0).Grow(1).Ellipsis().EllipsisTooltip(true)
		if _, close := a.toolIconButton(c.Part("clear"), i18n.Shared(lang, "ui.close"), icons.X, false, false); close {
			a.performed("science.build.dismiss", surfaceButton)
			v.source = nil
		}
	})
	v.list.Label = func(i int) string {
		loc := source.Locations[i]
		label := loc.Path + ":" + strconv.Itoa(loc.Line)
		if loc.Column > 0 {
			label += ":" + strconv.Itoa(loc.Column)
		}
		return label
	}
	selected := -1
	ui.List(c.Part("locations"), &v.list, len(source.Locations), func(row ui.ListRow) {
		box := a.scienceListRow(row).Height(28)
		box.Children(func() {
			ui.Icon(row.C, icons.FileCode).Size(15, 15).Shrink(0).Color(a.colors.Subtle)
			ui.Text(row.C, v.list.Label(row.Index)).Mono().Grow(1).MinWidth(0).Ellipsis().EllipsisTooltip(true)
			ui.Icon(row.C, icons.ArrowRight).Size(14, 14).Shrink(0).Color(a.colors.Subtle)
		})
		if box.Clicked() {
			selected = row.Index
		}
	}).Label(title).FillWidth().Height(float32(min(4, len(source.Locations)) * 28)).MinHeight(0).Shrink(1).Scrollbars()
	if index, ok := v.list.Submitted(); ok {
		selected = index
	}
	if selected >= 0 {
		c.After(func() {
			a.performed("science.build.source", surfaceButton)
			a.openScienceBuildSource(p, r, source, selected)
		})
	}
	ui.Divider(c)
}
