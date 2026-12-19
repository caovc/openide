package workbench

import (
	"strconv"

	"github.com/caovc/openide/desktop/internal/fileicons"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/desktop/internal/treelist"
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/ui"
)

func (a *App) scienceImportHelp(c ui.C, hint string) {
	ui.Button(c, i18n.Shared(a.language(), "native.moreInformation")).Icon(icons.Info).IconOnly().Ghost().Size(18, 18).Tooltip(hint)
}

func (a *App) scienceImportOptions(c ui.C, d *scienceImportDraft, busy bool, height float32) bool {
	lang := a.language()
	excel := scienceImportSource(d.path) == importExcel
	submit := false
	ui.Scroll(c.Part("form")).FillWidth().Height(min(162, max(82, height-310))).Shrink(0).Gap(7).PadX(2).Scrollbars().Children(func() {
		option := func(k ui.C, label string, control func()) {
			ui.Row(k).FillWidth().Items(ui.Center).Gap(6).Shrink(0).Children(func() {
				ui.Text(k, label).Width(100).Ellipsis().EllipsisTooltip(true)
				control()
			})
		}
		if excel {
			sheet, cellRange := i18n.Shared(lang, "desktop.science.import.sheet"), i18n.Shared(lang, "desktop.science.import.range")
			option(c.Part("sheet-row"), sheet, func() {
				if len(d.sheets) > 0 {
					ui.Select(c.Part("sheet"), &d.sheet, d.sheets, func(s string) string { return s }).Label(sheet).Hint(d.sheet).Grow(1).MinWidth(0).Disabled(busy)
				} else {
					field := ui.TextField(c.Part("sheet"), &d.sheet, sheet, i18n.Shared(lang, "desktop.science.import.sheetHint")).Grow(1).MinWidth(0).Disabled(busy)
					submit = field.Submitted() || submit
				}
			})
			option(c.Part("range-row"), cellRange, func() {
				field := ui.TextField(c.Part("range"), &d.cellRange, cellRange, i18n.Shared(lang, "desktop.science.import.rangeHint")).Grow(1).MinWidth(0).Disabled(busy)
				submit = field.Submitted() || submit
			})
		} else {
			delimiter, encoding := i18n.Shared(lang, "desktop.science.import.delimiter"), i18n.Shared(lang, "desktop.science.import.encoding")
			option(c.Part("delimiter-row"), delimiter, func() {
				ui.Select(c.Part("delimiter"), &d.delimiter, []string{",", "\t", ";", "|"}, func(value string) string {
					switch value {
					case "\t":
						return i18n.Shared(lang, "desktop.science.import.tab")
					case ";":
						return i18n.Shared(lang, "desktop.science.import.semicolon")
					case "|":
						return i18n.Shared(lang, "desktop.science.import.pipe")
					}
					return i18n.Shared(lang, "desktop.science.import.comma")
				}).Label(delimiter).Grow(1).MinWidth(0).Disabled(busy)
			})
			option(c.Part("encoding-row"), encoding, func() {
				field := ui.TextField(c.Part("encoding"), &d.encoding, encoding, encoding).Grow(1).MinWidth(0).Disabled(busy)
				submit = field.Submitted() || submit
			})
		}
		markers := i18n.Shared(lang, "desktop.science.import.markers")
		option(c.Part("markers-row"), markers, func() {
			field := ui.TextField(c.Part("markers"), &d.markers, markers, "").Grow(1).MinWidth(0).Disabled(busy)
			submit = field.Submitted() || submit
			a.scienceImportHelp(c.Part("markers-help"), i18n.Shared(lang, "desktop.science.import.markersHint"))
		})
		ui.Checkbox(c.Part("header"), &d.header, i18n.Shared(lang, "desktop.science.import.header")).FillWidth().Shrink(0).Disabled(busy)
	})
	ui.Divider(c)
	label := i18n.Shared(lang, "desktop.science.import.types")
	ui.Row(c.Part("types-heading")).FillWidth().Shrink(0).Items(ui.Center).Height(shellHideSize).Gap(5).Children(func() {
		ui.Text(c, label).Bold().MinWidth(0).Ellipsis().EllipsisTooltip(true)
		a.scienceImportHelp(c.Part("types-help"), i18n.Shared(lang, "desktop.science.import.typesHint"))
		ui.Spacer(c)
		if _, clicked := a.toolIconButton(c.Part("reset"), i18n.Shared(lang, "desktop.science.import.reset"), icons.RotateCcw, false, busy || !d.explicit); clicked {
			a.performed("science.import.infer", surfaceButton)
			d.clearColumns()
			d.typeRevision++
			submit = true
		}
	})
	if len(d.columns) > 0 && len(d.classes) == len(d.columns) {
		allowed := []string{"character", "integer", "numeric", "logical"}
		if excel {
			allowed = []string{"text", "numeric", "logical", "date"}
		}
		d.fields.Label = func(i int) string { return d.columns[i].Name }
		ui.List(c.Part("fields"), &d.fields, len(d.columns), func(row ui.ListRow) {
			i := row.Index
			if i < 0 || i >= len(d.classes) {
				return
			}
			name := d.columns[i].Name
			if name == "" {
				name = i18n.SharedFormat(lang, "desktop.scienceGrid.unnamed", map[string]string{"index": strconv.Itoa(i + 1)})
			}
			row.Element.FillWidth().Height(36).Items(ui.Center).PadX(3).Gap(6).Children(func() {
				ui.Text(row.C, name).Mono().MinWidth(0).Grow(1).Ellipsis().EllipsisTooltip(true)
				kind := d.classes[i]
				picker := ui.Select(row.C.Part("type"), &kind, allowed, func(t string) string { return t }).Label(name).Width(122).Disabled(busy)
				if picker.Changed() && kind != d.classes[i] {
					d.classes[i] = kind
					d.explicit = true
					d.typeRevision++
				}
			})
		}).Scrollbars().Label(label).FillWidth().Grow(1).MinHeight(0)
	}
	return submit
}

