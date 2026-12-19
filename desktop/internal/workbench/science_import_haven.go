package workbench

import (
	"path/filepath"
	"strings"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

// haven supplies a schema. Changing it like a delimited file would discard
// formats, variable labels and special missing values.
func (a *App) scienceHavenOptions(c ui.C, p *project, d *scienceImportDraft, busy bool) bool {
	lang := a.language()
	ext := strings.ToLower(filepath.Ext(d.path))
	format := "SAS"
	switch ext {
	case ".xpt":
		format = "SAS XPT"
	case ".sav", ".zsav":
		format = "SPSS"
	case ".dta":
		format = "Stata"
	}
	ui.Row(c.Part("format")).FillWidth().Items(ui.Center).Shrink(0).Height(shellHideSize).Gap(6).Children(func() {
		ui.Text(c, i18n.SharedFormat(lang, "desktop.science.haven.title", map[string]string{"format": format})).Bold().MinWidth(0).Ellipsis()
		if ext != ".xpt" {
			a.scienceImportHelp(c.Part("help"), i18n.Shared(lang, "desktop.science.haven.hint"))
		}
	})
	submit := false
	if ext == ".xpt" {
		hint := i18n.Shared(lang, "desktop.science.haven.xpt")
		ui.Paragraph(c, hint, 2).FillWidth().Shrink(0).Color(a.colors.Subtle).OverflowTooltip(hint)
	} else {
		label := i18n.Shared(lang, "desktop.science.import.encoding")
		ui.Row(c.Part("encoding-row")).FillWidth().Shrink(0).Items(ui.Center).Gap(8).Children(func() {
			ui.Text(c, label).Shrink(0)
			field := ui.TextField(c.Part("encoding"), &d.encoding, label, i18n.Shared(lang, "desktop.science.session.automatic")).
				Grow(1).MinWidth(0).Disabled(busy)
			submit = field.Submitted()
		})
	}
	if ext == ".sas7bdat" {
		submit = a.scienceSASCatalog(c, p, d, busy) || submit
	}
	ui.Divider(c)
	title := i18n.Shared(lang, "desktop.science.haven.variables")
	ui.Text(c, title).FillWidth().Shrink(0).Bold().Ellipsis().EllipsisTooltip(true)
	d.fields.Label = func(i int) string { return d.columns[i].Name }
	ui.List(c.Part("variables"), &d.fields, len(d.columns), func(row ui.ListRow) {
		col := d.columns[row.Index]
		detail := col.Label
		if col.Format != "" {
			if detail != "" {
				detail += " · "
			}
			detail += col.Format
		}
		box := row.Element.Column().FillWidth().PadX(4).Gap(2).Justify(ui.Center)
		if detail == "" {
			box.Height(30)
		} else {
			box.Height(46)
		}
		box.Children(func() {
			ui.Row(row.C.Part("name")).FillWidth().Items(ui.Center).Gap(5).Children(func() {
				ui.Text(row.C, col.Name).Mono().MinWidth(0).Grow(1).Ellipsis().EllipsisTooltip(true)
				ui.Text(row.C, col.Type).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).Shrink(0)
			})
			if detail != "" {
				ui.Text(row.C, detail).FillWidth().FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).Ellipsis().EllipsisTooltip(true)
			}
		})
	}).Label(title).Scrollbars().FillWidth().Grow(1).MinHeight(0)
	return submit
}

func (d *scienceImportDraft) acceptsSASCatalog(path string) bool {
	return strings.EqualFold(filepath.Ext(d.path), ".sas7bdat") &&
		scienceImportLocal(path) && strings.EqualFold(filepath.Ext(path), ".sas7bcat")
}

func (a *App) scienceSASCatalog(c ui.C, p *project, d *scienceImportDraft, busy bool) bool {
	lang := a.language()
	submit := false
	ui.Row(c.Part("catalog-row")).FillWidth().Shrink(0).Items(ui.Center).Gap(5).Children(func() {
		ui.Text(c, i18n.Shared(lang, "desktop.science.sasCatalog.title")).Shrink(0)
		if d.catalogFile == "" {
			ui.Text(c, i18n.Shared(lang, "desktop.science.sasCatalog.optional")).Color(a.colors.Subtle).Grow(1).MinWidth(0).Ellipsis()
			a.scienceImportHelp(c.Part("catalog-help"), i18n.Shared(lang, "desktop.science.sasCatalog.hint"))
		} else {
			ui.Text(c, d.catalogFile).Mono().Grow(1).MinWidth(0).Ellipsis().EllipsisTooltip(true)
		}
		if _, clicked := a.toolIconButton(c.Part("catalog-select"), i18n.Shared(lang, "desktop.science.sasCatalog.choose"), icons.FolderOpen, false, busy); clicked {
			a.performed("science.import.catalog.open", surfaceButton)
			c.After(func() { a.browseScienceImport(p, d, true) })
		}
		if d.catalogFile != "" {
			if _, clicked := a.toolIconButton(c.Part("catalog-clear"), i18n.Shared(lang, "desktop.science.sasCatalog.remove"), icons.X, false, busy); clicked {
				a.performed("science.import.catalog.clear", surfaceButton)
				d.catalogFile, d.catalogEncoding = "", ""
				submit = true
			}
		}
	})
	if d.catalogFile != "" {
		label := i18n.Shared(lang, "desktop.science.sasCatalog.encoding")
		ui.Row(c.Part("catalog-encoding-row")).FillWidth().Shrink(0).Items(ui.Center).Gap(8).Children(func() {
			ui.Text(c, label).Shrink(0)
			field := ui.TextField(c.Part("catalog-encoding"), &d.catalogEncoding, label, i18n.Shared(lang, "desktop.science.sasCatalog.inherit")).
				Grow(1).MinWidth(0).Disabled(busy)
			submit = field.Submitted() || submit
		})
	}
	return submit
}
