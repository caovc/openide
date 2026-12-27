package workbench

import (
	"errors"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/ui"
)

func TestScienceGridSliceCopy(t *testing.T) {
	copied := queryPreviewClipboard(t)
	for _, sas := range []bool{false, true} {
		lang := i18n.English
		if sas {
			lang = i18n.Chinese
		}
		label := "=SUM(B1:B2)" + strings.Repeat("备注", 50)
		p := gridQualityPage([]datasession.Column{
			{Name: "score", Label: "Dose", Type: "numeric"},
			{Name: "skip", Type: "character"},
			{Name: "note", Label: label, Type: "character"},
		}, [][]*string{
			{new("-22.4567"), new("excluded"), new("A\tB\n\"C\"")},
			{new("999"), new("excluded"), new("excluded")},
			{nil, new("excluded"), new("")},
			{new("1"), new("excluded"), new(" =SUM(A1:A3)")},
		})
		p.Offset, p.Total, p.ColumnOffset, p.TotalColumns = 10, 14, 30, 33
		if sas {
			for i := range p.Columns {
				p.Columns[i].Length = 32
			}
			p.Columns[0].Length = 8
			p.Rows[2][2] = nil
		} else {
			p.RowNames = []string{"first", "never", "@name", "=2+2"}
		}
		f := newAnalysisGrid(p, datasession.Request{Offset: 10, ColumnOffset: 30}, lang, sas)
		if sas {
			f.app.project.science.provider = &integrations.SAS
		}
		g := &f.tab.grid
		g.setHeaderMode(gridHeaderLabels)
		g.setDisplayDigits(1, 2)
		g.export.includeRowNames, g.export.raw, g.export.omitHeaders, g.export.markMissing = true, true, true, true
		g.startCells(1, 2, false)
		d := f.driver(t)
		g.slice.open = true
		g.slice.draft.SetText("14,13,11 | 33,31")
		if reason := g.applyLoadedSlice(); reason != "" {
			t.Fatal(reason)
		}
		analysisPaint(t, d)
		v := g.slice.view
		previewGridClick(t, d, v, 2, 2)
		// Copy the displayed preview, even with an unapplied draft.
		g.slice.draft.SetText("12 | 32")
		analysisPaint(t, d)
		analysisClick(t, d, i18n.Shared(lang, "desktop.scienceGrid.actions"))
		analysisClick(t, d, i18n.SharedFormat(lang, "desktop.science.grid.slice.copyPrevious", map[string]string{"rows": "3", "columns": "2"}))
		want := "row.names\t'" + label + "\tDose\n'=2+2\t' =SUM(A1:A3)\t1\n'@name\t\"\"\t\nfirst\t\"A\tB\n\"\"C\"\"\"\t-22.4567"
		if sas {
			want = "'" + label + "\tDose\n' =SUM(A1:A3)\t1\n\t\n\"A\tB\n\"\"C\"\"\"\t-22.4567"
		}
		if *copied != want {
			t.Fatalf("copied %q, wanted %q", *copied, want)
		}
		if len(f.sent) != 0 || v.state.Selected() != 2 || v.active != 2 || !g.slice.on || g.page != p || !g.export.raw || !g.export.omitHeaders || !g.export.markMissing {
			t.Fatal("copy changed the preview, page or file settings")
		}
		previewGridClick(t, d, v, 2, 2)
		if err := d.Chord(ui.Primary, "c"); err != nil {
			t.Fatal(err)
		}
		analysisPaint(t, d)
		if *copied != "-22.4567" {
			t.Fatalf("ordinary copy no longer uses the current cell: %q", *copied)
		}
		g.restoreSlice()
		g.export.includeRowNames = false
		if value, err := g.selectionTSV(); err != nil || value != "excluded" {
			t.Fatalf("parent selection changed: %q, %v", value, err)
		}
	}
}

func TestScienceGridSliceCopyBounds(t *testing.T) {
	f := gridPreviewFixture(6, 3, i18n.English, false)
	g := &f.tab.grid
	d := f.driver(t)
	g.slice.open = true
	g.slice.draft.SetText("3,4 | 2")
	if issue := g.applyLoadedSlice(); issue != "" {
		t.Fatal(issue)
	}
	analysisPaint(t, d)
	if text, err := g.sliceTSV(); err != nil || text != "dose_mg\n100.03125\n\"\"" {
		t.Fatalf("one-column copy %q, %v", text, err)
	}
	reject := func() {
		t.Helper()
		if text, err := g.sliceTSV(); !errors.Is(err, errScienceResultChanged) || text != "" {
			t.Fatalf("invalid slice returned %q, %v", text, err)
		}
	}
	g.stale = true
	reject()
	g.stale = false
	g.page.Stale = true
	reject()
	g.page.Stale = false
	g.page.Rows[3] = g.page.Rows[3][:1]
	reject()
	g.restoreSlice()
	reject()
}
