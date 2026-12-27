package workbench

import (
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/ui"
)

// scienceGrid is a view of one accepted, bounded slice of a table. Querying the
// session never changes a sort arrow or a page number until the query succeeds.
type scienceGrid struct {
	readInterrupt *datasession.Interrupt
	auto          gridAutoRefresh
	scienceQuery
	gridPresentation
	gridScroll
	page                 *datasession.Table
	request              datasession.Request
	stale, refreshFailed bool
	rejected             string
	queryCodeToken       uint64
	previewQueryCode     bool
	querySlice           *gridPreviewTable
	queryPreview         *gridQueryPreview
	previewDetail        *gridPreviewDetail
	previewFocus         bool
	queryMetadata        gridQueryMetadata
	// remapFrom sends a new absolute ordinal back to the guarded ordinal
	// for remapPage. accept consumes it once and does not read another page.
	remapFrom map[int]int
	remapPage *datasession.Table
	summary   gridQuerySummary
	// filterUndo is the accepted query from before the last Apply.
	// It is one step, and it never stores a row count.
	filterUndo          *gridFilterUndo
	state               ui.TableState
	selected            ui.Selection
	occurrenceRows      []int
	occurrenceBase      int // original selection size before adding matches
	catalog             gridCatalog
	find                gridFind
	aggregate           gridAggregate
	compare             gridCompare
	filter              ui.Field
	filterPopover       bool
	rowJump, columnJump gridJump
	language            i18n.Language
	columns             []ui.TableColumn
	titles              []string
	previews            [][]string
	valueLabels         gridValueLabels
	drill               *gridDrill
	missing             string
}

func (g *scienceGrid) resetSelectionTools() {
	// A new page or a closed tab invalidates both destinations, even if
	// the next query uses the same binding and preview ID.
	g.queryCodeToken, g.previewQueryCode, g.queryPreview, g.querySlice = 0, false, nil, nil
	g.drill = nil
	g.find = gridFind{}
	// Both previews name cells on one accepted page. This also runs on
	// stale tabs, close and continuous scroll, which can bypass accept.
	g.dismissSlicePreview()
	g.transpose = gridTranspose{}
	g.closePreviewDetail()
	g.filterPopover = false
	g.aggregate.reset()
	g.compare = gridCompare{}
}

type gridJump struct {
	open           bool
	input          string
	label, compact string
}

func (g *scienceGrid) accept(page *datasession.Table, request datasession.Request, lang i18n.Language) {
	if page == nil {
		*g = scienceGrid{}
		return
	}
	priorFind := g.find.gridFindSession
	selectSource := request.SourceRow > 0 && page != g.page && g.acceptsSourceRecord(page, request)
	if page != g.page {
		g.resetScroll()
		g.resetSelectionTools()
		if g.catalog.arrival != page {
			g.catalog = gridCatalog{}
		}
		differentSource := g.page == nil || page.Name != g.page.Name || page.PreviewID != g.page.PreviewID
		g.queryMetadata = g.acceptQueryMetadata(page, request, differentSource)
		g.remapFrom, g.remapPage = nil, nil
		if differentSource {
			g.export.includeRowNames, g.hideRowNames, g.markWhitespace = false, false, false
			g.mode = gridHeaderBoth
			g.pins, g.pinLocals, g.pinWarning = nil, nil, ""
			g.frozenRow = 0
			g.digitFormats = nil
		} else {
			if !sameGridPinLayout(g.page, page) {
				if g.projected(g.active) {
					g.active = 0
				}
				if n := len(g.page.Columns) + 1; len(g.widths) > n {
					g.widths = g.widths[:n]
				}
			}
			g.retainColumnPins(page)
			g.retainDigitFormats(page)
		}
		if g.frozenRow != 0 && !g.retainsFrozenRow(page, request) {
			g.frozenRow = 0
		}
		if differentSource || page.ColumnOffset != g.page.ColumnOffset || !slices.Equal(page.Columns, g.page.Columns) {
			g.state.Scroll.ScrollToX(0)
			g.widths = nil
			g.active = 0
			g.export.raw = false
			g.keptColumns = nil
			g.suppressedConstants = nil
		}
		g.fixedCount, g.pendingColumn = 0, 0
		g.display, g.displayOf = g.display[:0], g.displayOf[:0]
		g.detail = gridDetail{}
		g.cells = gridCells{}
		g.slice = gridSlice{}
		g.listDrill = gridListDrill{}
		g.overview = gridOverview{}
		g.scienceQuery = scienceQuery{}
		g.resize = gridResize{}
		g.page = page
		g.loadValueLabels(page, differentSource || request.Refresh)
		g.scaleRead = gridColumnRange{}
		if differentSource || request.Refresh {
			g.scale = nil
		} else {
			g.refreshScale()
		}
		if selectSource && !sameGridQuery(g.request, request) {
			g.offerFilterUndo(g.request, request)
		}
		g.request = request
		g.request.PinColumns = nil
		g.request.SourceRow, g.request.SourceColumn = 0, 0
		g.request.PreviewID = page.PreviewID
		g.request.Refresh = false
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
		g.occurrenceRows = nil
		g.syncGridSelection()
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
		g.noteFilterUndo(differentSource)
	} else if g.language == lang {
		g.remapFrom, g.remapPage = nil, nil
		return
	}
	g.remapFrom, g.remapPage = nil, nil
	g.language = lang
	if g.scrollError != "" {
		g.scrollFailed()
	}
	g.rowJump.label, g.columnJump.label = "", ""
	g.status = gridStatus{}
	g.summary = g.querySummary(lang)
	g.configureGridColumns(page, lang)
	g.resumePageFind(priorFind)
	if selectSource {
		g.selectSourceRecord(0, request.SourceColumn)
	}
	if g.catalog.arrival == page {
		g.catalog.arrival = nil
		if step := g.catalog.step; step != nil {
			g.catalog.step = nil
			g.acceptRecordPage(step)
			return
		}
		g.active = 1
		if g.Len() > 0 {
			g.state.Scroll.ScrollTo(g.catalog.top)
			g.startCells(g.scrollTopRow()-g.page.Offset, 1, true)
		}
	}
}