// Only the selected branch is expanded. Map a visible row directly to its
// table and optional field without rebuilding a flattened catalog each frame.
func (d *scienceImportDraft) catalogRow(i int) (table, column int) {
	if d.expanded < 0 || i <= d.expanded {
		return i, -1
	}
	count := len(d.db.Tables[d.expanded].Columns)
	if i <= d.expanded+count {
		return d.expanded, i - d.expanded - 1
	}
	return i - count, -1
}

func (a *App) scienceImportCatalog(c ui.C, p *project, d *scienceImportDraft, busy bool) {
	lang := a.language()
	label, hint := i18n.Shared(lang, "desktop.science.import.tables"), i18n.Shared(lang, "desktop.science.import.connectionHint")
	ui.Row(c.Part("heading")).FillWidth().Height(shellHideSize).Shrink(0).Items(ui.Center).Gap(6).Children(func() {
		ui.Icon(c, icons.Database).Size(objectIconSize, objectIconSize).Color(a.colors.Subtle)
		ui.Text(c, label).Bold().MinWidth(0).Ellipsis().EllipsisTooltip(true)
		a.scienceImportHelp(c.Part("help"), hint)
	})
	if d.db == nil {
		ui.Paragraph(c, hint, 6).FillWidth().Color(a.colors.Subtle)
		return
	}
	tables := d.db.Tables
	count := len(tables)
	if d.expanded >= 0 {
		count += len(tables[d.expanded].Columns)
	}
	tree := &d.catalog
	tree.RowHeight, tree.Indent, tree.SelectedColor = treelist.RowHeight+4, objectIndent, a.colors.Selection
	tree.Disclosure = &components.TreeDisclosure{Collapsed: fileicons.TreeChevron(false, a.colors.Dark), Expanded: fileicons.TreeChevron(true, a.colors.Dark), Size: treelist.Icon}
	tree.Key = func(i int) int { t, col := d.catalogRow(i); return t*257 + col + 1 }
	tree.Label = func(i int) string {
		t, col := d.catalogRow(i)
		if col < 0 {
			return tables[t].Name
		}
		return tables[t].Columns[col].Name
	}
	tree.Node = func(i int) ui.TreeNode {
		t, col := d.catalogRow(i)
		if col >= 0 {
			return ui.TreeNode{Depth: 1}
		}
		return ui.TreeNode{Branch: len(tables[t].Columns) > 0, Expanded: t == d.expanded, Selected: tables[t].Name == d.table}
	}
	ui.Tree(c.Part("tables"), tree, count, tree.Label, func(i int) {
		t, col := d.catalogRow(i)
		ui.Row(c).FillWidth().MinWidth(0).Items(ui.Center).Gap(6).Children(func() {
			name := ui.Text(c, tree.Label(i)).LabelFor(tree.RowID(i)).MinWidth(0).Grow(1).Ellipsis().EllipsisTooltip(true)
			if col < 0 {
				name.Bold()
			} else {
				ui.Text(c, tables[t].Columns[col].Type).Mono().Color(a.colors.Subtle).Shrink(0)
			}
		})
	}).Scrollbars().Label(label).FillWidth().Grow(1).MinHeight(0).PadY(treelist.PadY)
	if busy {
		return
	}
	i, toggled := tree.Toggled()
	chosen, ok := tree.Chosen()
	if !toggled {
		if !ok {
			return
		}
		i = chosen
	}
	t, col := d.catalogRow(i)
	c.Canvas().RequestFocus(tree.RowID(i))
	if col < 0 {
		db := d.db
		c.After(func() {
			if !a.canSendScienceImport(p, d) || d.db != db {
				return
			}
			if toggled && t == d.expanded {
				d.expanded = -1
			} else {
				d.expanded = t
			}
			if d.table != tables[t].Name {
				a.performed("science.import.table", surfaceButton)
				d.table = tables[t].Name
				a.previewScienceImport(p, d)
			}
		})
	}
}

