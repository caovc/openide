package workbench

import (
	"encoding/csv"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
	"github.com/1lck/Lithe-IDEA/desktop/internal/i18n"
	"github.com/vivaui/viva/ui"
)

// scienceGrid is a view of one accepted, bounded slice of a table. Querying the
// session never changes a sort arrow or a page number until the query succeeds.
type scienceGrid struct {
	page                *datasession.Table
	request             datasession.Request
	state               ui.TableState
	selected            ui.Selection
	filter              ui.Field
	rowJump, columnJump gridJump
	language            i18n.Language
	columns             []ui.TableColumn
	missing             string
}

type gridJump struct {
	open  bool
	input string
}

func (g *scienceGrid) accept(page *datasession.Table, request datasession.Request, lang i18n.Language) {
	if page == nil {
		*g = scienceGrid{}
		return
	}
	if page != g.page {
		if g.page == nil || page.Name != g.page.Name || page.ColumnOffset != g.page.ColumnOffset {
			g.state.Scroll.ScrollToX(0)
		}
		g.page = page
		g.request = request
		g.request.PreviewID = page.PreviewID
		g.request.Op, g.request.Name = "table", page.Name
		g.request.Offset, g.request.ColumnOffset = page.Offset, page.ColumnOffset
		if g.request.Limit <= 0 {
			g.request.Limit = 100
		}
		if g.request.ColumnLimit <= 0 {
			g.request.ColumnLimit = 30
		}
		g.filter.SetText(request.Query)
		g.rowJump, g.columnJump = gridJump{}, gridJump{}
		g.selected.Clear()
		g.state.Selection = &g.selected
		g.state.Select(-1)
		g.state.Scroll.ScrollTo(0)
		g.state.ClearSort()
		// The leading index in Viva's table makes the remaining local
		// column numbers one-based, as the session's absolute numbers are.
		if column := request.SortColumn - page.ColumnOffset; column >= 1 && column <= len(page.Columns) {
			g.state.SortBy(column)
			if request.Descending {
				g.state.SortBy(column)
			}
		}
	} else if g.language == lang {
		return
	}
	g.language = lang
	g.missing = i18n.Shared(lang, "desktop.scienceGrid.missing")
	indexWidth := max(44, len(strconv.Itoa(page.Total))*8+18)
	g.columns = []ui.TableColumn{{Title: i18n.Shared(lang, "desktop.scienceGrid.index"), Width: float32(indexWidth), Alignment: ui.TableAlignRight}}
	for i, column := range page.Columns {
		title := column.Name
		if title == "" {
			title = i18n.SharedFormat(lang, "desktop.scienceGrid.unnamed", map[string]string{"index": strconv.Itoa(page.ColumnOffset + i + 1)})
		}
		if column.Type != "" {
			title = i18n.SharedFormat(lang, "desktop.scienceGrid.column", map[string]string{"name": title, "type": column.Type})
		}
		col := ui.TableColumn{Title: gridText(title), Width: 150, Sortable: true}
		switch strings.ToLower(column.Type) {
		case "numeric", "integer", "double", "decimal", "float", "number":
			col.Alignment = ui.TableAlignRight
		}
		g.columns = append(g.columns, col)
	}
}

// sorted uses the same three-state cycle as a native header. The session
// orders the complete filtered result, even when just one page is visible.
func (g *scienceGrid) sorted(column int) datasession.Request {
	next := g.request
	order := g.state
	order.SortBy(column)
	next.Offset, next.SortColumn, next.Descending = 0, 0, false
	if local, descending, sorted := order.Sort(); sorted {
		next.SortColumn = g.page.ColumnOffset + local
		next.Descending = descending
	}
	return next
}

func (g *scienceGrid) filtered(query string) datasession.Request {
	next := g.request
	next.Query, next.Offset = query, 0
	return next
}

// Only the visible rows are read by Viva. Keep very large fields and embedded
// line breaks out of single-line layout, retaining the original text for copy.
func (g *scienceGrid) Len() int { return len(g.page.Rows) }

func (g *scienceGrid) Cell(row, column int) string {
	if column == 0 {
		return strconv.Itoa(g.page.Offset + row + 1)
	}
	values := g.page.Rows[row]
	if column > len(values) || values[column-1] == nil {
		return g.missing
	}
	return gridText(*values[column-1])
}

var gridWhitespace = strings.NewReplacer("\r\n", "↵", "\n", "↵", "\r", "↵", "\t", "⇥")

func gridText(text string) string {
	const limit = 256
	if len(text) > limit {
		end := limit
		for end > 0 && !utf8.RuneStart(text[end]) {
			end--
		}
		text = text[:end] + "…"
	}
	if strings.ContainsAny(text, "\r\n\t") {
		return gridWhitespace.Replace(text)
	}
	return text
}

// Copy in displayed row order, not the order of the selection gesture. A
// missing value becomes an empty field and a literal "NA" stays text.
func (g *scienceGrid) selectionTSV() (string, error) {
	var output strings.Builder
	writer := csv.NewWriter(&output)
	writer.Comma = '\t'
	record := make([]string, len(g.page.Columns))
	for row, values := range g.page.Rows {
		if !g.selected.Has(row) {
			continue
		}
		clear(record)
		for column, value := range values {
			if column < len(record) && value != nil {
				record[column] = *value
			}
		}
		if err := writer.Write(record); err != nil {
			return "", err
		}
	}
	writer.Flush()
	return strings.TrimSuffix(output.String(), "\n"), writer.Error()
}
