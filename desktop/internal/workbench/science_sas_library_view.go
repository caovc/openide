package workbench

import (
	"strconv"
	"strings"

	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
	"github.com/1lck/Lithe-IDEA/desktop/internal/fileicons"
	"github.com/1lck/Lithe-IDEA/desktop/internal/i18n"
	"github.com/1lck/Lithe-IDEA/desktop/internal/icons"
	"github.com/1lck/Lithe-IDEA/desktop/internal/treelist"
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/ui"
)

func (a *App) drawSASLibraries(c ui.C, p *project) {
	s, lang := &p.science, a.language()
	v := &s.sasLibraryView
	a.scienceCatalogBar(c, p, &v.query, i18n.Shared(lang, "desktop.sasLibrary.search"), "objects", func() {
		if _, clicked := a.toolIconButton(c.Part("collapse"), i18n.Shared(lang, "desktop.sasLibrary.collapseAll"), icons.ChevronsDownUp, false, len(v.rows) < 2); clicked {
			v.expanded = make(map[string]bool)
			v.foldedMatches = make(map[string]bool)
			for _, row := range v.rows {
				if row.library != nil {
					v.foldedMatches[row.name] = true
				}
			}
			v.expandedTable, v.dirty = "", true
			v.choose(0)
		}
	})
	v.rebuild(s, i18n.Shared(lang, "desktop.sasLibrary.server"))
	if len(v.rows) == 0 {
		a.scienceListEmpty(c, s.busy, len(s.libraries)+len(s.objects), i18n.Shared(lang, "desktop.sasLibrary.empty"))
		return
	}
	if v.tree.Node == nil {
		v.tree.Node = func(i int) ui.TreeNode {
			r := v.rows[i]
			return ui.TreeNode{
				Depth: r.depth, Branch: r.branch, Expanded: r.expanded, Selected: i == v.index,
				Loading: s.busy && r.depth == 2 && v.expandedTable == r.path.table && !r.expanded,
			}
		}
		v.tree.Key = func(i int) int { return v.rows[i].key }
		v.tree.Label = func(i int) string { return v.rows[i].name }
		v.tree.RowHeight, v.tree.Indent = treelist.RowHeight, treelist.Indent
	}
	if focused := c.Canvas().Focused(); focused != v.focused {
		v.focused = focused
		if i, ok := treelist.FocusedRow(&v.tree, len(v.rows), focused); ok {
			v.choose(i)
		}
	}
	v.tree.SelectedColor = a.colors.Selection
	v.tree.Disclosure = &components.TreeDisclosure{
		Collapsed: fileicons.TreeChevron(false, a.colors.Dark),
		Expanded:  fileicons.TreeChevron(true, a.colors.Dark),
		Size:      16,
	}
	ui.Tree(c, &v.tree, len(v.rows), v.tree.Label, func(i int) {
		a.drawSASLibraryRow(c, v, i)
	}).Scrollbars().Label(v.server).Grow(1).FillWidth().MinHeight(0).PadY(treelist.PadY)
	if i, ok := v.tree.Toggled(); ok && i < len(v.rows) {
		c.After(func() { a.toggleSASLibrary(p, i) })
	}
	if i, ok := v.tree.Chosen(); ok && i < len(v.rows) {
		c.Canvas().RequestFocus(v.tree.RowID(i))
		info, clicked := c.Canvas().ClickInfo()
		c.After(func() {
			v.choose(i)
			row := v.rows[i]
			switch {
			case row.table == nil && (!clicked || info.Clicks < 2):
				a.toggleSASLibrary(p, i)
			case row.depth == 2 && (!clicked || info.Clicks >= 2):
				a.sendScience(p, scienceObjectAction(*row.table))
			}
		})
	}
	if v.index > 0 {
		a.drawSASLibraryProperties(c, p, v.rows[v.index])
	}
}

func (a *App) toggleSASLibrary(p *project, i int) {
	v := &p.science.sasLibraryView
	v.choose(i)
	row := v.rows[i]
	if v.toggle(row, p.science.busy) {
		a.sendScience(p, datasession.Request{Op: "schema", Name: row.path.table})
	}
}

func sasLibraryFieldType(lang i18n.Language, kind string) string {
	switch kind {
	case "numeric":
		return i18n.Shared(lang, "desktop.sasLibrary.number")
	case "character":
		return i18n.Shared(lang, "desktop.sasLibrary.character")
	}
	return kind
}

