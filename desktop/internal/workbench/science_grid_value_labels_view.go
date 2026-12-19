package workbench

import (
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

// Searching a code book is local and never changes the applied table query.
type gridValueBook struct {
	column  int
	focus   bool
	search  ui.Field
	query   string
	rows    ui.ListState
	matches []int
}

func (book *gridValueBook) filter(field *datasession.ValueLabels, character bool) {
	query := strings.ToLower(strings.TrimSpace(book.search.Text()))
	if book.matches != nil && book.query == query {
		return
	}
	book.query = query
	book.rows = ui.ListState{}
	book.matches = make([]int, 0, len(field.Entries))
	for i, entry := range field.Entries {
		if query == "" || strings.Contains(strings.ToLower(entry.Label), query) ||
			strings.Contains(strings.ToLower(gridLabelCode(entry.Code, entry.Missing, character)), query) {
			book.matches = append(book.matches, i)
		}
	}
}

func (g *scienceGrid) gridValueLabelMenu(menu *ui.MenuItems, column int) {
	if g.hasValueLabels(column) && menu.Item(i18n.Shared(g.language, "desktop.science.grid.valueLabels.toggle")).Chosen(g.showingValueLabels(column)).Clicked() {
		g.toggleValueLabels(column)
	}
}

// A user-missing annotation already explains the absent cell. Avoid a
// second generic missing-value message below the specific code.
func (a *App) gridValueLabelDetail(c ui.C, g *scienceGrid, row, column int) bool {
	if text, user := g.valueLabelText(row, column); text != "" {
		color := a.colors.Accent
		if user {
			color = a.colors.Warning
		}
		ui.Row(c).Hit(ui.ID(c.Part("value-code")), text).Tooltip(text).FillWidth().PadX(8).Height(24).Items(ui.Center).Gap(6).Shrink(0).Children(func() {
			ui.Icon(c, icons.BookOpen).Color(color).Size(15, 15).Shrink(0)
			ui.Text(c, gridText(text)).Grow(1).MinWidth(0).Shrink(1).Color(color).Ellipsis()
		})
		return user
	}
	return false
}

func (a *App) gridValueLabelRules(c ui.C, g *scienceGrid, field *datasession.ValueLabels, character bool) {
	lang := g.language
	rule := func(title, values string) {
		ui.Row(c).FillWidth().PadX(4).Gap(8).Items(ui.Center).Children(func() {
			ui.Text(c, title).Color(a.colors.Subtle).Shrink(0)
			ui.Text(c, values).Grow(1).MinWidth(0).Shrink(1).TextEnd().Ellipsis().EllipsisTooltip(true)
		})
	}
	if len(field.MissingValues) > 0 {
		codes := make([]string, len(field.MissingValues))
		for i, code := range field.MissingValues {
			codes[i] = gridLabelCode(code, false, character)
		}
		rule(i18n.Shared(lang, "desktop.science.grid.valueLabels.missingValues"), strings.Join(codes, ", "))
	}
	if len(field.MissingRange) == 2 {
		rule(i18n.Shared(lang, "desktop.science.grid.valueLabels.missingRange"), "["+strings.Join(field.MissingRange, ", ")+"]")
	}
	if field.Truncated {
		ui.Paragraph(c, i18n.Shared(lang, "desktop.science.grid.valueLabels.partial"), 0).FontSize(a.theme.Metrics.FontSizeS).FillWidth().Color(a.colors.Warning)
	}
}

func (a *App) gridValueLabelBook(c ui.C, g *scienceGrid, height float32) {
	o, lang := &g.overview, g.language
	book := o.book
	column := book.column
	field := g.valueLabelField(column)
	if field == nil {
		o.book, o.refocus = nil, true
		return
	}
	character := g.page.Columns[column-1].Storage == "character"
	title := i18n.Shared(lang, "desktop.science.grid.valueLabels.title")
	help := i18n.Shared(lang, "desktop.science.grid.valueLabels.help")
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		ui.Row(c.Part("book-heading")).FillWidth().PadX(3).Gap(5).Items(ui.Center).Children(func() {
			back, clicked := a.toolIconButton(c.Part("back"), i18n.Shared(lang, "desktop.science.grid.profile.back"), icons.ChevronLeft, false, false)
			if clicked {
				o.book, o.refocus = nil, true
			}
			if book.focus && len(field.Entries) == 0 {
				c.Canvas().RequestFocusOnce(back.N().ID)
				book.focus = false
			}
			ui.Text(c, title).Bold().Shrink(0)
			ui.Button(c.Part("book-help"), i18n.Shared(lang, "native.moreInformation")).Icon(icons.Info).IconOnly().Ghost().Size(18, 18).Shrink(0).Tooltip(help)
			ui.Text(c, "#"+strconv.Itoa(field.Column)+"  "+g.titles[column]).Grow(1).MinWidth(0).Shrink(1).TextEnd().Ellipsis().EllipsisTooltip(true).Color(a.colors.Subtle)
		})
		if o.book == nil {
			return
		}
		ui.Divider(c)
		ui.Scroll(c.Part("book-body")).Scrollbars().FillWidth().MaxHeight(max(90, height-116)).PadX(4).Gap(6).Children(func() {
			if g.hasValueLabels(column) {
				shown := g.showingValueLabels(column)
				if ui.Checkbox(c.Part("show-values"), &shown, i18n.Shared(lang, "desktop.science.grid.valueLabels.toggle")).Tooltip(help).Changed() {
					g.toggleValueLabels(column)
				}
			}
			a.gridValueLabelRules(c, g, field, character)
			if len(field.Entries) == 0 {
				if !field.Truncated {
					ui.Text(c, i18n.Shared(lang, "desktop.science.grid.valueLabels.noEntries")).FillWidth().Ellipsis().EllipsisTooltip(true).Color(a.colors.Subtle)
				}
				return
			}
			label := i18n.Shared(lang, "desktop.science.grid.valueLabels.find")
			searchID := ui.ID(c.Part("book-search"))
			search := ui.TextField(c, &book.search, label, label, ui.WithID(searchID)).FillWidth().Icon(icons.Search)
			if book.focus {
				c.Canvas().RequestFocusOnce(searchID)
				book.focus = false
			}
			if book.search.Text() != "" && search.Action(icons.X, i18n.Shared(lang, "ui.clear")).ActionClicked() {
				book.search.SetText("")
				c.Canvas().RequestFocusOnce(searchID)
			}
			book.filter(field, character)
			if len(book.matches) == 0 {
				ui.Text(c, i18n.Shared(lang, "native.noMatches")).Pad(6).Color(a.colors.Subtle)
				return
			}
			a.gridValueLabelList(c, g, book, field, character, height)
		})
	})
}