func (a *App) scienceImportSample(c ui.C, p *project, d *scienceImportDraft) {
	lang := a.language()
	label := i18n.Shared(lang, "desktop.science.import.preview")
	ui.Row(c.Part("heading")).FillWidth().Height(shellHideSize).Shrink(0).Items(ui.Center).Gap(8).Children(func() {
		ui.Text(c, label).Bold().Shrink(0)
		if d.browsing || d.pending != "" {
			ui.Spinner(c)
		}
		if sample := d.preview; sample != nil && d.sent == d.scienceImportSettings {
			summary := i18n.SharedFormat(lang, "desktop.science.import.sample", map[string]string{"rows": strconv.Itoa(sample.Sampled), "columns": strconv.Itoa(len(sample.Columns))})
			if sample.Truncated {
				summary = i18n.SharedFormat(lang, "desktop.science.import.truncated", map[string]string{"rows": strconv.Itoa(sample.Sampled), "columns": strconv.Itoa(len(sample.Columns))})
			}
			ui.Text(c, summary).Color(a.colors.Subtle).MinWidth(0).Ellipsis().EllipsisTooltip(true)
		}
	})
	if d.preview == nil || d.sent != d.scienceImportSettings {
		ui.Column(c.Part("placeholder")).FillWidth().Grow(1).MinHeight(0).Center().Background(a.colors.Editor).PadX(shellContentPad).Children(func() {
			hint := i18n.Shared(lang, "desktop.science.import.stale")
			if d.path == "" {
				hint = i18n.Shared(lang, "desktop.science.import.fileHint")
			}
			if d.pending != "" {
				hint = i18n.Shared(lang, "native.loading")
			}
			ui.Paragraph(c, hint, 4).FillWidth().TextCenter().Color(a.colors.Subtle)
		})
		return
	}
	if d.notice != "" {
		ui.Text(c, d.notice).FillWidth().Shrink(0).Ellipsis().EllipsisTooltip(true)
	}
	g := &d.grid
	// The sample has plain headings without the viewer's sort and filter
	// controls. Measure a few cells once so short fields can fit side by side.
	if !g.measured {
		font := c.Theme().Metrics.FontSizeM
		for column := 1; column < len(g.columns); column++ {
			width := c.Canvas().TextWidth(g.titles[column], font)
			for row := 0; row < min(g.Len(), 8) && width < 220; row++ {
				width = max(width, c.Canvas().TextWidth(g.Cell(row, column), font))
			}
			g.columns[column].Width = min(240, max(94, width+22))
		}
		g.measured = true
	}
	ui.Column(c.Part("sample-frame")).FillWidth().MinWidth(0).Grow(5).Basis(0).MinHeight(0).Shrink(1).Clip().Children(func() {
		ui.Table(c.Part("sample"), &g.state, ui.TableSpec{
			Source: g, Columns: g.columns, FrozenColumns: 1, RowHeight: treelist.RowHeight + 4,
			Scrollbar: ui.ID(c.Part("rows")), HorizontalScrollbar: ui.ID(c.Part("columns")),
			ScrollbarLabel:           i18n.Shared(lang, "desktop.scienceGrid.rowsBar"),
			HorizontalScrollbarLabel: i18n.Shared(lang, "desktop.scienceGrid.columnsBar"),
		}).Label(label).Fill().MinWidth(0).MinHeight(0).EllipsisTooltip(true)
	})
	title := i18n.Shared(lang, "desktop.science.import.code")
	ui.Text(c, title).Bold().Shrink(0)
	ui.Column(c.Part("code")).FillWidth().Grow(3).Basis(0).MinHeight(0).Shrink(1).Clip().Background(a.colors.Editor).Children(func() {
		a.scienceOutput(c, p, &d.code, d.preview.Code, "", title, "")
	})
}