// sorted uses the same three-state cycle as a native header. The session
// orders the complete filtered result, even when just one page is visible.
func (g *scienceGrid) sorted(column int) datasession.Request {
	next := g.request
	next.SortKeys = nil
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
	if cached := g.previews[row]; cached != nil {
		return cached[column]
	}
	// A pass with frozen columns can request the same cell twice. Build
	// previews once per visible row and retain them only for this bounded page.
	cells := make([]string, len(g.columns))
	cells[0] = g.rowTitle(row)
	for i := 1; i < len(cells); i++ {
		value, present := gridFieldValue(g.page, row, i)
		if !present {
			cells[i] = i18n.Shared(g.language, "desktop.science.grid.cell.unavailable")
			continue
		}
		if i <= len(g.page.Columns) && len(g.valueLabels.shown) > 0 {
			if text := g.displayedValueLabel(row, i); text != "" {
				cells[i] = text
				continue
			}
		}
		if value == nil {
			cells[i] = g.missing
		} else if g.markWhitespace {
			cells[i] = g.markedGridCell(i, *value)
		} else if len(g.digitFormats) == 0 {
			cells[i] = gridText(*value)
		} else {
			cells[i] = g.displayCell(i, *value)
		}
	}
	g.previews[row] = cells
	return cells[column]
}

func (g *scienceGrid) raw(row, column int) *string {
	value, _ := gridFieldValue(g.page, row, column)
	return value
}

var gridWhitespace = strings.NewReplacer("\r\n", "↵", "\n", "↵", "\r", "↵", "\t", "⇥")

const gridTextPreviewBytes = 256

func gridTextPrefix(text string) string {
	if len(text) > gridTextPreviewBytes {
		end := gridTextPreviewBytes
		for end > 0 && !utf8.RuneStart(text[end]) {
			end--
		}
		return text[:end] + "…"
	}
	return text
}

func gridText(text string) string {
	text = gridTextPrefix(text)
	if strings.ContainsAny(text, "\r\n\t") {
		return gridWhitespace.Replace(text)
	}
	return text
}

// A row name is display metadata, never a synthetic data column. The
// original row still has the same source index for sorts and selections.
func (g *scienceGrid) rowName(row int) string {
	if row < 0 || row >= len(g.page.RowNames) {
		return ""
	}
	return g.page.RowNames[row]
}

func (g *scienceGrid) rowTitle(row int) string {
	n := strconv.Itoa(g.page.Offset + row + 1)
	if !g.hideRowNames {
		if s := g.rowName(row); s != "" {
			return n + "  " + gridText(s)
		}
	}
	return n
}

func (g *scienceGrid) configureGridColumns(page *datasession.Table, lang i18n.Language) {
	g.measured = false
	g.previews = make([][]string, len(page.Rows))
	g.missing = i18n.Shared(lang, "desktop.scienceGrid.missing")
	g.updateHeadingLabels(page)
	g.headings = make([]gridHeading, gridFieldCount(page)+1)
	indexWidth := max(44, len(strconv.Itoa(page.Total))*8+18)
	g.columns = []ui.TableColumn{{Width: float32(indexWidth), Alignment: ui.TableAlignRight}}
	g.titles = make([]string, gridFieldCount(page)+1)
	for i := range gridFieldCount(page) {
		column := gridField(page, i+1)
		title := column.Name
		if title == "" {
			title = i18n.SharedFormat(lang, "desktop.scienceGrid.unnamed", map[string]string{"index": strconv.Itoa(gridFieldNumber(page, i+1))})
		}
		g.titles[i+1] = gridText(title)
		col := ui.TableColumn{Width: 150, Filtered: i < len(page.Columns) && g.columnFiltered(i+1)}
		if gridKindOf(column) == gridNumber || strings.EqualFold(column.Type, "complex") {
			col.Alignment = ui.TableAlignRight
		}
		g.columns = append(g.columns, col)
	}
}