func (a *App) gridValueLabelList(c ui.C, g *scienceGrid, book *gridValueBook, field *datasession.ValueLabels, character bool, height float32) {
	lang := g.language
	cell := func(i int) (string, string) {
		entry := field.Entries[book.matches[i]]
		return gridLabelCode(entry.Code, entry.Missing, character), entry.Label
	}
	ui.Row(c).FillWidth().PadX(6).Gap(8).Items(ui.Center).Children(func() {
		ui.Text(c, i18n.Shared(lang, "desktop.science.grid.valueLabels.code")).WidthPercent(36).Color(a.colors.Subtle).FontSize(a.theme.Metrics.FontSizeS)
		ui.Text(c, i18n.Shared(lang, "desktop.science.grid.valueLabels.label")).Grow(1).Color(a.colors.Subtle).FontSize(a.theme.Metrics.FontSizeS)
		ui.Text(c, strconv.Itoa(len(book.matches))+" / "+strconv.Itoa(len(field.Entries))).Color(a.colors.Subtle).FontSize(a.theme.Metrics.FontSizeS)
	})
	book.rows.Label = func(i int) string {
		if i < 0 || i >= len(book.matches) {
			return ""
		}
		code, label := cell(i)
		return code + " · " + label
	}
	visible := min(9, len(book.matches), max(2, int((height-320)/28)))
	ui.List(c.Part("book-entries"), &book.rows, len(book.matches), func(row ui.ListRow) {
		code, label := cell(row.Index)
		box := row.Element.Tooltip(code + " · " + label).FillWidth().Height(28).PadX(6).Gap(8).Items(ui.Center).Radius(a.theme.Metrics.RadiusItem())
		if row.Index == book.rows.Selected() {
			box = box.Background(a.theme.Selection)
		} else {
			box = box.Hover(ui.Look{}.Background(a.colors.Hover))
		}
		box.Children(func() {
			ui.Text(row.C, code).WidthPercent(36).Color(a.colors.Accent).Ellipsis().EllipsisTooltip(true)
			ui.Text(row.C, gridText(label)).Grow(1).Shrink(1).MinWidth(0).Ellipsis()
		})
	}).Label(i18n.Shared(lang, "desktop.science.grid.valueLabels.title")).FillWidth().Height(float32(28 * visible)).Scrollbars()
}
