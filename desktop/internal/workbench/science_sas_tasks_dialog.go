package workbench

import (
	"context"
	"errors"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations/sascode"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

func sasTaskLabel(lang i18n.Language, value string) string {
	switch value {
	case "query":
		return i18n.Shared(lang, "desktop.sasTasks.query")
	case "summary":
		return i18n.Shared(lang, "desktop.sasTasks.summary")
	case "frequency":
		return i18n.Shared(lang, "desktop.sasTasks.frequency")
	case "sort":
		return i18n.Shared(lang, "desktop.sasTasks.sort")
	case "chart":
		return i18n.Shared(lang, "desktop.sasTasks.chart")
	case "contents":
		return i18n.Shared(lang, "desktop.sasTasks.contents")
	case "correlation":
		return i18n.Shared(lang, "desktop.sasTasks.correlation")
	case "regression":
		return i18n.Shared(lang, "desktop.sasTasks.regression")
	case "import":
		return i18n.Shared(lang, "desktop.sasTasks.import")
	case "export":
		return i18n.Shared(lang, "desktop.sasTasks.export")
	case "left":
		return i18n.Shared(lang, "desktop.sasTasks.left")
	case "inner":
		return i18n.Shared(lang, "desktop.sasTasks.inner")
	case "count":
		return i18n.Shared(lang, "desktop.sasTasks.count")
	case "sum":
		return i18n.Shared(lang, "desktop.sasTasks.sum")
	case "mean":
		return i18n.Shared(lang, "desktop.sasTasks.mean")
	case "min":
		return i18n.Shared(lang, "desktop.sasTasks.min")
	case "max":
		return i18n.Shared(lang, "desktop.sasTasks.max")
	case "histogram":
		return i18n.Shared(lang, "desktop.sasTasks.histogram")
	case "bar":
		return i18n.Shared(lang, "desktop.sasTasks.bar")
	case "scatter":
		return i18n.Shared(lang, "desktop.sasTasks.scatter")
	case "line":
		return i18n.Shared(lang, "desktop.sasTasks.line")
	}
	return i18n.Shared(lang, "desktop.sasTasks.none")
}

func sasTaskError(lang i18n.Language, err error) string {
	switch err {
	case sascode.ErrTable:
		return i18n.Shared(lang, "desktop.sasTasks.invalidTable")
	case sascode.ErrTarget:
		return i18n.Shared(lang, "desktop.sasTasks.invalidTarget")
	case sascode.ErrPath:
		return i18n.Shared(lang, "desktop.sasTasks.invalidPath")
	case sascode.ErrColumn:
		return i18n.Shared(lang, "desktop.sasTasks.invalidColumn")
	case sascode.ErrJoin:
		return i18n.Shared(lang, "desktop.sasQueryAdvanced.invalidJoin")
	case sascode.ErrAlias:
		return i18n.Shared(lang, "desktop.sasQueryAdvanced.invalidAlias")
	case sascode.ErrLimit:
		return i18n.Shared(lang, "desktop.sasQueryAdvanced.invalidLimit")
	case sascode.ErrNumeric:
		return i18n.Shared(lang, "desktop.sasTasks.numeric")
	case sascode.ErrFilter:
		return i18n.Shared(lang, "desktop.sasTasks.invalidFilter")
	default:
		return i18n.Shared(lang, "desktop.sasTasks.invalidTask")
	}
}

func (a *App) sasTaskDialog(c ui.C, p *project, d *sasTaskDraft) {
	lang, t := a.language(), &d.spec
	title := sasTaskLabel(lang, t.Mode)
	busy := p.science.busy || d.browsing
	var code string
	// Keep the system title bar controls outside the modal on short windows.
	height := min(570, max(360, c.Bounds().Height-2*titleBarHeight))
	ui.Modal(c, &d.open, title, ui.ModalSpec{Width: 936, Height: height}, func() {
		ui.Row(c.Part("content")).Fill().Gap(14).Children(func() {
			ui.Scroll(c.Part("configuration")).FillHeight().Grow(5).Basis(0).MinWidth(0).Scrollbars().Gap(10).PadX(3).Children(func() {
				if t.Source.Name != "" {
					ui.Row(c.Part("dataset")).Height(shellHideSize).Shrink(0).FillWidth().Items(ui.Center).Children(func() {
						ui.Text(c, t.Source.Name).Mono().Bold().Color(a.colors.Accent).FillWidth().Ellipsis().EllipsisTooltip(true)
					})
				}
				if !d.ready() {
					if busy {
						ui.Spinner(c)
					} else {
						ui.Paragraph(c, i18n.Shared(lang, "desktop.sasTasks.emptySchema"), 3).Color(a.colors.Subtle)
						if ui.Button(c.Part("read"), i18n.Shared(lang, "desktop.sasTasks.load")).Outline().Clicked() {
							c.After(func() { a.sendScience(p, datasession.Request{Op: "schema", Name: t.Source.Name}) })
						}
					}
					return
				}
				a.sasTaskSettings(c.Part("roles"), p, d)
			})
			ui.Divider(c).FillHeight()
			ui.Column(c.Part("program")).FillHeight().Grow(4).Basis(0).MinWidth(0).Gap(8).Children(func() {
				var err error
				if d.ready() {
					code, err = t.Build()
				}
				d.review(code)
				check := d.validation
				hasLog := check != nil && check.log != ""
				preview, log := i18n.Shared(lang, "desktop.sasTasks.preview"), i18n.Shared(lang, "desktop.sasTasks.validationLog")
				label, value, out := preview, code, &d.preview
				if hasLog && check.tab == 1 {
					label, value, out = log, check.log, &check.output
				}
				ui.Row(c.Part("heading")).FillWidth().Height(shellHideSize).Shrink(0).Items(ui.Center).Gap(4).Children(func() {
					if hasLog {
						a.toolTabsWith(c.Part("views"), check.tab, []string{preview, log}, func(i int) { check.tab = i })
						ui.Spacer(c)
					} else {
						ui.Text(c, label).Bold().Grow(1).Basis(0).MinWidth(0).Ellipsis().EllipsisTooltip(true)
					}
					if _, clicked := a.toolIconButton(c.Part("wrap"), a.text.Console.Wrap, icons.WrapText, out.wrap, false); clicked {
						out.wrap = !out.wrap
					}
				})
				ui.Column(c.Part("code")).FillWidth().Grow(1).MinHeight(0).Clip().Background(a.colors.Editor).Children(func() {
					switch {
					case err != nil:
						ui.Column(c).Fill().Center().PadX(shellContentPad).Children(func() {
							ui.Paragraph(c, sasTaskError(lang, err), 6).FillWidth().TextCenter().Color(a.colors.Subtle)
						})
					case code == "":
						a.panelMessage(c, i18n.Shared(lang, "desktop.sasTasks.emptySchema"), a.colors.Subtle)
					default:
						a.sasDocument(c, p, out, value, label, "")
					}
				})
				if t.Mode == "query" && code != "" {
					status, color := a.sasValidationStatus(p, d)
					ui.Paragraph(c, status, 3).FillWidth().Shrink(0).Color(color)
				}
				if d.destination != "" {
					ui.Text(c, i18n.Shared(lang, "desktop.sasTasks.target")).Color(a.colors.Subtle)
					ui.Text(c, d.destination).Mono().FillWidth().Ellipsis().EllipsisTooltip(true)
					confirm := i18n.Shared(lang, "desktop.sasTasks.confirm")
					// Keep the entire write acknowledgement legible in a narrow preview.
					ui.Row(c.Part("review")).FillWidth().Shrink(0).Items(ui.Center).Gap(5).Children(func() {
						check := ui.Checkbox(c.Part("acknowledge"), &d.confirmed, "").Label(confirm).Shrink(0).Disabled(code == "")
						ui.Wrap(c, confirm).FontSize(a.theme.Metrics.FontSizeM).Shrink(1).MinWidth(0).LabelFor(check.N().ID)
					})
				}
			})
		})
	}, func() {
		if ui.Button(c.Part("cancel"), i18n.Shared(lang, "ui.cancel")).Outline().Clicked() {
			d.open = false
		}
		ui.Spacer(c)
		compact := c.Bounds().Width < 760
		copyLabel := i18n.Shared(lang, "desktop.sasTasks.copy")
		copyButton := ui.Button(c.Part("copy"), copyLabel).Icon(icons.Copy).Ghost().Disabled(code == "")
		if compact {
			copyButton = copyButton.IconOnly().Tooltip(copyLabel)
		}
		if copyButton.Clicked() {
			c.After(func() { a.copyMenuText(code) })
		}
		if t.Mode == "query" && ui.Button(c.Part("validate"), i18n.Shared(lang, "desktop.sasTasks.validate")).
			Icon(icons.ListChecks).Outline().Tooltip(i18n.Shared(lang, "desktop.sasTasks.validateHint")).
			Disabled(busy || code == "").Clicked() {
			c.After(func() { a.validateSASQuery(p, d, code) })
		}
		disabled := busy || code == "" || d.destination != "" && !d.confirmed
		stepLabel := i18n.Shared(lang, "desktop.sasTasks.addStep")
		add := ui.Button(c.Part("step"), stepLabel).Icon(icons.ListPlus).Outline().Disabled(disabled)
		if compact {
			add = add.IconOnly().Tooltip(stepLabel)
		}
		if add.Clicked() {
			c.After(func() { a.submitSASTask(p, d, title, code, true) })
		}
		if ui.Button(c.Part("run"), i18n.Shared(lang, "workbench.run")).Icon(icons.Play).Disabled(disabled).Clicked() {
			c.After(func() { a.submitSASTask(p, d, title, code, false) })
		}
	})
}

// The file panel only selects a path. SAS performs the transfer when the
// confirmed code is run, under the same trust check as an editor selection.
func (a *App) sasTaskFile(p *project, d *sasTaskDraft) {
	if d.browsing {
		return
	}
	d.browsing = true
	save := d.spec.Mode == "export"
	title := i18n.Shared(a.language(), "desktop.sasTasks.browse")
	filters := []app.FileFilter{{Name: i18n.Shared(a.language(), "desktop.sasTasks.file"), Pattern: "*.csv"}}
	a.background(p, 0, func(ctx context.Context) func(*App) {
		var path string
		var err error
		if save {
			path, err = app.SaveFile(app.SaveFileOptions{Title: title, DefaultExtension: "csv", Filters: filters})
		} else {
			var paths []string
			paths, err = app.OpenFiles(app.OpenFileOptions{Title: title, Filters: filters})
			if len(paths) > 0 {
				path = paths[0]
			}
		}
		return func(a *App) {
			if p.science.sasTaskView.task != d {
				return
			}
			d.browsing = false
			if errors.Is(err, app.ErrCanceled) || errors.Is(err, context.Canceled) {
				return
			}
			if err != nil {
				a.operationFailed("sas_task_csv", documentLogError(err))
				a.notifyError(i18n.Shared(a.language(), "desktop.sasTasks.openFailed"))
			} else if path != "" {
				d.spec.File = path
			}
		}
	})
}
