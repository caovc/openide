package workbench

import (
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

func (u *sciencePackageUpdates) stamp(lang i18n.Language) string {
	if u.checked.IsZero() {
		if u.offline {
			return i18n.Shared(lang, "desktop.science.updates.offline")
		}
		return i18n.Shared(lang, "desktop.science.updates.noIndex")
	}
	stamp := u.checked.Local().Format("2006-01-02 15:04 MST")
	if u.stale || u.offline {
		return i18n.SharedFormat(lang, "desktop.science.updates.stale", map[string]string{"time": stamp})
	}
	return i18n.SharedFormat(lang, "desktop.science.updates.checked", map[string]string{"time": stamp})
}

func (a *App) sciencePackageUpdateBar(c ui.C, p *project) {
	s, lang := &p.science, a.language()
	u := &s.panels.updates
	sourceChanged := u.mirror != a.settings.Science.CRANMirror || u.other != a.settings.Science.RRepositories
	if (u.client != nil || u.dialog != nil) && (!u.validFor(p) || sourceChanged && u.dialog == nil) {
		s.panels.discardPackageUpdates()
	}
	ui.Row(c.Part("updates")).FillWidth().Items(ui.Center).Gap(4).PadX(8).Height(logToolbarHeight).Shrink(0).Children(func() {
		before := u.scope
		options := []sciencePackageScope{packageAll, packageAttached, packageNamespaceOnly, packageUpgradable}
		ui.Select(c.Part("scope"), &u.scope, options, func(scope sciencePackageScope) string {
			switch scope {
			case packageAttached:
				return i18n.Shared(lang, "desktop.science.updates.attached")
			case packageNamespaceOnly:
				return i18n.Shared(lang, "desktop.science.packages.namespaceOnly")
			case packageUpgradable:
				return i18n.Shared(lang, "desktop.science.updates.outdated")
			default:
				return i18n.Shared(lang, "desktop.science.updates.all")
			}
		}).Label(i18n.Shared(lang, "desktop.science.updates.filter")).Width(130).Shrink(1).MinWidth(72)
		if before != u.scope {
			s.panels.packages.snapshot, s.panels.packages.indices = nil, nil
			a.performed("science.packages.filter", surfaceButton)
		}
		ui.Spacer(c)
		if u.index != nil || len(u.results) > 0 {
			label := i18n.Shared(lang, "desktop.science.updates.review")
			button := ui.Button(c.Part("review"), label).Icon(icons.ListChecks).Ghost().Shrink(0).Disabled(s.busy)
			if !c.AtLeast(ui.Width(460)) {
				button.IconOnly().Size(shellHideSize, shellHideSize).Tooltip(label)
			}
			if button.Clicked() {
				a.performed("science.packages.review", surfaceButton)
				c.After(func() { a.openSciencePackageUpdates(p, false, "") })
			}
		}
		label := i18n.Shared(lang, "desktop.science.updates.check")
		button := ui.Button(c.Part("check"), label).Icon(icons.CircleArrowUp).Ghost().Shrink(0).Disabled(s.busy)
		if !c.AtLeast(ui.Width(340)) {
			button.IconOnly().Size(shellHideSize, shellHideSize).Tooltip(label)
		}
		if button.Clicked() {
			a.performed("science.packages.check", surfaceButton)
			c.After(func() { a.openSciencePackageUpdates(p, true, "") })
		}
	})
	if u.index != nil || u.offline {
		ui.Row(c.Part("timestamp")).FillWidth().Shrink(0).PadX(10).PadY(2).Gap(6).Items(ui.Center).Children(func() {
			if u.stale || u.offline {
				ui.Icon(c, icons.CircleAlert).Size(14, 14).Color(a.theme.Danger)
			}
			ui.Text(c, u.stamp(lang)).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).MinWidth(0).Grow(1).Ellipsis().EllipsisTooltip(true)
			if u.index != nil {
				ui.Text(c, strconv.Itoa(len(u.index))).Color(a.colors.Subtle).Shrink(0)
			}
		})
	}
	ui.Divider(c)
}

