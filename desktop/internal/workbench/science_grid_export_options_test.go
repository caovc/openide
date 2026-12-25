package workbench

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/vivaui/viva/gfx"
)

func TestScienceGridExportOptions(t *testing.T) {
	checkGridExportOptions(t, false)
}

func TestScienceGridExportOptionsRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 uses a live sorted R table")
	}
	checkGridExportOptions(t, true)
}

func checkGridExportOptions(t *testing.T, live bool) {
	t.Helper()
	lang := "zh-Hans"
	if live {
		lang = "en-US"
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{lang})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	s := &p.science
	t.Cleanup(func() { a.closeScience(p) })
	req := datasession.Request{Op: "table", Name: "grid_export", SortColumn: 1, Descending: true, Offset: 1, Limit: 2, ColumnLimit: 3}
	const rowA, rowB = "访,三", "访\"二"
	const detailA, detailB = "初访\t\"A\"\n复核", "中文,对照"
	if live {
		a.sendScience(p, datasession.Request{Op: "execute", Code: "grid_export <- data.frame(id=1:4, note=c('x',NA,'','y'), detail=c('a','中文,对照','初访\\t\"A\"\\n复核','b'), row.names=c('一','访\"二','访,三','四'), stringsAsFactors=FALSE); attr(grid_export$note,'label') <- '备注'; attr(grid_export$detail,'label') <- '详情'"})
		h.settleChain()
		a.sendScience(p, req)
	} else {
		table := &datasession.Table{
			Name: req.Name, QueryVersion: 1, Total: 4, SourceTotal: new(4), Offset: 1, TotalColumns: 3,
			Columns:    []datasession.Column{{Name: "id", Type: "integer"}, {Name: "note", Type: "character", Label: "备注"}, {Name: "detail", Type: "character", Label: "详情"}},
			Rows:       [][]*string{{new("3"), new(""), new(detailA)}, {new("2"), nil, new(detailB)}},
			SourceRows: []int{3, 2}, RowNames: []string{rowA, rowB},
		}
		a.showScienceTable(p, nil, table, req)
		h.redraw()
	}
	h.settleChain()
	tab := s.tables.recent
	if tab == nil || tab.page == nil || !slices.Equal(tab.page.RowNames, []string{rowA, rowB}) || tab.page.Total != 4 ||
		tab.page.Offset != 1 || len(tab.page.Rows) != 2 || tab.page.Rows[0][1] == nil || *tab.page.Rows[0][1] != "" || tab.page.Rows[1][1] != nil {
		t.Fatalf("missing sorted source page: %s", s.console)
	}
	g := &tab.grid
	page, before, console := g.page, g.request, s.console
	copied := queryPreviewClipboard(t)
	pick := func(key string) { t.Helper(); h.sendNamed(h.shared(key)) }
	const menu, options = "desktop.scienceGrid.actions", "desktop.science.grid.analysis.exportOptions"
	const names, omit, distinguish = "desktop.science.grid.includeRowNames", "desktop.scienceGrid.omitHeaders", "desktop.scienceGrid.distinguishEmpty"
	selectNotes := func(withDetail bool) {
		t.Helper()
		rect, ok := g.state.CellRect(0, 2)
		if !ok {
			t.Fatal("note cell not visible")
		}
		h.sendClick(center(rect))
		extend := func(k gfx.Key) {
			t.Helper()
			if err := h.driver.Key(k, gfx.ModifierShift); err != nil {
				t.Fatal(err)
			}
			if err := h.driver.Pump(); err != nil {
				t.Fatal(err)
			}
		}
		extend(gfx.KeyDown)
		if withDetail {
			extend(gfx.KeyRight)
		}
		if g.selected.Len() != 2 || g.cells.anchorColumn != 2 || (g.active == 3) != withDetail {
			t.Fatalf("selection columns %d–%d, rows %d", g.cells.anchorColumn, g.active, g.selected.Len())
		}
	}

	// Use the same picker and asynchronous guarded write as the menu. Only
	// the path choice is supplied by the driver. Read back both the exact
	// bytes and the logical records, including a newline inside one field.
	save := func(file string, want string, rows [][]string) {
		t.Helper()
		path := filepath.Join(t.TempDir(), file)
		if err := h.driver.QueueSaveFile(path, nil); err != nil {
			t.Fatal(err)
		}
		ext := strings.TrimPrefix(filepath.Ext(path), ".")
		delimiter := ','
		if ext == "tsv" {
			delimiter = '\t'
		}
		pick("desktop.scienceGrid.export" + strings.ToUpper(ext))
		h.settleChain()
		dialog, ok := h.driver.LastSaveFileRequest()
		if !ok || dialog.DefaultExtension != ext || !strings.Contains(dialog.Title, "2–3") || len(dialog.Filters) != 1 || dialog.Filters[0].Pattern != "*."+ext {
			t.Fatalf("%s dialog range or type: %+v", file, dialog)
		}
		got, err := os.ReadFile(path)
		if err != nil || string(got) != want {
			t.Fatalf("%s = %q, want %q, err %v", file, got, want, err)
		}
		records := readGridExport(t, path, delimiter)
		if !slices.EqualFunc(records, rows, func(left, right []string) bool { return slices.Equal(left, right) }) {
			t.Fatalf("%s rows = %q, want %q", file, records, rows)
		}
		if g.actionsOpen || g.export.pending != nil || g.export.preview.open || g.page != page || !sameGridQuery(g.request, before) || s.console != console || s.busy {
			t.Fatalf("%s changed the active source or left a pending save", file)
		}
	}

	selectNotes(true)
	pick(menu)
	pick("desktop.science.grid.showRowNames")
	pick("desktop.science.grid.headers")
	pick("desktop.science.grid.headerLabels")
	if !g.hideRowNames || g.includeRowNames() || g.headerMode() != gridHeaderLabels {
		t.Fatal("display preferences changed export defaults")
	}
	pick(menu)
	save("default.csv", "note,detail\n,\"初访\t\"\"A\"\"\n复核\"\n,\"中文,对照\"\n", [][]string{{"note", "detail"}, {"", detailA}, {"", detailB}})

	pick(menu)
	pick(options)
	pick(names)
	pick(distinguish)
	h.key(gfx.KeyLeft)
	pick("desktop.science.grid.copySelection")
	const namedTSV = "访,三\t\"\"\t\"初访\t\"\"A\"\"\n复核\"\n\"访\"\"二\"\t\t中文,对照"
	if *copied != namedTSV {
		t.Fatalf("copy lost row names or cell contents: %q", *copied)
	}
	pick(menu)
	pick(options)
	pick(omit)
	h.key(gfx.KeyLeft)
	save("named.tsv", namedTSV+"\n", [][]string{{rowA, "", detailA}, {rowB, "", detailB}})

	pick(menu)
	pick("desktop.science.grid.exportPreview.open")
	pick(omit)
	pick("desktop.science.grid.headerLabels")
	const namedCSV = "\"访,三\",\"\",\"初访\t\"\"A\"\"\n复核\"\n\"访\"\"二\",,\"中文,对照\"\n"
	save("preview.csv", "row.names,备注,详情\n"+namedCSV, [][]string{{"row.names", "备注", "详情"}, {rowA, "", detailA}, {rowB, "", detailB}})
	pick(menu)
	save("quick.csv", "row.names,note,detail\n"+namedCSV, [][]string{{"row.names", "note", "detail"}, {rowA, "", detailA}, {rowB, "", detailB}})

	// Without a row-name field both single-column records must be quoted.
	// Readers otherwise skip a bare blank record and lose the row count.
	selectNotes(false)
	pick(menu)
	pick(options)
	pick(names)
	pick(omit)
	h.key(gfx.KeyLeft)
	for _, ext := range []string{"csv", "tsv"} {
		if !g.actionsOpen {
			pick(menu)
		}
		save("single."+ext, "\"\"\n\"\"\n", [][]string{{""}, {""}})
	}
	pick(menu)
	pick(options)
	pick("desktop.science.grid.missing.option")
	h.key(gfx.KeyLeft)
	save("marked.csv", "\"\"\n<NA>\n", [][]string{{""}, {"<NA>"}})
	pick(menu)
	pick("desktop.science.grid.exportPreview.open")
	pick("desktop.science.grid.exportPreview.tsv")
	save("marked.tsv", "\"\"\n<NA>\n", [][]string{{""}, {"<NA>"}})
}