func (a *App) drawSASLibraryRow(c ui.C, v *sasLibraryView, i int) {
	row := v.rows[i]
	icon, tint, detail := icons.Server, a.colors.Accent, strconv.Itoa(row.size)
	switch {
	case row.field != nil:
		icon, tint = a.scienceColumnIcon(*row.field)
		detail = sasLibraryFieldType(a.language(), row.field.Type)
	case row.table != nil:
		icon = sasMemberIcon(row.table)
		detail = strconv.Itoa(row.table.Rows) + " × " + strconv.Itoa(row.table.Columns)
	case row.library != nil:
		icon, tint = icons.Folder, a.colors.Subtle
		if row.expanded && row.branch {
			icon = icons.FolderOpen
		}
		if row.library.Engine != "" {
			detail = row.library.Engine + "   " + detail
		}
	}
	// The tree reserves the disclosure slot for branches. Reserve the same
	// space for leaves and align metadata against one common trailing edge.
	var slot float32
	if !row.branch {
		slot = treeChevron
	}
	ui.Row(c).FillWidth().MinWidth(0).Shrink(1).Items(ui.Center).Gap(c.Theme().Metrics.GapItem).PadLeft(slot).PadRight(8).Children(func() {
		glyph := ui.Icon(c, icon).Size(treelist.Icon, treelist.Icon).Shrink(0).Color(tint)
		switch {
		case row.field != nil:
			glyph.OverflowTooltip(a.scienceColumnTooltip(*row.field))
		case row.table != nil && row.table.Type != "":
			glyph.OverflowTooltip(row.table.Type)
		case row.library != nil && row.library.Engine != "":
			glyph.OverflowTooltip(row.library.Engine)
		}
		ui.Text(c, row.name).Grow(1).Basis(0).MinWidth(42).Ellipsis().EllipsisTooltip(true).
			Color(treelist.Text(a.colors.Dark)).LabelFor(v.tree.RowID(i))
		small := a.theme.Metrics.FontSizeS
		ui.Text(c, detail).FontSize(small).Color(a.colors.Subtle).TextEnd().MinWidth(0).Shrink(1).Ellipsis().EllipsisTooltip(true)
		if row.field != nil {
			// SAS character storage lengths span one to five digits.
			ui.Text(c, strconv.Itoa(row.field.Length)).Mono().FontSize(small).Color(a.colors.Subtle).
				Width(c.Canvas().TextWidth("00000", small)).Shrink(0).TextEnd()
		}
	})
}

func (a *App) drawSASLibraryProperties(c ui.C, p *project, row sasLibraryRow) {
	s, lang := &p.science, a.language()
	v := &s.sasLibraryView
	title, details := row.path.library, ""
	switch {
	case row.field != nil:
		field := row.field
		format := field.Format
		if format == "" {
			format = "—"
		}
		title = row.path.table + "." + field.Name
		if field.Label != "" {
			title += " · " + field.Label
		}
		details = i18n.SharedFormat(lang, "desktop.sasLibrary.properties", map[string]string{
			"type": sasLibraryFieldType(lang, field.Type), "length": strconv.Itoa(field.Length), "format": format,
		})
	case row.table != nil:
		title = row.path.table
		details = i18n.SharedFormat(lang, "desktop.sasLibrary.shape", map[string]string{
			"rows": strconv.Itoa(row.table.Rows), "columns": strconv.Itoa(row.table.Columns),
		})
		if row.table.Type != "" {
			details = row.table.Type + " · " + details
		}
		if label := strings.TrimSpace(row.table.Summary); label != "" {
			details += " · " + label
		}
	case row.library != nil:
		if row.library.Engine != "" {
			title += " · " + row.library.Engine
		}
		details = row.library.Path
	}
	ui.Divider(c)
	ui.Row(c.Part("properties")).FillWidth().Height(logToolbarHeight).Shrink(0).Items(ui.Center).Gap(4).PadX(8).Children(func() {
		ui.Text(c, gridWhitespace.Replace(title)).Bold().Grow(1).Basis(0).MinWidth(0).Ellipsis().EllipsisTooltip(true)
		if row.table == nil {
			return
		}
		if row.field == nil {
			if _, clicked := a.toolIconButton(c.Part("fields"), i18n.Shared(lang, "desktop.sasLibrary.fields"), icons.ListTree, row.expanded, s.busy); clicked {
				c.After(func() { a.toggleSASLibrary(p, v.index) })
			}
		}
		if _, clicked := a.toolIconButton(c.Part("open"), i18n.Shared(lang, "desktop.science.panels.viewTable"), icons.Eye, false, s.busy); clicked {
			c.After(func() { a.sendScience(p, scienceObjectAction(*row.table)) })
		}
		if _, clicked := a.toolIconButton(c.Part("query"), i18n.Shared(lang, "desktop.sasLibrary.query"), icons.ListFilter, false, s.busy); clicked {
			c.After(func() { a.openSASTask(p, row.path.table, "query") })
		}
		if _, clicked := a.toolIconButton(c.Part("summary"), i18n.Shared(lang, "desktop.sasLibrary.summary"), icons.Sigma, false, s.busy); clicked {
			c.After(func() { a.openSASTask(p, row.path.table, "summary") })
		}
	})
	if details != "" {
		ui.Text(c, gridWhitespace.Replace(details)).FillWidth().PadX(8).PadY(4).Shrink(0).Color(a.colors.Subtle).Ellipsis().EllipsisTooltip(true)
	}
}