func (a *App) sciencePackageUpdateDialog(c ui.C, p *project) {
	lang, v := a.language(), &p.science.panels
	u := &v.updates
	d := u.dialog
	if !a.currentPackageUpdates(p, d) {
		v.closePackageUpdates()
		return
	}
	busy := d.operation != "" || p.science.busy
	height := min(538, max(324, c.Bounds().Height-2*titleBarHeight))
	ui.Modal(c, &d.open, i18n.Shared(lang, "desktop.science.updates.title"), ui.ModalSpec{Width: 760, Height: height, NoClose: d.operation == "apply"}, func() {
		ui.Column(c.Part("body")).Fill().MinHeight(0).Clip().Gap(8).Children(func() {
			if d.operation != "" {
				title := i18n.Shared(lang, "desktop.science.updates.checking")
				switch d.operation {
				case "plan":
					title = i18n.Shared(lang, "desktop.science.updates.planning")
				case "apply":
					title = i18n.Shared(lang, "desktop.science.updates.applying")
				}
				ui.Row(c.Part("progress")).FillWidth().Height(shellHideSize).Shrink(0).Items(ui.Center).Gap(8).Children(func() {
					ui.Spinner(c)
					ui.Text(c, title).MinWidth(0).Ellipsis().EllipsisTooltip(true)
				})
			}
			switch d.step {
			case upgradeChoose:
				a.sciencePackageChoices(c, u, d, busy)
			case upgradeReview:
				title := i18n.Shared(lang, "desktop.science.updates.planHint")
				if d.retry {
					title = i18n.Shared(lang, "desktop.science.updates.retryHint")
				}
				ui.Text(c, title).Bold().FillWidth().Shrink(0).Ellipsis().EllipsisTooltip(true)
				a.sciencePackageOutcomes(c, d, d.plan)
			case upgradeResults:
				ui.Text(c, sciencePackageSummary(lang, u.results)).Bold().FillWidth().Shrink(0).Ellipsis().EllipsisTooltip(true)
				a.sciencePackageOutcomes(c, d, u.results)
			}
			if d.problem != "" {
				ui.Paragraph(c, d.problem, 3).FillWidth().Shrink(0).Color(a.theme.Danger).OverflowTooltip(d.problem)
			}
		})
	}, func() {
		cancel := i18n.Shared(lang, "ui.cancel")
		if d.step == upgradeResults {
			cancel = i18n.Shared(lang, "ui.done")
		}
		if ui.Button(c.Part("close"), cancel).Outline().Disabled(d.operation == "apply").Clicked() {
			d.open = false
		}
		if d.step != upgradeChoose {
			if ui.Button(c.Part("back"), i18n.Shared(lang, "desktop.science.updates.back")).Ghost().Disabled(busy).Clicked() {
				a.performed("science.packages.back", surfaceButton)
				c.After(func() {
					d.step, d.problem, d.approval = upgradeChoose, "", 0
					if d.retry {
						d.step = upgradeResults
						d.retry = false
					}
					d.filter(u.index, d.query)
				})
			}
		} else if len(u.results) > 0 {
			if ui.Button(c.Part("last"), i18n.Shared(lang, "desktop.science.updates.results")).Icon(icons.History).Ghost().Disabled(busy).Clicked() {
				a.performed("science.packages.results", surfaceButton)
				c.After(func() { d.step, d.list, d.problem = upgradeResults, ui.ListState{}, "" })
			}
		}
		ui.Spacer(c)
		switch d.step {
		case upgradeChoose:
			if _, clicked := a.toolIconButton(c.Part("refresh"), i18n.Shared(lang, "desktop.science.updates.check"), icons.RefreshCw, false, busy); clicked {
				a.performed("science.packages.check", surfaceButton)
				c.After(func() { a.checkSciencePackageUpdates(p, d) })
			}
			if ui.Button(c.Part("plan"), i18n.Shared(lang, "desktop.science.updates.plan")).Disabled(busy || len(d.checked) == 0).Clicked() {
				names := d.selection(u.index)
				a.performed("science.packages.plan", surfaceButton)
				c.After(func() { a.reviewSciencePackageUpdates(p, d, names, false) })
			}
		case upgradeReview:
			n := d.readyCount()
			title := i18n.SharedFormat(lang, "desktop.science.updates.apply", map[string]string{"count": strconv.Itoa(n)})
			if n == 1 {
				title = i18n.Shared(lang, "desktop.science.updates.applyOne")
			}
			if ui.Button(c.Part("apply"), title).Disabled(busy || n == 0 || d.approval == 0).Clicked() {
				approval := d.approval
				a.performed("science.packages.apply", surfaceButton)
				c.After(func() { a.applySciencePackageUpdates(p, d, approval) })
			}
		case upgradeResults:
			failed := sciencePackageFailures(u.results)
			if len(failed) > 0 && ui.Button(c.Part("retry"), i18n.Shared(lang, "desktop.science.updates.retry")).Disabled(busy).Clicked() {
				a.performed("science.packages.retry", surfaceButton)
				c.After(func() { a.reviewSciencePackageUpdates(p, d, failed, true) })
			}
		}
	})
	if !d.open {
		a.performed("science.packages.close", surfaceButton)
		v.closePackageUpdates()
	}
}

