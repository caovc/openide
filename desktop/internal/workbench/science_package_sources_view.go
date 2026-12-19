package workbench

import (
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/desktop/internal/scienceprefs"
	"github.com/vivaui/viva/ui"
)

func (a *App) sciencePackageSourcesDialog(c ui.C, p *project) {
	lang, v := a.language(), &p.science.panels
	d := v.installer.sources
	if !a.currentPackageSources(p, d) {
		v.closePackageSources()
		return
	}
	settings := false
	height := min(510, max(320, c.Bounds().Height-2*titleBarHeight))
	ui.Modal(c, &d.open, i18n.Shared(lang, "desktop.science.sources.title"), ui.ModalSpec{Width: 626, Height: height}, func() {
		ui.Column(c.Part("body")).Fill().MinWidth(0).MinHeight(0).Clip().Gap(7).Children(func() {
			configured := i18n.Shared(lang, "desktop.science.sources.configured")
			ui.Text(c, configured).Bold().Shrink(0)
			notice, color := i18n.Shared(lang, "desktop.science.sources.session"), a.colors.Subtle
			if d.invalid {
				notice, color = i18n.Shared(lang, "desktop.science.install.invalidSource"), a.theme.Danger
			} else if len(d.configured) > 0 {
				notice = i18n.Shared(lang, "desktop.science.sources.explicit")
			}
			ui.Paragraph(c, notice, 2).FillWidth().Shrink(0).Color(color).OverflowTooltip(notice)
			if len(d.configured) > 0 {
				d.settings.Label = func(i int) string {
					host, _, _ := strings.Cut(strings.TrimPrefix(d.configured[i], "https://"), "/")
					return host
				}
				ui.List(c.Part("configured"), &d.settings, len(d.configured), func(row ui.ListRow) {
					a.packageSourceRow(row, d.settings.Label(row.Index), "", false)
				}).Label(configured).Scrollbars().FillWidth().Height(float32(min(len(d.configured), 3) * 30)).Shrink(0)
			}
			ui.Divider(c)
			project := i18n.Shared(lang, "desktop.science.sources.project")
			ui.Row(c.Part("heading")).FillWidth().Shrink(0).Items(ui.Center).Gap(10).Children(func() {
				ui.Icon(c, icons.Lock).Size(15, 15).Color(a.colors.Subtle).Shrink(0)
				ui.Text(c, project).Bold().Shrink(0)
				scienceCatalogText(c, d.snapshot.Lockfile).Mono().MinWidth(0).Grow(1).Color(a.colors.Subtle).FontSize(a.theme.Metrics.FontSizeS)
			})
			hint := i18n.Shared(lang, "desktop.science.sources.hint")
			ui.Paragraph(c, hint, 3).FillWidth().Shrink(0).Color(a.colors.Subtle).OverflowTooltip(hint)
			a.projectSourceList(c, d, project)
		})
	}, func() {
		if ui.Button(c.Part("settings"), i18n.Shared(lang, "desktop.science.install.settings")).Icon(icons.Settings).Ghost().Clicked() {
			d.open, settings = false, true
		}
		if ui.Button(c.Part("reload"), i18n.Shared(lang, "ui.refresh")).Icon(icons.RefreshCw).Outline().Disabled(d.cancel != nil).Clicked() {
			a.performed("science.packages.refreshSources", surfaceButton)
			c.After(func() { a.readPackageSources(p, d) })
		}
		if ui.Button(c.Part("done"), i18n.Shared(lang, "ui.done")).Clicked() {
			d.open = false
		}
	})
	if !d.open {
		v.closePackageSources()
		if settings {
			c.After(func() { a.openRSettings(surfaceButton) })
		}
	}
}

func (a *App) projectSourceList(c ui.C, d *sciencePackageSourceDialog, title string) {
	lang := a.language()
	message := ""
	switch {
	case d.cancel != nil:
		message = i18n.Shared(lang, "desktop.science.sources.loading")
	case d.problem == scienceprefs.ErrProjectProfile:
		message = i18n.Shared(lang, "desktop.science.sources.profileError")
	case d.problem == scienceprefs.ErrProjectLimits:
		message = i18n.Shared(lang, "desktop.science.sources.limitError")
	case d.problem == scienceprefs.ErrProjectSources:
		message = i18n.Shared(lang, "desktop.science.sources.formatError")
	case d.problem != nil:
		message = i18n.Shared(lang, "desktop.science.sources.lockError")
	case d.snapshot.Missing:
		message = i18n.Shared(lang, "desktop.science.sources.missing")
	case len(d.snapshot.Sources) == 0:
		message = i18n.Shared(lang, "desktop.science.sources.empty")
	}
	if message != "" {
		color := a.colors.Subtle
		if d.problem != nil {
			color = a.theme.Danger
		}
		ui.Row(c.Part("status")).FillWidth().Shrink(0).Items(ui.Center).Gap(8).Children(func() {
			if d.cancel != nil {
				ui.Spinner(c)
			}
			ui.Paragraph(c, message, 2).MinWidth(0).Grow(1).Color(color).OverflowTooltip(message)
		})
		return
	}
	d.project.Label = func(i int) string {
		if host := d.snapshot.Sources[i].Host; host != "" {
			return host
		}
		return i18n.Shared(lang, "desktop.science.sources.private")
	}
	ui.List(c.Part("locked"), &d.project, len(d.snapshot.Sources), func(row ui.ListRow) {
		src := d.snapshot.Sources[row.Index]
		status := ""
		if src.Configured > 0 {
			status = i18n.SharedFormat(lang, "desktop.science.sources.match", map[string]string{"number": strconv.Itoa(src.Configured)})
		} else if len(d.configured) > 0 && src.Host != "" {
			status = i18n.Shared(lang, "desktop.science.sources.other")
		}
		a.packageSourceRow(row, d.project.Label(row.Index), status, src.Host == "")
	}).Label(title).Scrollbars().FillWidth().Grow(1).MinHeight(0)
}

func (a *App) packageSourceRow(row ui.ListRow, label, status string, hidden bool) {
	c := row.C
	box := row.Element.FillWidth().Height(30).PadX(8).Items(ui.Center).Gap(8)
	if row.Selected() {
		box.Background(a.colors.Selection)
	} else {
		box.Hover(ui.Look{}.Background(a.colors.Hover))
	}
	box.Children(func() {
		ui.Text(c, strconv.Itoa(row.Index+1)).Width(22).Color(a.colors.Subtle).Shrink(0)
		name := scienceCatalogText(c, label).MinWidth(0).Grow(1)
		if hidden {
			name.Color(a.colors.Subtle)
		} else {
			name.Mono()
		}
		if status != "" {
			ui.Text(c, status).Shrink(0).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle)
		}
	})
}
