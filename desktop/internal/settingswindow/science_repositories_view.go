package settingswindow

import (
	"slices"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/desktop/internal/scienceprefs"
	"github.com/vivaui/viva/ui"
)

func (w *window) scienceRepositoryCard(c ui.C, lang i18n.Language, disabled bool) {
	d, p := &w.science.repos, w.sess.values.Science
	if !d.ready {
		d.load(p)
	}
	w.card(c, i18n.Shared(lang, "desktop.science.repositories.title"), i18n.Shared(lang, "desktop.science.repositories.help"), func() {
		ui.Column(c).FillWidth().Gap(6).PadY(5).Children(func() {
			addressID := ui.ID(c.Part("mirror-editor"))
			title := i18n.Shared(lang, "desktop.science.repositories.mirror")
			w.settingsRow(c.Part("mirror"), title, i18n.Shared(lang, "desktop.science.repositories.mirrorHelp"), func() {
				current := d.mirror.Text()
				choices := []string{"", scienceprefs.DefaultCRAN, tunaCRAN, ustcCRAN, customCRAN}
				if d.custom || !slices.Contains(choices, current) {
					current = customCRAN
				}
				label := func(value string) string {
					switch value {
					case "":
						if d.extra.Text() != "" {
							return i18n.Shared(lang, "desktop.science.repositories.autoCloud")
						}
						return i18n.Shared(lang, "desktop.science.repositories.inherit")
					case scienceprefs.DefaultCRAN:
						return i18n.Shared(lang, "desktop.science.repositories.cloud")
					case tunaCRAN:
						return i18n.Shared(lang, "desktop.science.repositories.tuna")
					case ustcCRAN:
						return i18n.Shared(lang, "desktop.science.repositories.ustc")
					default:
						return i18n.Shared(lang, "desktop.science.repositories.custom")
					}
				}
				if ui.Select(c, &current, choices, label).FillWidth().Label(title).Disabled(disabled).Changed() {
					d.custom = current == customCRAN
					if d.custom {
						d.mirror.SetText("")
						c.Canvas().RequestFocusOnce(addressID)
					} else {
						d.mirror.SetText(current)
					}
				}
			})
			field := ui.TextField(c.Part("address"), &d.mirror, i18n.Shared(lang, "desktop.science.repositories.mirrorURL"), scienceprefs.DefaultCRAN, ui.WithID(addressID)).FillWidth().Disabled(disabled)
			if (d.mirror.Text() != "" || d.custom) && !disabled && field.Action(icons.X, i18n.Shared(lang, "desktop.science.repositories.clear")).ActionClicked() {
				d.mirror.SetText("")
				d.custom = false
			}
			extra := i18n.Shared(lang, "desktop.science.repositories.extra")
			ui.Row(c.Part("extra-title")).FillWidth().Items(ui.Center).Gap(6).Children(func() {
				ui.Text(c, extra).FontSize(12).Color(w.pal.text)
				w.infoButton(c, i18n.Shared(lang, "desktop.science.repositories.extraHelp"))
			})
			ui.TextArea(c.Part("extra"), &d.extra, extra, i18n.Shared(lang, "desktop.science.repositories.extraHint")).FillWidth().Height(58).Disabled(disabled)
			next, err := d.candidate(p)
			dirty := d.dirty(p)
			if !dirty {
				d.conflict = false
			}
			note := ""
			switch {
			case d.conflict:
				note = i18n.Shared(lang, "desktop.science.repositories.conflict")
			case err == scienceprefs.ErrRepositoryLimit:
				note = i18n.Shared(lang, "desktop.science.repositories.limit")
			case err != nil:
				note = i18n.Shared(lang, "desktop.science.repositories.invalid")
			case d.hidden:
				note = i18n.Shared(lang, "desktop.science.repositories.hidden")
			}
			if note != "" {
				ui.Wrap(c, note).FontSize(w.theme.Metrics.FontSizeS).Color(w.pal.danger)
			}
			ui.Row(c.Part("actions")).FillWidth().Items(ui.Center).Gap(6).Children(func() {
				ui.Text(c, i18n.Shared(lang, "desktop.science.repositories.scope")).FontSize(w.theme.Metrics.FontSizeS).Color(w.pal.muted).Grow(1).MinWidth(0).Shrink(1).Ellipsis().EllipsisTooltip(true)
				if w.iconButton(c.Part("clear"), icons.RotateCcw, i18n.Shared(lang, "desktop.science.repositories.clearAll"), disabled || !d.custom && d.mirror.Text() == "" && d.extra.Text() == "") {
					d.mirror.SetText("")
					d.extra.SetText("")
					d.custom = false
				}
				if dirty && ui.Button(c.Part("discard"), i18n.Shared(lang, "desktop.science.repositories.discard")).Ghost().Shrink(0).Clicked() {
					d.load(p)
				}
				if ui.Button(c.Part("apply"), i18n.Shared(lang, "desktop.science.repositories.apply")).Shrink(0).Disabled(disabled || !dirty || err != nil || d.conflict).Clicked() {
					w.applyRepositories(next)
				}
			})
		})
	})
}