func (a *App) sciencePackageChoices(c ui.C, u *sciencePackageUpdates, d *scienceUpgradeDialog, busy bool) {
	lang := a.language()
	if u.index == nil {
		if !busy {
			ui.Paragraph(c, u.stamp(lang), 3).FillWidth().Color(a.colors.Subtle)
		}
		ui.Spacer(c)
		return
	}
	stamp := ui.Text(c, u.stamp(lang)).FillWidth().Shrink(0).Ellipsis().EllipsisTooltip(true).Color(a.colors.Subtle)
	if u.stale || u.offline {
		stamp.Color(a.theme.Danger)
	}
	if len(u.index) == 0 {
		ui.Text(c, i18n.Shared(lang, "desktop.science.updates.current")).FillWidth().Shrink(0).Ellipsis().EllipsisTooltip(true)
		ui.Spacer(c)
		return
	}
	search := i18n.Shared(lang, "desktop.science.updates.search")
	query := d.query
	field := ui.TextField(c.Part("query"), &query, search, search).Icon(icons.Search).FillWidth().Shrink(0).Disabled(busy)
	if query != "" && field.Action(icons.X, i18n.Shared(lang, "ui.clear")).ActionClicked() && !busy {
		query = ""
	}
	if query != d.query && !busy {
		d.filter(u.index, query)
	}
	ui.Row(c.Part("selection")).FillWidth().Shrink(0).Items(ui.Center).Gap(6).Children(func() {
		summary := i18n.SharedFormat(lang, "desktop.science.updates.selected", map[string]string{"count": strconv.Itoa(len(d.checked))})
		ui.Text(c, summary).Color(a.colors.Subtle).MinWidth(0).Ellipsis().EllipsisTooltip(true)
		ui.Spacer(c)
		if ui.Button(c.Part("all"), i18n.Shared(lang, "desktop.science.updates.selectVisible")).Small().Ghost().Disabled(busy || len(d.shown) == 0 || len(d.checked) >= installBatchLimit).Clicked() {
			a.performed("science.packages.select", surfaceButton)
			for _, i := range d.shown {
				d.check(u.index[i].Name, true)
				if len(d.checked) == installBatchLimit {
					break
				}
			}
		}
		if ui.Button(c.Part("none"), i18n.Shared(lang, "desktop.science.updates.clearVisible")).Small().Ghost().Disabled(busy || len(d.shown) == 0 || len(d.checked) == 0).Clicked() {
			a.performed("science.packages.clear", surfaceButton)
			for _, i := range d.shown {
				d.check(u.index[i].Name, false)
			}
		}
	})
	if len(d.shown) == 0 {
		ui.Text(c, i18n.Shared(lang, "native.noMatches")).Color(a.colors.Subtle).FillWidth()
		ui.Spacer(c)
		return
	}
	a.scienceUpgradeHeadings(c)
	d.list.Label = func(i int) string { return u.index[d.shown[i]].Name }
	d.list.Key = func(i int) int { return d.shown[i] }
	ui.List(c.Part("candidates"), &d.list, len(d.shown), func(row ui.ListRow) {
		item := u.index[d.shown[row.Index]]
		k := row.C
		a.scienceListRow(row).Gap(8).Children(func() {
			label := i18n.SharedFormat(lang, "desktop.science.updates.select", map[string]string{"name": item.Name})
			checked := d.checked[item.Name]
			picker := ui.Checkbox(k.Part("include"), &checked, "").Label(label).Disabled(busy || !checked && len(d.checked) >= installBatchLimit)
			if picker.Changed() {
				d.check(item.Name, checked)
				a.performed("science.packages.choose", surfaceButton)
			}
			scienceCatalogText(k, item.Name).Mono().Grow(1).MinWidth(0)
			scienceCatalogText(k, item.Version).Mono().Width(112).Shrink(1)
			scienceCatalogText(k, item.Available).Mono().Width(112).Shrink(1).Color(a.colors.Accent)
			status := ""
			if item.Loaded {
				status = i18n.Shared(lang, "desktop.science.updates.attached")
			} else if item.NamespaceOnly {
				status = i18n.Shared(lang, "desktop.science.packages.namespaceOnly")
			}
			scienceCatalogText(k, status).Color(a.colors.Subtle).Width(110).Shrink(1)
		})
	}).Label(i18n.Shared(lang, "desktop.science.updates.outdated")).Scrollbars().FillWidth().Grow(1).MinHeight(0)
}

func (a *App) scienceUpgradeHeadings(c ui.C) {
	lang := a.language()
	ui.Row(c.Part("headings")).FillWidth().Height(shellHideSize).Shrink(0).Items(ui.Center).PadX(10).Gap(8).Children(func() {
		a.scienceCatalogHeading(c, i18n.Shared(lang, "desktop.science.panels.packageName")).Grow(1).MinWidth(0)
		a.scienceCatalogHeading(c, i18n.Shared(lang, "desktop.science.updates.installed")).Width(112).Shrink(1)
		a.scienceCatalogHeading(c, i18n.Shared(lang, "desktop.science.updates.available")).Width(112).Shrink(1)
		a.scienceCatalogHeading(c, i18n.Shared(lang, "desktop.science.packages.status")).Width(110).Shrink(1)
	})
	ui.Divider(c)
}

