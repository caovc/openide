package settingswindow

import (
	"errors"
	"runtime"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

func scienceSessionTool(page pageID) scienceTool {
	if page == pageSAS {
		return toolSAS
	}
	return toolR
}

func (w *window) sciencePage(c ui.C, page pageID) {
	lang := w.marketLanguage()
	tool := scienceSessionTool(page)
	d := w.science.draft(tool)
	supported := page == pageR || w.science.windows
	path := *tool.path(&w.sess.values.Science)
	if !d.ready {
		d.input.SetText(path)
		d.ready = true
		if supported {
			w.checkSciencePath(tool, path, false)
		}
	}
	title := i18n.Shared(lang, "desktop.science.preferences.rTitle")
	help := i18n.Shared(lang, "desktop.science.preferences.rHelp")
	if page == pageSAS {
		title = i18n.Shared(lang, "desktop.science.preferences.sasTitle")
		help = i18n.Shared(lang, "desktop.science.preferences.sasHelp")
	} else if runtime.GOOS == "darwin" {
		help = i18n.Shared(lang, "desktop.science.preferences.rHelpMac")
	}
	disabled := !supported || w.ctrl.opts.SetScience == nil
	w.pageScroll(c, page, func() {
		w.card(c.Part("session"), title, help, func() {
			ui.Column(c).FillWidth().Gap(8).PadY(5).Children(func() {
				if !supported {
					ui.Wrap(c, i18n.Shared(lang, "desktop.science.preferences.windowsOnly")).Color(w.pal.muted)
				}
				w.sciencePathEditor(c, lang, tool, path, title, disabled)
			})
		})
		w.card(c.Part("console"), i18n.Shared(lang, "desktop.science.preferences.console"), "", func() {
			prefs := w.sess.values.Science
			if page == pageR {
				start := i18n.Shared(lang, "desktop.science.preferences.autoStart")
				w.settingsRow(c.Part("auto-start"), start, i18n.Shared(lang, "desktop.science.preferences.autoStartHelp"), func() {
					enabled := !prefs.DisableRAutoStart
					if ui.Switch(c.Part("auto-start-switch"), &enabled, "").Label(start).Disabled(disabled).Changed() {
						prefs.DisableRAutoStart = !enabled
						w.setScience(prefs)
					}
					ui.Text(c, i18n.Shared(lang, "desktop.science.preferences.nextLayout")).FontSize(w.theme.Metrics.FontSizeS).
						Color(w.pal.muted).Grow(1).MinWidth(0).Shrink(1).Ellipsis().EllipsisTooltip(true)
				})
				title := i18n.Shared(lang, "desktop.science.preferences.suggestions")
				w.settingsRow(c.Part("suggestions"), title, i18n.Shared(lang, "desktop.science.preferences.suggestionsHelp"), func() {
					enabled := !prefs.DisableRConsoleSuggestions
					if ui.Switch(c, &enabled, "").Label(title).Disabled(disabled).Changed() {
						prefs.DisableRConsoleSuggestions = !enabled
						w.setScience(prefs)
					}
				})
				if w.ctrl.opts.SetUseMagrittrPipe != nil {
					w.rPipeRow(c.Part("r-pipe"), lang)
				}
			} else {
				title := i18n.Shared(lang, "desktop.science.preferences.stay")
				w.settingsRow(c.Part("stay"), title, i18n.Shared(lang, "desktop.science.preferences.stayHelp"), func() {
					if ui.Switch(c, &prefs.KeepSASConsole, "").Label(title).Disabled(disabled).Changed() {
						w.setScience(prefs)
					}
				})
			}
		})
		if page == pageR {
			w.scienceRepositoryCard(c.Part("repositories"), lang, disabled)
			formatter := &w.science.air
			configured := w.sess.values.Science.AirExecutable
			if !formatter.ready {
				formatter.input.SetText(configured)
				formatter.ready = true
				if configured != "" {
					w.checkSciencePath(toolAir, configured, false)
				}
			}
			title := i18n.Shared(lang, "desktop.science.air.title")
			w.card(c.Part("air"), title, i18n.Shared(lang, "desktop.science.air.help"), func() {
				ui.Column(c.Part("air-path")).FillWidth().Gap(8).PadY(5).Children(func() {
					w.sciencePathEditor(c.Part("air-path"), lang, toolAir, configured, title, disabled)
				})
			})
		}
	})
}

func (w *window) sciencePathEditor(c ui.C, lang i18n.Language, tool scienceTool, path, title string, disabled bool) {
	d := w.science.draft(tool)
	saving := d.work != nil && d.work.apply
	placeholder := i18n.Shared(lang, "desktop.science.preferences.path")
	if tool == toolAir {
		placeholder = i18n.Shared(lang, "desktop.science.air.path")
	}
	ui.Row(c.Part("file")).FillWidth().Items(ui.Center).Gap(8).Children(func() {
		input := ui.TextField(c.Part("path"), &d.input, title, placeholder).
			Grow(1).Shrink(1).MinWidth(0).Disabled(disabled || saving)
		if input.Changed() {
			d.edit()
		}
		if !disabled && !saving && d.input.Text() != "" && input.Action(icons.X, i18n.Shared(lang, "desktop.science.preferences.clear")).ActionClicked() {
			d.input.SetText("")
			d.edit()
		}
		if ui.Button(c.Part("browse"), i18n.Shared(lang, "desktop.science.preferences.browse")).Icon(icons.Folder).Outline().
			Shrink(0).Disabled(disabled || saving).Clicked() {
			c.After(func() { w.chooseSciencePath(lang, tool) })
		}
	})
	if tool == toolSAS && !w.science.windows {
		return
	}
	dirty := d.input.Text() != path
	ui.Row(c.Part("status")).FillWidth().Items(ui.Center).Gap(6).Children(func() {
		if w.iconButton(c.Part("retry"), icons.RefreshCw, i18n.Shared(lang, "desktop.science.preferences.retry"), d.work != nil) {
			w.checkSciencePath(tool, path, false)
		}
		status := d.status(lang, path)
		if tool == toolAir && path == "" && d.work == nil {
			status = i18n.Shared(lang, "desktop.science.air.empty")
		}
		ui.Text(c, status).Color(w.pal.muted).FontSize(w.theme.Metrics.FontSizeS).
			Grow(1).MinWidth(0).Shrink(1).Ellipsis().EllipsisTooltip(true)
		if dirty && ui.Button(c.Part("discard"), i18n.Shared(lang, "desktop.science.preferences.discard")).Ghost().
			Shrink(0).Disabled(saving).Clicked() {
			d.input.SetText(path)
			d.edit()
		}
		if ui.Button(c.Part("apply"), i18n.Shared(lang, "desktop.science.preferences.apply")).
			Shrink(0).Disabled(disabled || !dirty || d.work != nil).Clicked() {
			w.checkSciencePath(tool, d.input.Text(), true)
		}
	})
	var note string
	color := w.pal.danger
	switch {
	case d.browseFailed:
		note = i18n.Shared(lang, "desktop.science.preferences.dialogFailed")
	case d.invalid || !dirty && path != "" && d.probeFailed:
		note = i18n.Shared(lang, "desktop.science.preferences.invalid")
		if w.science.windows {
			note = i18n.Shared(lang, "desktop.science.preferences.invalidWin")
		}
	case d.conflict:
		note = i18n.Shared(lang, "desktop.science.preferences.conflict")
	case dirty || d.applied:
		note = i18n.Shared(lang, "desktop.science.preferences.nextSession")
		if tool == toolAir {
			note = i18n.Shared(lang, "desktop.science.air.applyHint")
		}
		color = w.pal.muted
	}
	if note != "" {
		ui.Wrap(c, note).FontSize(w.theme.Metrics.FontSizeS).Color(color)
	}
}

func (d *sciencePath) status(lang i18n.Language, path string) string {
	switch {
	case d.work != nil:
		return i18n.Shared(lang, "desktop.science.preferences.pending")
	case path != "":
		return i18n.SharedFormat(lang, "desktop.science.preferences.configured", map[string]string{"path": path})
	case d.probeFailed:
		return i18n.Shared(lang, "desktop.science.preferences.failed")
	case d.resolved == "":
		return i18n.Shared(lang, "desktop.science.preferences.missing")
	default:
		return i18n.SharedFormat(lang, "desktop.science.preferences.auto", map[string]string{"path": d.resolved})
	}
}

func (w *window) chooseSciencePath(lang i18n.Language, tool scienceTool) {
	title := i18n.Shared(lang, "desktop.science.preferences.chooseR")
	if tool == toolSAS {
		title = i18n.Shared(lang, "desktop.science.preferences.chooseSAS")
	} else if tool == toolAir {
		title = i18n.Shared(lang, "desktop.science.air.choose")
	}
	options := app.OpenFileOptions{Title: title}
	if w.science.windows {
		options.Filters = []app.FileFilter{{Name: title, Pattern: "*.exe"}}
	}
	paths, err := w.science.browse(options)
	// log-exempt: 用户取消：关闭原生选择器保留路径草稿。
	if errors.Is(err, app.ErrCanceled) || w.sess.finished.Load() {
		return
	}
	d := w.science.draft(tool)
	if err != nil {
		d.browseFailed = true
		w.reportEssentialsFailure("science_executable_picker", errors.New("executable picker failed"))
	} else if len(paths) > 0 && paths[0] != "" {
		d.input.SetText(paths[0])
		d.edit()
	}
	w.inv.Invalidate()
}
