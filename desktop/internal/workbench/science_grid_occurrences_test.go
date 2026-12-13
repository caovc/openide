package workbench

import (
	"runtime"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestScienceGridSelectNextEqualRow(t *testing.T) {
	id := []string{"1", "2", "3", "4", "5", "6", "7", "8"}
	city := []string{"上海", "南京", "杭州", "北京", "上海", "上海", "成都", "武汉"}
	note := []string{"甲", "乙", "丙", "丁", "甲", "乙", "戊", "己"}
	na, mark := "NA", "x"
	flag := []*string{nil, &na, nil, &mark, &mark, &mark, &mark, &mark}
	rows := make([][]*string, 8)
	for i := range rows {
		rows[i] = []*string{&id[i], &city[i], &note[i], flag[i]}
	}
	table := &datasession.Table{
		Name: "jb", Total: 8, TotalColumns: 4,
		Columns: []datasession.Column{
			{Name: "id", Type: "character"},
			{Name: "city", Type: "character"},
			{Name: "note", Type: "character"},
			{Name: "flag", Type: "character"},
		},
		Rows: rows,
	}
	g := &scienceGrid{}
	g.accept(table, datasession.Request{Query: "East", SortColumn: 7, Descending: true}, i18n.English)
	g.filter.SetText("unsent")
	unchanged := func() {
		t.Helper()
		if g.Len() != 8 || len(g.page.Rows) != 8 || g.page != table || g.page.Total != 8 ||
			g.request.Query != "East" || g.request.SortColumn != 7 || !g.request.Descending ||
			g.filter.Text() != "unsent" || *g.page.Rows[1][1] != "南京" || g.state.Scroll.Offset != 0 {
			t.Fatalf("loaded window changed: rows %d total %d query %q", g.Len(), g.page.Total, g.request.Query)
		}
	}

	// Rows 5 and 1 both have 上海 and 甲. Row 6 has 上海 but a different note.
	g.startCells(4, 2, false)
	g.extendCells(4, 3)
	if !g.selectNextOccurrence() || g.cells.row != 0 || g.selected.Len() != 2 || !g.selected.Has(0) || !g.selected.Has(4) || g.selected.Has(5) {
		t.Fatalf("city+note selected row %d (%d rows), including row 6: %v", g.cells.row+1, g.selected.Len(), g.selected.Has(5))
	}

	// A missing flag matches the other missing flag, not the literal NA.
	g.startCells(0, 4, false)
	if !g.selectNextOccurrence() || g.cells.row != 2 || g.selected.Has(1) || !g.selected.Has(0) || !g.selected.Has(2) {
		t.Fatalf("missing flag moved to row %d, literal NA selected: %v", g.cells.row+1, g.selected.Has(1))
	}

	// Rows 5 and 6 share the city and not the note, so both columns refuse.
	g.startCells(4, 2, false)
	g.extendCells(5, 3)
	if g.selectNextOccurrence() || g.selected.Len() != 2 || !g.selected.Has(4) || !g.selected.Has(5) {
		t.Fatal("unequal rows were extended")
	}

	// City only: row 5, then row 6, then wrap to row 1. Not the cities between them.
	g.startCells(4, 2, false)
	if !g.selectNextOccurrence() || g.cells.row != 5 || g.selected.Len() != 2 || g.selected.Has(0) || g.selected.Has(6) {
		t.Fatalf("first 上海 went to row %d", g.cells.row+1)
	}
	if !g.selectNextOccurrence() || g.cells.row != 0 || g.selected.Len() != 3 || !g.selected.Has(0) || !g.selected.Has(4) || !g.selected.Has(5) {
		t.Fatalf("wrap went to row %d with %d rows", g.cells.row+1, g.selected.Len())
	}
	for _, row := range []int{1, 2, 3, 6, 7} {
		if g.selected.Has(row) {
			t.Fatalf("selected non-matching row %d", row+1)
		}
	}
	if g.selectNextOccurrence() {
		t.Fatal("invented a fourth 上海")
	}
	text, err := g.selectionTSV()
	if err != nil || text != "上海\n上海\n上海" || g.cells.anchorColumn != 2 || g.active != 2 {
		t.Fatalf("copy %q columns %d-%d err %v", text, g.cells.anchorColumn, g.active, err)
	}
	unchanged()

	g.selectGridRow(4)
	if g.selectNextOccurrence() || g.selected.Len() != 1 || !g.selected.Has(4) || g.cells.anchorColumn != 0 {
		t.Fatal("whole-row comparison matched a different id")
	}
	unchanged()

	mac := gridNextOccurrenceKey(gfx.KeyEvent{Modifiers: ui.Ctrl, Text: "g"})
	other := gridNextOccurrenceKey(gfx.KeyEvent{Modifiers: ui.Alt, Text: "j"})
	if runtime.GOOS == "darwin" {
		if !mac || other {
			t.Fatal("macOS uses control+g for the next equal row")
		}
	} else if mac || !other {
		t.Fatal("other platforms use alt+j for the next equal row")
	}
	if gridNextOccurrenceKey(gfx.KeyEvent{Modifiers: ui.Ctrl | ui.Shift, Text: "g"}) {
		t.Fatal("the shift chord was treated as add-next")
	}
}

func TestScienceGridUnselectEqualRow(t *testing.T) {
	id := []string{"1", "2", "3", "4", "5", "6", "7", "8"}
	city := []string{"上海", "南京", "杭州", "北京", "上海", "上海", "成都", "武汉"}
	note := []string{"甲", "乙", "丙", "丁", "甲", "乙", "戊", "己"}
	na, mark := "NA", "x"
	flag := []*string{nil, &na, nil, &mark, &mark, &mark, &mark, &mark}
	rows := make([][]*string, 8)
	for i := range rows {
		rows[i] = []*string{&id[i], &city[i], &note[i], flag[i]}
	}
	table := &datasession.Table{
		Name: "jb", Total: 8, TotalColumns: 4,
		Columns: []datasession.Column{
			{Name: "id", Type: "character"},
			{Name: "city", Type: "character"},
			{Name: "note", Type: "character"},
			{Name: "flag", Type: "character"},
		},
		Rows: rows,
	}
	g := &scienceGrid{}
	g.accept(table, datasession.Request{Query: "East", SortColumn: 7, Descending: true}, i18n.English)
	g.filter.SetText("unsent")
	unchanged := func() {
		t.Helper()
		if g.Len() != 8 || len(g.page.Rows) != 8 || g.page != table || g.page.Total != 8 ||
			g.request.Query != "East" || g.request.SortColumn != 7 || !g.request.Descending ||
			g.filter.Text() != "unsent" || *g.page.Rows[1][1] != "南京" || g.state.Scroll.Offset != 0 {
			t.Fatalf("loaded window changed: rows %d total %d query %q", g.Len(), g.page.Total, g.request.Query)
		}
	}

	// Only the city cell on row 5. Nothing has been added, so unselect is a no-op.
	g.startCells(4, 2, false)
	if g.unselectOccurrence() || g.canUnselectOccurrence() || g.selected.Len() != 1 || !g.selected.Has(4) || g.cells.row != 4 {
		t.Fatal("unselect removed the original city cell")
	}

	// Add lands on row 6, still 上海, then wraps to row 1. Unselect drops the wrap first.
	if !g.selectNextOccurrence() || g.cells.row != 5 || !g.canUnselectOccurrence() {
		t.Fatalf("first 上海 went to row %d", g.cells.row+1)
	}
	if !g.selectNextOccurrence() || g.cells.row != 0 || g.selected.Len() != 3 {
		t.Fatalf("wrap went to row %d with %d rows", g.cells.row+1, g.selected.Len())
	}
	if !g.unselectOccurrence() || g.cells.row != 5 || g.selected.Len() != 2 || !g.selected.Has(4) || !g.selected.Has(5) || g.selected.Has(0) {
		t.Fatalf("unselect left row %d and %d rows, row 1 still selected: %v", g.cells.row+1, g.selected.Len(), g.selected.Has(0))
	}
	for _, row := range []int{1, 2, 3, 6, 7} {
		if g.selected.Has(row) {
			t.Fatalf("unselect selected non-matching row %d", row+1)
		}
	}
	text, err := g.selectionTSV()
	if err != nil || text != "上海\n上海" || g.cells.anchorColumn != 2 || g.active != 2 {
		t.Fatalf("copy after dropping the wrap %q err %v", text, err)
	}
	// The dropped row 1 can be added again; the search continues from row 6.
	if !g.selectNextOccurrence() || g.cells.row != 0 || g.selected.Len() != 3 {
		t.Fatalf("re-add went to row %d", g.cells.row+1)
	}
	if !g.unselectOccurrence() || !g.unselectOccurrence() || g.cells.row != 4 || g.selected.Len() != 1 || !g.selected.Has(4) || g.canUnselectOccurrence() {
		t.Fatalf("second unselect left row %d with %d rows", g.cells.row+1, g.selected.Len())
	}
	if g.unselectOccurrence() || g.selected.Len() != 1 || !g.selected.Has(4) {
		t.Fatal("unselect removed the last original 上海")
	}
	text, err = g.selectionTSV()
	if err != nil || text != "上海" {
		t.Fatalf("copy after returning to row 5 %q err %v", text, err)
	}

	// A missing flag matches the other missing flag. Unselect must not keep or select the literal NA.
	g.startCells(0, 4, false)
	if !g.selectNextOccurrence() || g.cells.row != 2 || g.selected.Has(1) {
		t.Fatalf("missing flag moved to row %d, literal NA selected: %v", g.cells.row+1, g.selected.Has(1))
	}
	if !g.unselectOccurrence() || g.cells.row != 0 || g.selected.Len() != 1 || !g.selected.Has(0) || g.selected.Has(1) || g.selected.Has(2) {
		t.Fatalf("unselect of a missing cell left row %d, NA selected: %v", g.cells.row+1, g.selected.Has(1))
	}
	text, err = g.selectionTSV()
	if err != nil || text != `""` {
		t.Fatalf("missing cell copied as %q err %v", text, err)
	}
	unchanged()

	mac := gridUnselectOccurrenceKey(gfx.KeyEvent{Modifiers: ui.Ctrl | ui.Shift, Text: "g"})
	other := gridUnselectOccurrenceKey(gfx.KeyEvent{Modifiers: ui.Alt | ui.Shift, Text: "j"})
	plain := gridUnselectOccurrenceKey(gfx.KeyEvent{Modifiers: ui.Ctrl, Text: "g"})
	if runtime.GOOS == "darwin" {
		if !mac || other || plain {
			t.Fatal("macOS uses control+shift+g to unselect the last equal row")
		}
	} else if mac || !other || plain {
		t.Fatal("other platforms use alt+shift+j to unselect the last equal row")
	}
}

func TestScienceGridSelectAllEqualRows(t *testing.T) {
	id := []string{"1", "2", "3", "4", "5", "6", "7", "8"}
	city := []string{"上海", "南京", "杭州", "北京", "上海", "上海", "成都", "武汉"}
	note := []string{"甲", "乙", "丙", "丁", "甲", "乙", "戊", "己"}
	na, mark := "NA", "x"
	flag := []*string{nil, &na, nil, &mark, &mark, &mark, &mark, &mark}
	rows := make([][]*string, 8)
	for i := range rows {
		rows[i] = []*string{&id[i], &city[i], &note[i], flag[i]}
	}
	table := &datasession.Table{
		Name: "jb", Total: 8, TotalColumns: 4,
		Columns: []datasession.Column{
			{Name: "id", Type: "character"},
			{Name: "city", Type: "character"},
			{Name: "note", Type: "character"},
			{Name: "flag", Type: "character"},
		},
		Rows: rows,
	}
	g := &scienceGrid{}
	g.accept(table, datasession.Request{Query: "East", SortColumn: 7, Descending: true}, i18n.English)
	g.filter.SetText("unsent")
	unchanged := func() {
		t.Helper()
		if g.Len() != 8 || len(g.page.Rows) != 8 || g.page != table || g.page.Total != 8 ||
			g.request.Query != "East" || g.request.SortColumn != 7 || !g.request.Descending ||
			g.filter.Text() != "unsent" || *g.page.Rows[1][1] != "南京" || g.state.Scroll.Offset != 0 {
			t.Fatalf("loaded window changed: rows %d total %d query %q", g.Len(), g.page.Total, g.request.Query)
		}
	}

	if g.selectAllOccurrences() || g.selected.Len() != 0 {
		t.Fatal("select-all invented a match from an empty selection")
	}

	// Only the city cell on row 5. One action selects every loaded 上海.
	g.startCells(4, 2, false)
	g.stale = true
	if g.selectAllOccurrences() || g.selected.Len() != 1 || !g.selected.Has(4) {
		t.Fatal("a stale page selected matches")
	}
	g.stale = false
	if !g.selectAllOccurrences() || g.cells.row != 0 || g.selected.Len() != 3 || g.cells.anchorColumn != 2 || g.active != 2 {
		t.Fatalf("select-all left row %d with %d rows", g.cells.row+1, g.selected.Len())
	}
	if len(g.occurrenceRows) != 3 || g.occurrenceRows[0] != 4 || g.occurrenceRows[1] != 5 || g.occurrenceRows[2] != 0 {
		t.Fatalf("select-all order %v, want row 5, then row 6, then the wrap at row 1", g.occurrenceRows)
	}
	for _, row := range []int{0, 4, 5} {
		if !g.selected.Has(row) {
			t.Fatalf("missing 上海 on row %d", row+1)
		}
	}
	for _, row := range []int{1, 2, 3, 6, 7} {
		if g.selected.Has(row) {
			t.Fatalf("selected non-matching row %d", row+1)
		}
	}
	text, err := g.selectionTSV()
	if err != nil || text != "上海\n上海\n上海" {
		t.Fatalf("copy %q err %v", text, err)
	}
	if g.selectAllOccurrences() || g.selected.Len() != 3 || len(g.occurrenceRows) != 3 {
		t.Fatal("select-all invented a fourth 上海")
	}

	// City and note together skip row 6, whose note is different.
	g.startCells(4, 2, false)
	g.extendCells(4, 3)
	if !g.selectAllOccurrences() || g.cells.row != 0 || g.selected.Len() != 2 || !g.selected.Has(0) || !g.selected.Has(4) || g.selected.Has(5) {
		t.Fatalf("city+note selected row %d (%d rows), including row 6: %v", g.cells.row+1, g.selected.Len(), g.selected.Has(5))
	}
	text, err = g.selectionTSV()
	if err != nil || text != "上海\t甲\n上海\t甲" {
		t.Fatalf("city+note copy %q err %v", text, err)
	}

	// A missing flag matches the other missing flag, not the literal NA.
	g.startCells(0, 4, false)
	if !g.selectAllOccurrences() || g.cells.row != 2 || g.selected.Len() != 2 || !g.selected.Has(0) || !g.selected.Has(2) || g.selected.Has(1) {
		t.Fatalf("missing flag selected row %d, literal NA selected: %v", g.cells.row+1, g.selected.Has(1))
	}
	text, err = g.selectionTSV()
	if err != nil || text != "\"\"\n\"\"" {
		t.Fatalf("missing cells copied as %q err %v", text, err)
	}

	// Rows 5 and 6 share the city and not the note, so both columns refuse.
	g.startCells(4, 2, false)
	g.extendCells(5, 3)
	if g.selectAllOccurrences() || g.selected.Len() != 2 || !g.selected.Has(4) || !g.selected.Has(5) {
		t.Fatal("unequal rows were extended")
	}

	g.selectGridRow(4)
	if g.selectAllOccurrences() || g.selected.Len() != 1 || !g.selected.Has(4) || g.cells.anchorColumn != 0 {
		t.Fatal("whole-row comparison matched a different id")
	}
	g.startCells(7, 2, false)
	if g.selectAllOccurrences() || g.selected.Len() != 1 || !g.selected.Has(7) {
		t.Fatal("the unique 武汉 selected another city")
	}
	unchanged()

	mac := gridSelectAllOccurrencesKey(gfx.KeyEvent{Modifiers: ui.Ctrl | gfx.ModifierMeta, Text: "g"})
	other := gridSelectAllOccurrencesKey(gfx.KeyEvent{Modifiers: ui.Ctrl | ui.Alt | ui.Shift, Text: "j"})
	if gridSelectAllOccurrencesKey(gfx.KeyEvent{Modifiers: ui.Ctrl, Text: "g"}) ||
		gridSelectAllOccurrencesKey(gfx.KeyEvent{Modifiers: ui.Alt, Text: "j"}) ||
		gridSelectAllOccurrencesKey(gfx.KeyEvent{Modifiers: ui.Ctrl | ui.Shift, Text: "g"}) ||
		gridSelectAllOccurrencesKey(gfx.KeyEvent{Modifiers: ui.Alt | ui.Shift, Text: "j"}) ||
		gridNextOccurrenceKey(gfx.KeyEvent{Modifiers: ui.Ctrl | gfx.ModifierMeta, Text: "g"}) ||
		gridUnselectOccurrenceKey(gfx.KeyEvent{Modifiers: ui.Ctrl | gfx.ModifierMeta, Text: "g"}) {
		t.Fatal("select-all shared a chord with add-next or unselect")
	}
	if runtime.GOOS == "darwin" {
		if !mac || other {
			t.Fatal("macOS uses control+command+g to select every equal row")
		}
	} else if mac || !other {
		t.Fatal("other platforms use control+alt+shift+j to select every equal row")
	}
}
