package workbench

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/1lck/Lithe-IDEA/desktop/internal/i18n"
	"github.com/1lck/Lithe-IDEA/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/textview"
)

type gridDetail struct {
	structures  map[[2]int]string
	fields      ui.ListState
	view        textview.View
	lines       textview.Strings
	row, column int
	start, end  int
}

// The row inspector is the only consumer of the structural previews. Build
// the sparse index on first inspection and let accept invalidate it by page.
func (g *scienceGrid) structure(row, column int) string {
	if len(g.page.CellDetails) == 0 {
		return ""
	}
	if g.detail.structures == nil {
		g.detail.structures = make(map[[2]int]string, len(g.page.CellDetails))
		for _, v := range g.page.CellDetails {
			if v.Row >= 1 && v.Row <= g.Len() && v.Column >= 1 && v.Column < len(g.columns) {
				g.detail.structures[[2]int{v.Row - 1, v.Column}] = v.Text
			}
		}
	}
	return g.detail.structures[[2]int{row, column}]
}

func (g *scienceGrid) showDetail() {
	if g.Len() == 0 || len(g.page.Columns) == 0 {
		return
	}
	if g.currentRow() < 0 {
		g.state.Select(0)
		g.selected.Add(0)
		g.state.Scroll.ScrollTo(0)
	}
	g.inspecting = true
	g.focusColumn(max(1, g.active), true)
}

func (g *scienceGrid) currentCell() (string, bool) {
	row := g.currentRow()
	if row < 0 || row >= g.Len() || g.active < 1 || g.active > len(g.page.Columns) {
		return "", false
	}
	value := g.raw(row, g.active)
	if value == nil {
		return g.missing, true
	}
	return *value, true
}

func (a *App) copyScienceCell(g *scienceGrid) {
	if value, ok := g.currentCell(); ok {
		a.copyMenuText(value)
	}
}

// Wrapping a multi-megabyte field or millions of embedded blank lines in
// one pass would stall the window. The view steps through contiguous UTF-8
// slices; the copy action always uses the original, complete value.
const gridDetailBytes = 16 << 10

func (d *gridDetail) load(value string, index int) {
	boundary := func(offset int) int {
		offset = min(max(offset, 0), len(value))
		for offset > 0 && offset < len(value) && !utf8.RuneStart(value[offset]) {
			offset--
		}
		return offset
	}
	d.start = boundary(index * gridDetailBytes)
	d.end = boundary((index + 1) * gridDetailBytes)
	d.lines = strings.Split(value[d.start:d.end], "\n")
	d.view = textview.View{}
}