func sciencePackageSummary(lang i18n.Language, items []datasession.PackageUpgrade) string {
	updated, failed := 0, 0
	for _, item := range items {
		switch item.Status {
		case "upgraded":
			updated++
		case "failed", "read-only":
			failed++
		}
	}
	return i18n.SharedFormat(lang, "desktop.science.updates.summary", map[string]string{
		"updated": strconv.Itoa(updated), "failed": strconv.Itoa(failed), "skipped": strconv.Itoa(len(items) - updated - failed),
	})
}

func scienceUpgradeStatus(lang i18n.Language, status string) string {
	switch status {
	case "planned":
		return i18n.Shared(lang, "desktop.science.updates.ready")
	case "upgraded":
		return i18n.Shared(lang, "desktop.science.updates.updated")
	case "current":
		return i18n.Shared(lang, "desktop.science.updates.upToDate")
	case "missing":
		return i18n.Shared(lang, "desktop.science.updates.missing")
	case "unavailable":
		return i18n.Shared(lang, "desktop.science.updates.unavailable")
	case "unsupported-source":
		return i18n.Shared(lang, "desktop.science.updates.sourceUnavailable")
	case "unsupported-renv":
		return i18n.Shared(lang, "desktop.science.updates.renvUnavailable")
	case "restart":
		return i18n.Shared(lang, "desktop.science.updates.restart")
	case "read-only":
		return i18n.Shared(lang, "desktop.science.updates.readOnly")
	default:
		return i18n.Shared(lang, "desktop.science.updates.failed")
	}
}

func (a *App) sciencePackageOutcomes(c ui.C, d *scienceUpgradeDialog, items []datasession.PackageUpgrade) {
	if len(items) == 0 {
		return
	}
	lang := a.language()
	ui.Row(c.Part("destination")).FillWidth().Shrink(0).Items(ui.Center).Gap(8).Children(func() {
		ui.Text(c, i18n.Shared(lang, "desktop.science.updates.library")).Color(a.colors.Subtle).Shrink(0)
		scienceCatalogText(c, items[0].Library).Mono().MinWidth(0).Grow(1)
	})
	a.scienceUpgradeHeadings(c)
	d.list.Label = func(i int) string { return items[i].Name }
	ui.List(c.Part("outcomes"), &d.list, len(items), func(row ui.ListRow) {
		item, k := items[row.Index], row.C
		status := scienceUpgradeStatus(lang, item.Status)
		trouble := item.Status != "planned" && item.Status != "upgraded" && item.Status != "current"
		height := float32(58)
		if trouble {
			height += 22
		}
		row.Element.Column().FillWidth().Height(height).PadX(10).PadY(5).Gap(3).Children(func() {
			ui.Row(k.Part("versions")).FillWidth().Height(21).Items(ui.Center).Gap(8).Children(func() {
				scienceCatalogText(k, item.Name).Mono().Bold().Grow(1).MinWidth(0)
				scienceCatalogText(k, item.Version).Mono().Width(112).Shrink(1)
				scienceCatalogText(k, item.Available).Mono().Width(112).Shrink(1)
				if trouble && item.Status != "failed" {
					status = i18n.Shared(lang, "desktop.science.job.skipped")
					if d.step == upgradeReview || item.Status == "read-only" {
						status = i18n.Shared(lang, "desktop.science.updates.blocked")
					}
				}
				state := scienceCatalogText(k, status).Width(110).Shrink(1)
				if trouble {
					state.Color(a.theme.Danger)
				} else {
					state.Color(a.colors.Success)
				}
			})
			ui.Row(k.Part("source")).FillWidth().Height(19).Items(ui.Center).Gap(8).Children(func() {
				ui.Text(k, i18n.Shared(lang, "desktop.science.updates.repository")).Color(a.colors.Subtle).FontSize(a.theme.Metrics.FontSizeS).Shrink(0)
				scienceCatalogText(k, sciencePackageOrigin(item.Repository)).Color(a.colors.Subtle).FontSize(a.theme.Metrics.FontSizeS).MinWidth(0).Grow(1)
			})
			if trouble {
				detail := scienceUpgradeStatus(lang, item.Status)
				if item.Status == "failed" && strings.TrimSpace(item.Error) != "" {
					detail = truncateDisplayText(item.Error, 480)
				}
				scienceCatalogText(k, detail).Color(a.theme.Danger).FillWidth().FontSize(a.theme.Metrics.FontSizeS)
			}
		})
	}).Label(i18n.Shared(lang, "desktop.science.updates.detail")).Scrollbars().FillWidth().Grow(1).MinHeight(0)
}
