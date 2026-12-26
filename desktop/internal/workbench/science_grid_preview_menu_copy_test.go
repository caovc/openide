package workbench

import (
	"testing"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestScienceGridPreviewMenuCopy(t *testing.T) {
	copied := queryPreviewClipboard(t)
	for _, swap := range []bool{false, true} {
		f := gridPreviewFixture(12, 6, i18n.English, false)
		g := &f.tab.grid
		g.startCells(0, 1, false)
		g.extendCells(4, 4)
		d := f.driver(t)
		if swap {
			g.toggleTranspose()
		} else {
			previewGridSlice(t, g)
		}
		analysisPaint(t, d)
		v := g.slice.view
		if swap {
			v = g.transpose.view
		}
		check := func(row, col int, missing bool, want string, selection bool) {
			t.Helper()
			if swap {
				row, col = col-1, row+1
			}
			previewGridClick(t, d, v, row, col)
			*copied = "unchanged"
			keys, action := ui.Primary|ui.Shift, i18n.Shared(g.language, "desktop.scienceGrid.copyCell")
			if selection {
				keys, action = ui.Primary, i18n.Shared(g.language, "desktop.science.grid.copySelection")
			}
			if err := d.Chord(keys, "c"); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
			if *copied != want {
				t.Fatalf("shortcut copied %q, wanted %q", *copied, want)
			}
			*copied = "unchanged"
			analysisClick(t, d, i18n.Shared(g.language, "desktop.scienceGrid.actions"))
			for _, h := range d.Snapshot().Hits {
				if h.Role != gfx.RoleMenuItem || h.IsLabel || h.Label != action {
					continue
				}
				if h.Disabled != missing {
					t.Fatalf("copy enabled state disagrees with missing=%v", missing)
				}
				if missing {
					if err := d.Key(gfx.KeyEscape, 0); err != nil {
						t.Fatal(err)
					}
				} else {
					at := center(h.Bounds)
					if err := d.Click(at.X, at.Y); err != nil {
						t.Fatal(err)
					}
				}
				analysisPaint(t, d)
				if *copied != want || len(f.sent) != 0 || v.active != col || v.state.Selected() != row {
					t.Fatalf("toolbar copied %q, wanted %q", *copied, want)
				}
				return
			}
			t.Fatalf("missing toolbar menu item %q", action)
		}
		check(2, 2, false, "100.03125", false)
		check(3, 2, true, "unchanged", false)
		check(4, 3, false, "", false)
		if !swap {
			check(2, 2, false, "100.03125", true)
			check(3, 2, true, "unchanged", true)
			check(4, 3, false, "", true)
			analysisClick(t, d, i18n.Shared(g.language, "desktop.scienceGrid.actions"))
			for _, label := range []string{
				i18n.Shared(g.language, "desktop.scienceGrid.copy"), i18n.Shared(g.language, "desktop.science.grid.selectPage"),
				i18n.Shared(g.language, "desktop.science.grid.compare.title"), i18n.Shared(g.language, "desktop.science.grid.transpose.swap"),
			} {
				if !gridScrollHit(t, d, label).Disabled {
					t.Fatalf("slice unexpectedly enabled underlying grid action %q", label)
				}
			}
		}
	}
}
