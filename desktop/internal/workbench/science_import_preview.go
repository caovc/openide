package workbench

import (
	"strconv"
	"strings"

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
	hasColumns := len(d.columns) > 0 && len(d.classes) == len(d.columns) && len(d.projection.checked) == len(d.columns)
	compact := height < 510
	submit := false
	formHeight := float32(196)
	if excel {
		formHeight = 164
	}
	ui.Scroll(c.Part("form")).FillWidth().Height(min(formHeight, max(68, height-355))).Shrink(0).Gap(7).PadX(2).Scrollbars().Children(func() {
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
				skip, valid := d.skipCount()
				field := ui.TextField(c.Part("range"), &d.cellRange, cellRange, i18n.Shared(lang, "desktop.science.import.rangeHint")).Grow(1).MinWidth(0).Disabled(busy || !valid || skip > 0)
				submit = field.Submitted() || submit
			})
		} else {
			delimiter, encoding := i18n.Shared(lang, "desktop.science.import.delimiter"), i18n.Shared(lang, "desktop.science.import.encoding")
			option(c.Part("delimiter-row"), delimiter, func() {
				ui.Select(c.Part("delimiter"), &d.delimiter, []string{"auto", ",", "\t", ";", "|"}, func(value string) string {
					switch value {
					case "auto":
						return i18n.Shared(lang, "desktop.science.import.detect")
					case "\t":
						return i18n.Shared(lang, "desktop.science.import.tab")
					case ";":
						return i18n.Shared(lang, "desktop.science.import.semicolon")
					case "|":
						return i18n.Shared(lang, "desktop.science.import.pipe")
					}
					return i18n.Shared(lang, "desktop.science.import.comma")
				}).Label(delimiter).Grow(1).MinWidth(0).Disabled(busy)
				a.scienceImportHelp(c.Part("delimiter-help"), i18n.Shared(lang, "desktop.science.import.detectHint"))
			})
			decimal := i18n.Shared(lang, "desktop.science.import.decimal")
			option(c.Part("decimal-row"), decimal, func() {
				ui.Select(c.Part("decimal"), &d.decimal, []string{".", ","}, func(value string) string {
					if value == "," {
						return i18n.Shared(lang, "desktop.science.import.comma")
					}
					return i18n.Shared(lang, "desktop.science.import.period")
				}).Label(decimal).Grow(1).MinWidth(0).Disabled(busy)
			})
			option(c.Part("encoding-row"), encoding, func() {
				field := ui.TextField(c.Part("encoding"), &d.encoding, encoding, encoding).Grow(1).MinWidth(0).Disabled(busy)
				submit = field.Submitted() || submit
			})
		}
		skip := i18n.Shared(lang, "desktop.science.import.skip")
		option(c.Part("skip-row"), skip, func() {
			field := ui.TextField(c.Part("skip"), &d.skipRows, skip, "0").Grow(1).MinWidth(0).Disabled(busy || excel && d.cellRange != "")
			submit = field.Submitted() || submit
			a.scienceImportHelp(c.Part("skip-help"), i18n.Shared(lang, "desktop.science.import.skipHint"))
		})
		markers := i18n.Shared(lang, "desktop.science.import.markers")
		option(c.Part("markers-row"), markers, func() {
			field := ui.TextField(c.Part("markers"), &d.markers, markers, "").Grow(1).MinWidth(0).Disabled(busy)
			submit = field.Submitted() || submit
			a.scienceImportHelp(c.Part("markers-help"), i18n.Shared(lang, "desktop.science.import.markersHint"))
		})
		ui.Checkbox(c.Part("header"), &d.header, i18n.Shared(lang, "desktop.science.import.header")).FillWidth().Shrink(0).Disabled(busy)
		// On short windows keep the column rows visible and move the
		// search and bulk actions into the scrollable options.
		if compact && hasColumns {
			a.scienceImportColumnFilter(c, d, busy)
		}
	})
	ui.Divider(c)
	label := i18n.Shared(lang, "desktop.science.import.types")
	ui.Row(c.Part("types-heading")).FillWidth().Shrink(0).Items(ui.Center).Height(shellHideSize).Gap(5).Children(func() {
		ui.Text(c, label).Bold().MinWidth(0).Ellipsis().EllipsisTooltip(true)
		a.scienceImportHelp(c.Part("types-help"), i18n.Shared(lang, "desktop.science.import.typesHint"))
		ui.Spacer(c)
		if _, clicked := a.toolIconButton(c.Part("reset"), i18n.Shared(lang, "desktop.science.import.reset"), icons.RotateCcw, false, busy || !d.explicit); clicked {
			a.performed("science.import.infer", surfaceButton)
			for i := range d.classes {
				d.classes[i] = "auto"
			}
			d.explicit = false
			d.typeRevision++
			submit = !d.emptySelection()
		}
	})
	if hasColumns {
		if !compact {
			a.scienceImportColumnFilter(c, d, busy)
		}
		allowed := []string{"auto", "character", "integer", "numeric", "logical"}
		if excel {
			allowed = []string{"auto", "text", "numeric", "logical", "date"}
		}
		shown := d.projection.shown
		d.fields.Label = func(i int) string { return d.columns[shown[i]].Name }
		ui.List(c.Part("fields"), &d.fields, len(shown), func(row ui.ListRow) {
			i := shown[row.Index]
			if i < 0 || i >= len(d.classes) {
				return
			}
			name := d.columns[i].Name
			if name == "" {
				name = i18n.SharedFormat(lang, "desktop.scienceGrid.unnamed", map[string]string{"index": strconv.Itoa(i + 1)})
			}
			row.Element.FillWidth().Height(36).Items(ui.Center).PadX(3).Gap(6).Children(func() {
				checked := d.projection.checked[i]
				include := i18n.SharedFormat(lang, "desktop.science.import.field", map[string]string{"name": name, "index": strconv.Itoa(i + 1)})
				if ui.Checkbox(row.C.Part("include"), &checked, "").Label(include).Disabled(busy).Changed() {
					a.performed("science.import.column", surfaceButton)
					d.checkColumn(i, checked)
				}
				ui.Text(row.C, strconv.Itoa(i+1)).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).Shrink(0)
				ui.Text(row.C, name).Mono().MinWidth(0).Grow(1).Ellipsis().EllipsisTooltip(true)
				kind := d.classes[i]
				auto := i18n.Shared(lang, "desktop.science.session.automatic")
				if kind == "auto" && d.ready() {
					auto = i18n.SharedFormat(lang, "desktop.science.import.autoType", map[string]string{"type": d.inferredType(i)})
				}
				picker := ui.Select(row.C.Part("type"), &kind, allowed, func(t string) string {
					if t == "auto" {
						return auto
					}
					return t
				}).Label(name).Width(148).Disabled(busy || !checked)
				if picker.Changed() && kind != d.classes[i] {
					a.performed("science.import.type", surfaceButton)
					d.setType(i, kind)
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
	count := len(d.projection.shown)
	if i <= d.expanded+count {
		return d.expanded, d.projection.shown[i-d.expanded-1]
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
		ui.Spacer(c)
		status := i18n.Shared(lang, "desktop.science.import.disconnected")
		if d.db != nil {
			status = i18n.Shared(lang, "desktop.science.import.readOnly")
		}
		ui.Text(c, status).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).Shrink(0)
	})
	if d.db == nil {
		ui.Paragraph(c, hint, 6).FillWidth().Color(a.colors.Subtle)
		return
	}
	if len(d.db.Tables) > 0 {
		a.scienceImportColumnFilter(c, d, busy)
	}
	tables := d.db.Tables
	count := len(tables)
	if d.expanded >= 0 {
		count += len(d.projection.shown)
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
	changed := -1
	ui.Tree(c.Part("tables"), tree, count, tree.Label, func(i int) {
		t, col := d.catalogRow(i)
		ui.Row(c).FillWidth().MinWidth(0).Items(ui.Center).Gap(6).Children(func() {
			if col >= 0 {
				checked := d.projection.checked[col]
				include := i18n.SharedFormat(lang, "desktop.science.import.include", map[string]string{"name": tree.Label(i)})
				if ui.Checkbox(c.Part("include"), &checked, "").Label(include).Disabled(busy).Changed() {
					changed = col
				}
			}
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
	if changed >= 0 {
		a.performed("science.import.column", surfaceButton)
		d.checkColumn(changed, !d.projection.checked[changed])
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
	if col >= 0 {
		a.performed("science.import.column", surfaceButton)
		d.checkColumn(col, !d.projection.checked[col])
	} else {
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
				d.chooseTable(t)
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
			if d.emptySelection() {
				hint = i18n.Shared(lang, "desktop.science.import.chooseColumns")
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
	if d.db == nil {
		ui.Text(c, title).Bold().Shrink(0)
	} else {
		ui.Row(c.Part("language")).FillWidth().Items(ui.Center).Shrink(0).Gap(4).Children(func() {
			for _, sql := range []bool{false, true} {
				label := title
				if sql {
					label = i18n.Shared(lang, "desktop.science.import.sql")
				}
				button := ui.Button(c.Key(label), label).Small().Ghost()
				if d.showSQL == sql {
					button = button.Background(a.colors.Selection).Color(a.colors.Text)
				}
				if button.Clicked() && d.showSQL != sql {
					a.performed("science.import.language", surfaceButton)
					d.showSQL = sql
				}
			}
			ui.Spacer(c)
			a.scienceImportHelp(c.Part("query-help"), i18n.Shared(lang, "desktop.science.import.queryHelp"))
		})
	}
	ui.Column(c.Part("code")).FillWidth().Grow(3).Basis(0).MinHeight(0).Shrink(1).Clip().Background(a.colors.Editor).Children(func() {
		if d.showSQL && d.db != nil {
			a.scienceOutput(c, p, &d.sql, d.preview.SQL, "", i18n.Shared(lang, "desktop.science.import.sqlOutput"), "")
		} else {
			a.scienceOutput(c, p, &d.code, d.preview.Code, "", title, "")
		}
	})
}

func (a *App) scienceImportColumnFilter(c ui.C, d *scienceImportDraft, busy bool) {
	v, lang := &d.projection, a.language()
	search := i18n.Shared(lang, "desktop.science.import.searchColumns")
	query := v.query
	field := ui.TextField(c.Part("find-columns"), &query, search, search).Icon(icons.Search).Disabled(busy).FillWidth().Shrink(0)
	if query != "" && field.Action(icons.X, i18n.Shared(lang, "ui.clear")).ActionClicked() && !busy {
		query = ""
	}
	if query != v.query && !busy {
		d.filterColumns(query)
	}
	ui.Row(c.Part("selection")).FillWidth().Shrink(0).Items(ui.Center).Gap(4).Children(func() {
		count := i18n.SharedFormat(lang, "desktop.science.import.selectedColumns", map[string]string{
			"selected": strconv.Itoa(v.count), "total": strconv.Itoa(len(v.checked)),
		})
		ui.Text(c, count).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).MinWidth(0).Grow(1).Ellipsis().EllipsisTooltip(true)
		all, none := i18n.Shared(lang, "menu.selectAll"), i18n.Shared(lang, "ui.clear")
		if strings.TrimSpace(query) != "" {
			all, none = i18n.Shared(lang, "desktop.science.import.pickMatches"), i18n.Shared(lang, "desktop.science.import.unpickMatches")
		}
		selected := v.visibleChecks()
		if ui.Button(c.Part("pick-all"), all).Small().Ghost().Disabled(busy || selected == len(v.shown)).Clicked() {
			a.performed("science.import.select", surfaceButton)
			d.checkShown(true)
		}
		if ui.Button(c.Part("pick-none"), none).Small().Ghost().Disabled(busy || selected == 0).Clicked() {
			a.performed("science.import.clear", surfaceButton)
			d.checkShown(false)
		}
	})
	if len(v.shown) == 0 && query != "" {
		ui.Text(c, i18n.Shared(lang, "native.noMatches")).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).Shrink(0).Ellipsis()
	}
}
