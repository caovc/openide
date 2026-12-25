package workbench

import (
	"strconv"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
)

// Find searches the text actually returned by the bridge. Missing filters
// can also match R numeric NaN or blanks in a legacy SAS character column.
func TestScienceGridFindRawMissing(t *testing.T) {
	for _, provider := range []string{"R", "SAS"} {
		t.Run(provider, func(t *testing.T) {
			lang := i18n.English
			sas := provider == "SAS"
			columns := []datasession.Column{{Name: "amount", Type: "numeric"}, {Name: "text", Type: "character"}, {Name: "note", Type: "character"}}
			value := "NaN"
			if sas {
				lang, value = i18n.Chinese, "1"
				columns[0].Length, columns[2].Length = 8, 16
			}
			marker := i18n.Shared(lang, "desktop.scienceGrid.missing")
			page := gridQualityPage(columns, [][]*string{
				{nil, nil, nil},
				{&value, new("NA"), &marker},
				{new("2"), new("NaN"), new(" ")},
				{new("3"), new(""), new("")},
				{new("4"), new(" "), new("  ")},
				{new("5"), new("  "), new("NA")},
			})
			f := newAnalysisGrid(page, datasession.Request{}, lang, sas)
			if sas {
				f.app.project.science.provider = &integrations.SAS
			}
			g := &f.tab.grid
			g.showGridWhitespace(true)
			d := f.driver(t)
			if g.Cell(0, 3) != marker || g.Cell(1, 3) != strconv.Quote(marker) || g.Cell(2, 3) != "·" || g.Cell(3, 2) != "\"\"" {
				t.Fatal("expected distinct native missing, literal marker, space, and empty string")
			}
			analysisClick(t, d, i18n.Shared(lang, "desktop.science.grid.find.toggle"))
			analysisClick(t, d, i18n.Shared(lang, "desktop.science.grid.find.whole"))
			type hit struct{ row, column int }
			check := func(text string, want ...hit) {
				t.Helper()
				g.find.field.SetText(text)
				awaitGridFind(t, d, g)
				if g.find.total != len(want) || len(f.sent) != 0 {
					t.Fatalf("query %q matched %d cells and sent %d requests", text, g.find.total, len(f.sent))
				}
				for _, pos := range want {
					if matched, _ := g.findHit(pos.row, pos.column); !matched {
						t.Fatalf("query %q missed %v", text, pos)
					}
				}
			}
			check(marker, hit{1, 3})
			check("NA", hit{1, 2}, hit{5, 3})
			if sas {
				check("NaN", hit{2, 2})
			} else {
				check("NaN", hit{1, 1}, hit{2, 2})
			}
			check(" ", hit{2, 3}, hit{4, 2})
			check("  ", hit{4, 3}, hit{5, 2})
			check("·")
			check("\"\"")
			analysisClick(t, d, i18n.Shared(lang, "desktop.editorFind.regex"))
			check("^$", hit{3, 2}, hit{3, 3})
		})
	}
}
