package workbench

import (
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestScienceGridCopyNames(t *testing.T) {
	copied := queryPreviewClipboard(t)
	for _, sas := range []bool{false, true} {
		lang := i18n.English
		page := gridQualityPage([]datasession.Column{
			{Name: "=id", Label: "Identifier", Type: "character"},
			{Name: "score", Label: "Baseline", Type: "numeric"},
			{Name: "note", Label: "Comment", Type: "character"},
		}, [][]*string{
			{new("A\tB"), new("-1.231"), new("=SUM(A1:A2)")},
			{new("C"), nil, new("")},
		})
		want := "'=id\tscore\tnote\n\"A\tB\"\t-1.231\t'=SUM(A1:A2)\nC\t\t\"\""
		plain := "\"A\tB\"\t-1.231\t=SUM(A1:A2)\nC\t\t\"\""
		if sas {
			lang = i18n.Chinese
			for i := range page.Columns {
				page.Columns[i].Length = 32
			}
			page.Columns[1].Length = 8
			page.Rows[1][2] = nil
			want = want[:len(want)-2]
			plain = plain[:len(plain)-2]
		}
		f := newAnalysisGrid(page, datasession.Request{}, lang, sas)
		if sas {
			f.app.project.science.provider = &integrations.SAS
		}
		g := &f.tab.grid
		g.export.omitHeaders, g.export.markMissing, g.export.raw = true, true, true
		g.setHeaderMode(gridHeaderLabels)
		g.setDisplayDigits(2, 2)
		d := f.driver(t)
		label := i18n.Shared(lang, "desktop.science.grid.copyNames")
		click := func(id string) { t.Helper(); analysisClick(t, d, i18n.Shared(lang, id)) }
		open := func() {
			t.Helper()
			click("desktop.scienceGrid.actions")
			click("desktop.science.grid.analysis.exportOptions")
		}
		open()
		if !gridScrollHit(t, d, label).Disabled {
			t.Fatal("empty selection could copy headers")
		}
		for range 2 {
			if err := d.Key(gfx.KeyEscape, 0); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
		}
		g.startCells(0, 1, false)
		g.extendCells(1, 3)
		analysisPaint(t, d)
		open()
		analysisClick(t, d, label)
		if *copied != want {
			t.Fatalf("named TSV %q, want %q", *copied, want)
		}
		if raw, err := g.selectionTSV(); err != nil || raw != plain || len(f.sent) != 0 || !g.export.raw || !g.export.omitHeaders || !g.export.markMissing {
			t.Fatalf("named copy changed plain TSV or export settings: %q %v", raw, err)
		}
	}
}

func TestScienceGridCopyNamesProjected(t *testing.T) {
	f := projectedPinGrid(i18n.English, false)
	g := &f.tab.grid
	g.export.includeRowNames = true
	d := f.driver(t)
	copied := queryPreviewClipboard(t)
	box, _ := g.cellRect(0, 3)
	at := center(box)
	if err := d.Click(at.X, at.Y); err != nil {
		t.Fatal(err)
	}
	analysisPaint(t, d)
	g.extendCells(0, 1)
	analysisPaint(t, d)
	if err := d.Key(gfx.KeyF10, ui.Shift); err != nil {
		t.Fatal(err)
	}
	analysisPaint(t, d)
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.copyNames"))
	if *copied != "row.names\tnote\tnote\tnote\ncase-1\tconfirmed\t\tLyon" || len(f.sent) != 0 {
		t.Fatalf("clipboard lost duplicate headings, selected order or row name: %q", *copied)
	}
	if err := d.Chord(ui.Primary, "c"); err != nil {
		t.Fatal(err)
	}
	analysisPaint(t, d)
	if *copied != "case-1\tconfirmed\t\tLyon" {
		t.Fatalf("ordinary copy changed: %q", *copied)
	}
	g.toggleTranspose()
	analysisPaint(t, d)
	analysisClick(t, d, i18n.Shared(g.language, "desktop.scienceGrid.actions"))
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.analysis.exportOptions"))
	for _, hit := range d.Snapshot().Hits {
		if hit.Label == i18n.Shared(g.language, "desktop.science.grid.copyNames") && !hit.IsLabel {
			t.Fatal("offered a hidden source selection while viewing transposed data")
		}
	}
}
