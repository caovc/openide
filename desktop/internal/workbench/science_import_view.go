package workbench

import (
	"context"
	"errors"
	"path/filepath"
	"strconv"
	"time"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

func (a *App) scienceImportButton(c ui.C, p *project) {
	label := i18n.Shared(a.language(), "desktop.science.import.title")
	if _, clicked := a.toolIconButton(c.Part("import-data"), label, icons.FileInput, false, !a.canOpenScienceImport(p)); clicked {
		a.performed("science.import.open", surfaceButton)
		c.After(func() { a.openScienceImport(p, "") })
	}
}

func (a *App) scienceImportTreeMenu(c ui.C, p *project, menu *ui.MenuItems, n *treeNode) {
	if n.dir || p.remote != nil || p.standalone || p.science.active() != &integrations.R || p.scienceProfile() != &integrations.R || scienceImportSource(n.path) == importUnsupported {
		return
	}
	if menu.Item(i18n.Shared(a.language(), "desktop.science.import.title")).Disabled(!a.canOpenScienceImport(p)).Clicked() {
		a.performed("science.import.open", surfaceContextMenu)
		c.After(func() {
			if p == a.project && p.tree.find(n.path) == n {
				a.openScienceImport(p, n.path)
			}
		})
	}
}

func (a *App) browseScienceImport(p *project, d *scienceImportDraft, catalog bool) {
	if !a.canSendScienceImport(p, d) || d.db != nil {
		return
	}
	d.browsing = true
	options := app.OpenFileOptions{
		Title:   i18n.Shared(a.language(), "desktop.science.import.picker"),
		Filters: []app.FileFilter{{Name: i18n.Shared(a.language(), "desktop.science.import.file"), Pattern: "*.csv;*.tsv;*.txt;*.psv;*.xls;*.xlsx;*.sqlite;*.sqlite3;*.db;*.sas7bdat;*.xpt;*.sav;*.zsav;*.dta"}},
	}
	if catalog {
		options.Title = i18n.Shared(a.language(), "desktop.science.sasCatalog.choose")
		options.Filters = []app.FileFilter{{Name: i18n.Shared(a.language(), "desktop.science.sasCatalog.title"), Pattern: "*.sas7bcat"}}
	}
	a.background(p, 0, func(ctx context.Context) func(*App) {
		paths, err := app.OpenFiles(options)
		return func(a *App) {
			if !a.currentScienceImport(p, d) {
				return
			}
			d.browsing = false
			// log-exempt: 用户取消：原生文件选择器关闭或项目已退出。
			if errors.Is(err, app.ErrCanceled) || errors.Is(err, context.Canceled) {
				return
			}
			if err != nil {
				a.operationFailed("science_import_browse", documentLogError(err))
				d.problem = i18n.Shared(a.language(), "desktop.science.import.unavailable")
				return
			}
			if len(paths) == 0 {
				return
			}
			relative, err := filepath.Rel(p.root, paths[0])
			path := filepath.ToSlash(relative)
			if catalog {
				if err != nil || !d.acceptsSASCatalog(path) {
					a.operationRejected("science_import_browse", "invalid_catalog")
					d.clearPreview()
					d.problem = i18n.Shared(a.language(), "desktop.science.sasCatalog.invalid")
					return
				}
				if d.catalogFile != path {
					d.catalogFile, d.catalogEncoding = path, ""
				}
				a.previewScienceImport(p, d)
				return
			}
			if err != nil || scienceImportSource(path) == importUnsupported {
				a.operationRejected("science_import_browse", "invalid_source")
				d.clearPreview()
				d.problem = i18n.Shared(a.language(), "desktop.science.import.invalid")
				return
			}
			d.path = path
			a.previewScienceImport(p, d)
		}
	})
}

func (a *App) scienceImportDialog(c ui.C, p *project) {
	d := p.science.imports
	if d == nil {
		return
	}
	if !a.currentScienceImport(p, d) {
		d.clearPreview()
		p.science.imports = nil
		return
	}
	lang := a.language()
	busy := !a.canSendScienceImport(p, d)
	height := min(626, max(350, c.Bounds().Height-2*titleBarHeight))
	submit := false
	ui.Modal(c.Part("science-import"), &d.open, i18n.Shared(lang, "desktop.science.import.title"), ui.ModalSpec{Width: 952, Height: height, NoClose: busy}, func() {
		ui.Column(c.Part("body")).Fill().MinHeight(0).Clip().Gap(9).Children(func() {
			ui.Row(c.Part("source")).FillWidth().Shrink(0).Items(ui.Center).Gap(8).Children(func() {
				label, hint := i18n.Shared(lang, "desktop.science.import.file"), i18n.Shared(lang, "desktop.science.import.fileHint")
				ui.Text(c, label).Width(91).Ellipsis().EllipsisTooltip(true)
				field := ui.TextField(c.Part("path"), &d.path, label, hint).Tooltip(hint).Grow(1).MinWidth(0).Disabled(busy || d.db != nil)
				submit = field.Submitted()
				if d.db != nil {
					if ui.Button(c.Part("disconnect"), i18n.Shared(lang, "desktop.science.import.disconnect")).Outline().Disabled(busy).Clicked() {
						a.performed("science.import.disconnect", surfaceButton)
						c.After(func() { a.closeScienceImport(p, d, false) })
					}
				} else if ui.Button(c.Part("browse"), i18n.Shared(lang, "desktop.science.preferences.browse")).Outline().Icon(icons.FolderOpen).Disabled(busy).Clicked() {
					a.performed("science.import.browse", surfaceButton)
					c.After(func() { a.browseScienceImport(p, d, false) })
				}
			})
			ui.Row(c.Part("destination")).FillWidth().Shrink(0).Items(ui.Center).Gap(8).Children(func() {
				label, limit := i18n.Shared(lang, "desktop.science.import.name"), i18n.Shared(lang, "desktop.science.import.limit")
				ui.Text(c, label).Width(91).Ellipsis().EllipsisTooltip(true)
				field := ui.TextField(c.Part("name"), &d.name, label, label).Grow(1).MinWidth(0).Disabled(busy)
				submit = field.Submitted() || submit
				ui.Text(c, limit).Shrink(0)
				ui.Select(c.Part("limit"), &d.limit, []int{5, 10, 20, 50, 100}, strconv.Itoa).Label(limit).Width(84).Disabled(busy)
			})
			ui.Divider(c)
			ui.Row(c.Part("main")).FillWidth().Grow(1).Basis(0).Shrink(1).MinHeight(0).Clip().Gap(12).Children(func() {
				ui.Column(c.Part("settings")).FillHeight().Width(288).MinWidth(188).Shrink(1).Gap(7).Children(func() {
					switch scienceImportSource(d.path) {
					case importSQLite:
						a.scienceImportCatalog(c, p, d, busy)
					case importHaven:
						submit = a.scienceHavenOptions(c, p, d, busy) || submit
					default:
						submit = a.scienceImportOptions(c, d, busy, height) || submit
					}
				})
				ui.Divider(c).FillHeight()
				ui.Column(c.Part("preview")).FillHeight().Grow(1).Basis(0).MinWidth(0).MinHeight(0).Clip().Gap(7).Children(func() {
					a.scienceImportSample(c, p, d)
				})
			})
			if d.problem != "" {
				ui.Paragraph(c, d.problem, 3).FillWidth().Shrink(0).Color(a.theme.Danger).OverflowTooltip(d.problem)
			}
		})
	}, func() {
		if ui.Button(c.Part("cancel"), i18n.Shared(lang, "ui.cancel")).Outline().Disabled(busy).Clicked() {
			d.open = false
		}
		ui.Spacer(c)
		label := i18n.Shared(lang, "desktop.science.import.copy")
		if d.db != nil && d.showSQL {
			label = i18n.Shared(lang, "desktop.science.import.copySQL")
		}
		copyButton := ui.Button(c.Part("copy"), label).Icon(icons.Copy).Ghost().Disabled(!d.ready() || busy)
		if c.Bounds().Width < 600 {
			copyButton = copyButton.IconOnly().Tooltip(label)
		}
		if copyButton.Clicked() {
			a.performed("science.import.copy", surfaceButton)
			c.After(func() {
				if a.canSendScienceImport(p, d) && d.ready() {
					a.copyMenuText(d.copyExpression())
				}
			})
		}
		if handle := p.science.interrupt; handle != nil && (d.pending == "importPreview" || d.pending == "connectionPreview") {
			if ui.Button(c.Part("stop"), i18n.Shared(lang, "desktop.science.import.stop")).Outline().Disabled(p.science.interrupting).Clicked() {
				c.After(func() {
					if a.currentScienceImport(p, d) && p.science.interrupt == handle {
						d.cancelling = true
						a.interruptScience(p, handle, surfaceButton)
					}
				})
			}
		} else {
			label := i18n.Shared(lang, "desktop.science.import.preview")
			if scienceImportSource(d.path) == importSQLite && d.db == nil {
				label = i18n.Shared(lang, "desktop.science.import.connect")
			}
			if ui.Button(c.Part("preview-action"), label).Outline().Disabled(busy || d.path == "" || d.emptySelection()).Clicked() {
				a.performed("science.import.preview", surfaceButton)
				submit = true
			}
		}
		if ui.Button(c.Part("commit"), i18n.Shared(lang, "desktop.science.import.commit")).Disabled(busy || !d.ready()).Clicked() {
			a.performed("science.import.submit", surfaceButton)
			c.After(func() { a.sendScienceImport(p, d, d.request(true)) })
		}
	})
	if !d.open {
		d.open = true
		if !busy {
			a.performed("science.import.close", surfaceButton)
			c.After(func() { a.closeScienceImport(p, d, true) })
		}
		return
	}
	if busy {
		return
	}
	// Typing a path never opens a connection. Choose a file or submit the
	// field first. Once loaded, coalesce edits to the options and name.
	now := c.Canvas().Now()
	oldPath := d.seen.path
	if d.edited() {
		d.previewAt = 0
		reading := d.db != nil && d.projection.count > 0 || (scienceImportSource(d.path) != importSQLite && d.sent.path == d.path)
		if d.path != "" && oldPath == d.path && reading && !d.emptySelection() {
			d.previewAt = now + 450*time.Millisecond
		}
	}
	if d.previewAt > 0 {
		if wait := d.previewAt - now; wait > 0 {
			c.Canvas().RequestFrameIn(wait)
		} else {
			submit = true
		}
	}
	if submit {
		// A timer repaint need not be an input pass. Canvas.AfterPaint
		// only runs on input, so enqueue this refresh on the UI thread.
		d.previewAt = 0
		expected, token := d.scienceImportSettings, d.token
		a.post(func(a *App) {
			if d.token == token && d.scienceImportSettings == expected {
				a.previewScienceImport(p, d)
			}
		})
	}
}
