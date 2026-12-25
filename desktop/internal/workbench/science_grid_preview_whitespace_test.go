package workbench

import (
	"testing"

	"github.com/caovc/openide/desktop/internal/i18n"
)

func TestScienceGridPreviewWhitespace(t *testing.T) {
	copied := queryPreviewClipboard(t)
	for _, sas := range []bool{false, true} {
		lang := i18n.English
		if sas {
			lang = i18n.Chinese
		}
		for _, swap := range []bool{false, true} {
			f := gridWhitespaceFixture(lang, sas)
			d := f.driver(t)
			g := &f.tab.grid
			g.startCells(0, 1, false)
			g.extendCells(6, 3)
			g.showGridWhitespace(true)
			if swap {
				g.toggleTranspose()
			} else {
				previewGridSlice(t, g)
			}
			analysisPaint(t, d)
			v := g.slice.view
			row, column := 5, 1
			if swap {
				v, row, column = g.transpose.view, 0, 6
			}
			s := gridPreviewRows{g, v}
			if s.Len() == 0 || s.Cell(row, column) != "East·West" {
				t.Fatalf("missing marks, SAS=%v, transpose=%v", sas, swap)
			}
			for i, expected := range []string{g.missing, "\"\"", "·", "NA", "\"⟨NA⟩\""} {
				if sas && (i == 1 || i == 2) {
					expected = g.missing
				}
				r, c := i, 1
				if swap {
					r, c = 0, i+1
				}
				if got := s.Cell(r, c); got != expected {
					t.Fatalf("raw empty string, space or missing label at %d became %q, wanted %q", i, got, expected)
				}
			}
			previewGridClick(t, d, v, row, column)
			*copied = ""
			analysisClick(t, d, i18n.Shared(lang, "desktop.scienceGrid.copyCell"))
			if *copied != "East West" {
				t.Fatalf("preview markers entered clipboard: %q", *copied)
			}
			raw := i18n.Shared(lang, "desktop.science.grid.whitespace.raw")
			for _, hit := range d.Snapshot().Hits {
				if !hit.IsLabel && hit.Label == raw {
					t.Fatal("preview exposed the underlying selection's inspector")
				}
			}
			analysisClick(t, d, i18n.Shared(lang, "desktop.science.grid.whitespace.hide"))
			if g.markWhitespace || v.whitespace || s.Cell(row, column) != "East West" || v.state.Selected() != row || v.active != column || len(f.sent) != 0 {
				t.Fatal("hiding markers moved a preview cell or reread the table")
			}
		}
	}
}