func (a *App) scienceGridDetail(c ui.C, g *scienceGrid) {
	lang := a.language()
	d := &g.detail
	if g.currentRow() < 0 || g.active < 1 {
		g.showDetail()
	}
	row := g.currentRow()
	right := ui.Column(c).FillHeight().Shrink(0).Clip().Background(a.colors.Panel)
	if g.viewport >= 580 {
		right = right.Width(min(max(g.viewport*0.3, 280), 440))
	} else {
		right = right.FillWidth()
	}
	right.Children(func() {
		ui.Row(c).FillWidth().Height(28).Shrink(0).PadX(8).Gap(4).Items(ui.Center).Background(a.colors.Hover).Children(func() {
			title := i18n.SharedFormat(lang, "desktop.scienceGrid.row", map[string]string{"row": strconv.Itoa(g.page.Offset + row + 1)})
			if name := g.rowName(row); name != "" {
				title += "  " + gridText(name)
			}
			ui.Text(c, title).Bold().Grow(1).Shrink(1).Ellipsis().EllipsisTooltip(true)
			if _, clicked := a.toolIconButton(c.Part("close"), i18n.Shared(lang, "desktop.scienceGrid.close"), icons.X, false, false); clicked {
				g.inspecting = false
			}
		})
		d.fields.Label = func(i int) string { return g.titles[i+1] }
		ui.List(c.Part("fields"), &d.fields, len(g.page.Columns), func(line ui.ListRow) {
			column := line.Index + 1
			box := line.Element.FillWidth().Height(24).PadX(8).Items(ui.Center).Gap(8)
			if column == g.active {
				box = box.Background(a.colors.Selection)
			} else {
				box = box.Hover(ui.Look{}.Background(a.colors.Hover))
			}
			box.Children(func() {
				name, _ := g.headerText(column)
				icon, ink := a.scienceColumnIcon(g.page.Columns[line.Index])
				ui.Icon(line.C, icon).Size(14, 14).Color(ink).Shrink(0)
				ui.Text(line.C, name).WidthPercent(40).Shrink(1).Ellipsis().EllipsisTooltip(true)
				text := ui.Text(line.C, g.Cell(row, column)).MinWidth(0).Grow(1).Shrink(1).Ellipsis().EllipsisTooltip(true)
				if g.raw(row, column) == nil {
					text.Color(a.colors.Subtle)
				}
			})
		}).Scrollbars().Label(i18n.Shared(lang, "desktop.scienceGrid.fields")).FillWidth().HeightPercent(36).Shrink(1).MinHeight(0)
		if d.fields.Changed() && d.fields.Selected() >= 0 {
			g.startCells(row, d.fields.Selected()+1, true)
		}
		ui.Divider(c)
		value, ok := g.currentCell()
		if !ok {
			return
		}
		structure := g.structure(row, g.active)
		if structure != "" {
			value = structure
		}
		if d.lines == nil || d.column != g.active || d.row != row {
			d.row, d.column = row, g.active
			d.load(value, 0)
		}
		label, _ := g.headerText(g.active)
		ui.Row(c).FillWidth().Height(28).Shrink(0).PadX(8).Items(ui.Center).Gap(4).Children(func() {
			ui.Text(c, label).Bold().MinWidth(0).Grow(1).Shrink(1).Ellipsis().EllipsisTooltip(true)
			if structure != "" {
				ui.Text(c, i18n.Shared(lang, "desktop.science.grid.structure")).Color(a.colors.Subtle).Shrink(0)
				if _, clicked := a.toolIconButton(c.Part("copy-structure"), i18n.Shared(lang, "desktop.science.grid.copyStructure"), icons.Copy, false, false); clicked {
					a.copyMenuText(value)
				}
				return
			}
			if _, clicked := a.toolIconButton(c.Part("copy-cell"), i18n.Shared(lang, "desktop.scienceGrid.copyCell"), icons.Copy, false, false); clicked {
				a.copyScienceCell(g)
			}
		})
		if len(value) > gridDetailBytes {
			part := (d.start + gridDetailBytes - 1) / gridDetailBytes
			ui.Row(c).FillWidth().Height(24).PadX(4).Shrink(0).Items(ui.Center).Children(func() {
				if _, clicked := a.toolIconButton(c.Part("previous"), i18n.Shared(lang, "desktop.scienceGrid.previousPart"), icons.ChevronLeft, false, d.start == 0); clicked {
					d.load(value, part-1)
				}
				status := i18n.SharedFormat(lang, "desktop.scienceGrid.part", map[string]string{"part": strconv.Itoa(part + 1), "total": strconv.Itoa((len(value) + gridDetailBytes - 1) / gridDetailBytes)})
				ui.Text(c, status).Grow(1).TextCenter().Ellipsis().Color(a.colors.Subtle)
				if _, clicked := a.toolIconButton(c.Part("next"), i18n.Shared(lang, "desktop.scienceGrid.nextPart"), icons.ChevronRight, false, d.end == len(value)); clicked {
					d.load(value, part+1)
				}
			})
		}
		if value == "" || structure == "" && g.raw(row, g.active) == nil {
			message := i18n.Shared(lang, "desktop.scienceGrid.emptyString")
			if value != "" {
				message = i18n.Shared(lang, "desktop.scienceGrid.missingValue")
			}
			ui.Text(c, message).PadX(8).FillWidth().Color(a.colors.Subtle).Ellipsis()
			return
		}
		font := a.outputFont()
		spec := textview.Spec{
			Label: label, Source: d.lines, Revision: 1, Scroll: true, Wrap: true,
			Font: font.textStyle(), LineHeight: font.lineHeight(c.Canvas()), PadX: 8, PadY: 4,
			Selection: a.colors.Selection, Copy: a.copyMenuText,
		}
		spec.Font.Color = a.colors.Text
		d.view.Declare(c.Part("value"), spec).FillWidth().Grow(1).Shrink(1).MinHeight(0)
	})
}
