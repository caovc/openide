package workbench

import (
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/ui"
)

func TestScienceGridHeaderModes(t *testing.T) {
	page := &datasession.Table{Name: "observations", TotalColumns: 33, ColumnOffset: 30, Columns: []datasession.Column{
		{Name: "depth", Label: " 水深 (米) ", Type: "numeric", Format: "8.2", Length: 8},
		{Name: "depth", Label: "\t", Type: "integer"},
		{Name: "station", Label: "station", Type: "factor"},
	}}
	g := &scienceGrid{}
	g.accept(page, datasession.Request{SortColumn: 31, Filters: []datasession.Filter{{Column: 32, Op: "missing"}}}, i18n.English)
	if !g.hasColumnLabels() || g.headerMode() != gridHeaderBoth || g.headerHeight() <= 32 || g.columns[1].Alignment != ui.TableAlignRight {
		t.Fatal("named, labelled numeric variable did not get a two-line heading")
	}
	for _, tc := range []struct {
		mode         gridHeaderMode
		title, label string
	}{
		{gridHeaderBoth, "depth", "水深 (米)"}, {gridHeaderLabels, "水深 (米)", ""}, {gridHeaderNames, "depth", ""},
	} {
		g.setHeaderMode(tc.mode)
		if title, label := g.headerText(1); title != tc.title || label != tc.label {
			t.Fatalf("mode %v: %q / %q", tc.mode, title, label)
		}
		if title, label := g.headerText(2); title != "depth" || label != "" {
			t.Fatal("whitespace label hid a duplicate column")
		}
		if _, label := g.headerText(3); label != "" {
			t.Fatal("identical name and label drawn twice")
		}
		if g.sorted(2).SortColumn != 32 || !g.columnFiltered(2) || g.titles[1] != "depth" {
			t.Fatal("presentation changed column identity")
		}
	}
	g.setHeaderMode(gridHeaderLabels)
	next := *page
	next.Offset = 100
	g.accept(&next, g.request, i18n.Chinese)
	if g.headerMode() != gridHeaderLabels || g.headerHeight() > 32 {
		t.Fatal("paging or localizing lost user preference")
	}
	a := &App{systemLanguage: i18n.English}
	for _, v := range []string{"numeric", "8.2", "水深 (米)", "depth", "Storage in bytes · 8"} {
		if !strings.Contains(a.scienceColumnTooltip(page.Columns[0]), v) {
			t.Fatalf("tooltip missing %q", v)
		}
	}
}

func TestScienceGridColumnKinds(t *testing.T) {
	for _, tc := range []struct {
		typ, format string
		length      int
		kind        gridColumnKind
	}{
		{"Date", "", 0, gridDate}, {"POSIXct", "", 0, gridDateTime}, {"hms", "", 0, gridTime}, {"logical", "", 0, gridBoolean},
		{"haven_labelled", "", 0, gridCategory}, {"ordered", "", 0, gridCategory}, {"list", "", 0, gridOther},
		{"numeric", "DATE9.", 8, gridDate}, {"numeric", "YYMMDD10.", 8, gridDate}, {"numeric", "datetime20.2", 8, gridDateTime},
		{"numeric", "E8601DT26.6", 8, gridDateTime}, {"numeric", "TIME8.", 8, gridTime}, {"numeric", "DATE9.", 0, gridNumber},
		{"numeric", "DATELIKE.", 8, gridNumber}, {"numeric", "DOLLAR10.2", 8, gridNumber}, {"character", "$CHAR24.", 24, gridTextual},
	} {
		if got := gridKindOf(datasession.Column{Type: tc.typ, Format: tc.format, Length: tc.length}); got != tc.kind {
			t.Errorf("%+v got %v", tc, got)
		}
	}
}

func TestScienceGridRowMetadataIsPageRelative(t *testing.T) {
	preview := "list [2]"
	page := &datasession.Table{Name: "observations", Offset: 100, ColumnOffset: 30, TotalColumns: 31, Total: 120, Columns: []datasession.Column{{Name: "subject", Type: "list", Nested: true}},
		Rows: [][]*string{{&preview}, {nil}}, RowNames: []string{"患者-12", "seattle"},
		CellDetails: []datasession.CellDetail{{Row: 1, Column: 1, Text: "list [2]\n  visit: 3"}, {Row: 0, Column: 1, Text: "bad"}}}
	g := new(scienceGrid)
	g.accept(page, datasession.Request{}, i18n.English)
	g.startCells(0, 1, false)
	g.showDetail()
	if g.Cell(0, 0) != "101  患者-12" || g.structure(0, 1) != page.CellDetails[0].Text || g.structure(1, 1) != "" {
		t.Fatal("row metadata did not follow visible record")
	}
	if raw, ok := g.currentCell(); !ok || raw != preview {
		t.Fatal("cell clipboard value replaced with preview")
	}
	next := *page
	next.RowNames = []string{"seattle", "患者-12"}
	next.CellDetails = nil
	g.accept(&next, g.sorted(1), i18n.English)
	if g.structure(0, 1) != "" || g.Cell(0, 0) != "101  seattle" {
		t.Fatal("obsolete structure or row name survived refresh")
	}
}
