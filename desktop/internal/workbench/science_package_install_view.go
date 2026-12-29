package workbench

import (
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func (v *sciencePackageInstaller) navigate(e gfx.KeyEvent) gfx.EventResult {
	if v.selection.shown || e.Release || e.Modifiers != 0 || len(v.matches) == 0 || v.input.GetEditor().CompositionActive() {
		return gfx.EventResult{}
	}
	i := v.list.Selected()
	switch e.Key {
	case gfx.KeyDown:
		i = min(i+1, len(v.matches)-1)
	case gfx.KeyUp:
		i = max(i-1, 0)
	default:
		return gfx.EventResult{}
	}
	v.list.Select(i)
	v.list.ScrollIntoView(i)
	return gfx.EventResult{Handled: true, Repaint: true}
}

func (a *App) scienceInstallDialog(c ui.C, p *project) {
	s, lang := &p.science, a.language()
	panels := &s.panels
	v := &panels.installer
	title := i18n.Shared(lang, "desktop.science.panels.install")
	repos, sourceErr := a.settings.Science.Repositories()
	panels.confirming = true
	var accepted datasession.Request
	var choice scienceInstallChoice
	var count int
	openSettings := false
	ui.Modal(c, &panels.confirming, title, ui.ModalSpec{Description: i18n.Shared(lang, "desktop.science.install.prompt"), Width: 508}, func() {
		ui.Column(c).FillWidth().MinWidth(0).Gap(6).Children(func() {
			label := i18n.Shared(lang, "desktop.science.panels.packageName")
			id := ui.ID(c.Part("names"))
			field := ui.TextField(c, &v.input, label, i18n.Shared(lang, "desktop.science.install.hint"), ui.WithID(id)).FillWidth().Icon(icons.PackagePlus).OnKey(v.navigate)
			composing := v.input.GetEditor().CompositionActive()
			if !composing && v.input.Text() != "" && field.Action(icons.X, i18n.Shared(lang, "ui.clear")).ActionClicked() {
				v.input.SetText("")
				c.Canvas().RequestFocusOnce(id)
			}
			v.observeInstalled(s.packages)
			if v.selection.shown {
				names, _, _ := scienceInstallNames(v.input.Text())
				v.selectedRows(names)
			}
			if !v.selection.shown {
				v.filter()
			}
			selected := -1
			if !composing && !v.selection.shown && field.Submitted() && len(v.matches) > 0 {
				_, token := scienceInstallFragment(v.input.Text())
				selected = v.list.Selected()
				if selected < 0 && token != "" {
					selected = 0
				}
			}
			ui.Row(c.Part("index")).FillWidth().MinWidth(0).Items(ui.Center).Gap(4).Children(func() {
				status := a.packageIndexStatus(v)
				if v.selection.shown && v.index != nil && v.cancel == nil && v.index.unavailable == 0 {
					status = i18n.Shared(lang, "desktop.science.install.candidate")
				}
				if sourceErr != nil {
					status = i18n.Shared(lang, "desktop.science.install.invalidSource")
				}
				scienceCatalogText(c, status).Grow(1).Basis(0).MinWidth(0).Color(a.colors.Subtle).FontSize(a.theme.Metrics.FontSizeS)
				if _, clicked := a.toolIconButton(c.Part("refresh"), i18n.Shared(lang, "desktop.science.install.retry"), icons.RefreshCw, false, v.cancel != nil || sourceErr != nil); clicked {
					a.refreshSciencePackageIndex(p, true)
				}
				if _, clicked := a.toolIconButton(c.Part("settings"), i18n.Shared(lang, "desktop.science.install.settings"), icons.Settings, false, false); clicked {
					openSettings = true
				}
			})
			ui.Container(c.Part("choices")).FillWidth().Height(166).MinHeight(0).Clip().Border(1, a.colors.Line).Radius(a.theme.Metrics.RadiusItem()).Children(func() {
				if v.selection.shown {
					a.installSelected(c.Part("chosen"), v)
					return
				}
				if len(v.matches) == 0 {
					msg := a.packageIndexStatus(v)
					if sourceErr != nil {
						msg = i18n.Shared(lang, "desktop.science.install.invalidSource")
					} else if v.index != nil && len(v.index.entries) > 0 {
						msg = i18n.Shared(lang, "desktop.science.install.noMatches")
					}
					a.panelMessage(c, msg, a.colors.Subtle)
					return
				}
				ui.List(c.Part("candidates"), &v.list, len(v.matches), func(row ui.ListRow) {
					entry := v.index.entries[v.matches[row.Index]]
					_, installed := v.installed[entry.Name]
					a.scienceInstallEntry(row, entry, installed)
					if row.C.Canvas().Clicked(row.ID) {
						selected = row.Index
					}
				}).Label(i18n.Shared(lang, "desktop.science.install.list")).Fill().Scrollbars().PadY(3)
			})
			// Enter and pointer input only complete a name. Installation
			// always needs the dedicated confirmation action below.
			if !composing && v.choose(selected) {
				c.Canvas().RequestFocusOnce(id)
			}
			panels.pending.Name = v.input.Text()
			names, bad, over := scienceInstallNames(panels.pending.Name)
			count = len(names)
			ink := a.colors.Subtle
			info := i18n.Shared(lang, "desktop.science.install.sourceDefault")
			if len(repos) > 0 {
				info = strings.Join(repos, "  ·  ")
			}
			if bad != "" {
				ink = a.colors.Warning
				info = i18n.SharedFormat(lang, "desktop.science.install.invalid", map[string]string{"name": gridText(bad)})
			} else if over {
				ink = a.colors.Warning
				info = i18n.Shared(lang, "desktop.science.install.limit")
			}
			ui.Row(c.Part("selection")).FillWidth().MinWidth(0).Items(ui.Center).Gap(6).Children(func() {
				scienceCatalogText(c, info).Grow(1).Basis(0).MinWidth(0).Color(ink).FontSize(a.theme.Metrics.FontSizeS)
				if count > 0 {
					label := i18n.SharedFormat(lang, "desktop.science.install.selected", map[string]string{"count": strconv.Itoa(count)})
					hint := i18n.Shared(lang, "desktop.science.install.previewHint")
					icon := icons.ListChecks
					if v.selection.shown {
						label = i18n.Shared(lang, "desktop.science.install.back")
						hint = label
						icon = icons.ChevronLeft
					}
					if ui.Button(c.Part("review"), label).Ghost().Small().Icon(icon).Shrink(0).Disabled(composing).Tooltip(hint).Clicked() {
						v.selection.shown = !v.selection.shown
						if !v.selection.shown {
							c.Canvas().RequestFocusOnce(id)
						}
					}
				}
			})
		})
	}, func() {
		if ui.Button(c, i18n.Shared(lang, "ui.cancel")).Outline().Clicked() {
			panels.confirming = false
		}
		action := title
		if count > 1 {
			action = i18n.SharedFormat(lang, "desktop.science.install.installMany", map[string]string{"count": strconv.Itoa(count)})
		}
		choice = v.choice(p, repos, !v.input.GetEditor().CompositionActive() && !s.busy && sourceErr == nil && count > 0)
		// Name the hit itself. A transient keyed parent can be recycled
		// while the pointer stays down through two edits.
		target := c.Canvas().Tree().Feature("science-install-confirm").At(scienceRowKey(choice.id, 0))
		if ui.Button(c, action).Hit(target, action).Disabled(!choice.enabled).Clicked() {
			accepted, _ = scienceInstallRequest(choice.input, choice.repositories)
		}
	})
	if !panels.confirming || openSettings || accepted.Op != "" {
		panels.confirming = false
		panels.pending = datasession.Request{}
		v.stop()
		if openSettings {
			c.After(func() { a.openRSettings(surfaceButton) })
		} else if accepted.Op != "" {
			c.After(func() {
				current, err := a.settings.Science.Repositories()
				if a.project == p && !a.closingProject && err == nil && !s.busy && !v.input.GetEditor().CompositionActive() && choice.matches(p, v.input.Text(), current, true) {
					a.sendScience(p, accepted)
				}
			})
		}
	}
}

func (a *App) packageIndexStatus(v *sciencePackageInstaller) string {
	lang := a.language()
	switch {
	case v.cancel != nil:
		return i18n.Shared(lang, "desktop.science.install.loading")
	case v.index == nil || len(v.index.entries) == 0:
		return i18n.Shared(lang, "desktop.science.install.offline")
	case v.index.unavailable == len(v.repositories):
		return i18n.Shared(lang, "desktop.science.install.stale")
	case v.index.unavailable > 0:
		return i18n.SharedFormat(lang, "desktop.science.install.partial", map[string]string{"count": strconv.Itoa(len(v.index.entries))})
	default:
		return i18n.SharedFormat(lang, "desktop.science.install.total", map[string]string{"count": strconv.Itoa(len(v.matches)), "total": strconv.Itoa(len(v.index.entries))})
	}
}

func (a *App) scienceInstallEntry(row ui.ListRow, entry sciencePackageEntry, installed bool) {
	c, lang := row.C, a.language()
	a.scienceListRow(row).MinWidth(0).Tooltip(i18n.Shared(lang, "desktop.science.install.candidate")).Gap(8).Children(func() {
		scienceCatalogText(c, entry.Name).Mono().Weight(gfx.WeightMedium).Grow(1).Basis(0).MinWidth(0)
		if installed {
			ui.Text(c, i18n.Shared(lang, "desktop.science.install.installed")).Color(a.colors.Subtle).FontSize(a.theme.Metrics.FontSizeS).Shrink(0)
		}
		scienceCatalogText(c, entry.Version).Width(75).Color(a.colors.Subtle)
		scienceCatalogText(c, entry.source).Width(126).Color(a.colors.Subtle).FontSize(a.theme.Metrics.FontSizeS)
		ui.Icon(c, icons.Plus).Size(15, 15).Shrink(0).Color(a.colors.Subtle)
	})
}
