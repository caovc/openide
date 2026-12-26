package workbench

import (
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func previewNestedField(t *testing.T, g *scienceGrid, d *app.Driver, swap bool) *gridPreviewTable {
	t.Helper()
	g.closeDetail()
	if swap {
		// Place the second loaded field before the first. With ColumnOffset=1
		// it is still the third source column, even in the first preview row.
		g.toggleFrozenColumn(2)
		analysisPaint(t, d)
		g.startCells(0, 2, false)
		g.extendCells(2, 1)
		g.toggleTranspose()
		if !g.transpose.on || g.transpose.order == nil || g.transpose.order.position(g.transpose.colFirst, 0) != 3 {
			t.Fatal("missing reordered columns")
		}
	} else {
		g.slice.open = true
		g.slice.draft.SetText("1-3 | 3")
		if issue := g.applyLoadedSlice(); issue != "" {
			t.Fatal(issue)
		}
	}
	analysisPaint(t, d)
	v := g.slice.view
	if swap {
		v = g.transpose.view
	}
	if v == nil {
		t.Fatal("missing preview")
	}
	previewGridClick(t, d, v, 0, 1)
	return v
}

func TestScienceGridPreviewNested(t *testing.T) {
	for _, tc := range []struct {
		name string
		lang i18n.Language
		swap bool
	}{
		{"slice", i18n.English, false}, {"transpose", i18n.Chinese, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := nestedAnalysisGrid(t, tc.lang, tc.swap)
			g := &f.tab.grid
			copied := queryPreviewClipboard(t)
			d := f.driver(t)
			v := previewNestedField(t, g, d, tc.swap)
			label := func(id string) string { return i18n.Shared(tc.lang, id) }
			copyLabel := label("desktop.science.grid.preview.copySummary")
			inspect := label("desktop.science.grid.preview.openSummary")
			hint := label("desktop.science.grid.preview.summaryOnly")
			if inspect == "" || copyLabel == "" || hint == "" {
				t.Fatal("missing summary translations")
			}
			if gridScrollHit(t, d, inspect).Hint != hint {
				t.Fatal("inspector does not explain the summary")
			}
			forbidOriginal := func() {
				t.Helper()
				for _, hit := range d.Snapshot().Hits {
					switch hit.Label {
					case label("desktop.science.grid.preview.openValue"), label("desktop.science.grid.preview.copyOriginal"), label("desktop.scienceGrid.copyCell"):
						t.Fatalf("summary presented as a complete value: %s", hit.Label)
					}
				}
			}
			forbidOriginal()
			analysisClick(t, d, copyLabel)
			if *copied != "list [3]" {
				t.Fatalf("preview copied %q", *copied)
			}
			analysisClick(t, d, label("desktop.scienceGrid.actions"))
			forbidOriginal()
			var menu gfx.Hit
			for _, hit := range d.Snapshot().Hits {
				if hit.Role == gfx.RoleMenuItem && !hit.IsLabel && hit.Label == copyLabel {
					menu = hit
					break
				}
			}
			if menu.ID.IsZero() || menu.Disabled {
				t.Fatal("missing summary copy in the toolbar menu")
			}
			*copied = ""
			at := center(menu.Bounds)
			if err := d.Click(at.X, at.Y); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
			if *copied != "list [3]" {
				t.Fatalf("toolbar copied %q", *copied)
			}
			if tc.swap {
				previewGridClick(t, d, v, 0, 1)
				if err := d.Key(gfx.KeyEnter, 0); err != nil {
					t.Fatal(err)
				}
				analysisPaint(t, d)
			} else {
				analysisClick(t, d, inspect)
			}
			panel := g.previewDetail
			want := i18n.SharedFormat(tc.lang, "desktop.science.grid.compare.location", map[string]string{"row": "1", "column": "3"})
			if panel == nil || panel.location != want || panel.field != "visits" || strings.Join(panel.lines, "\n") != "list [3]" {
				t.Fatalf("wrong nested field or source coordinates: %+v", panel)
			}
			forbidOriginal()
			// The footer is still mounted behind the modal and offers a
			// button with the same label. Use the focused modal action.
			snap := d.Snapshot()
			var button gfx.Hit
			for _, hit := range snap.Hits {
				if !hit.IsLabel && hit.ID == snap.Focused && hit.Label == copyLabel {
					button = hit
					break
				}
			}
			if button.ID.IsZero() || button.Disabled {
				t.Fatal("summary dialog did not focus its copy button")
			}
			notice := false
			for _, hit := range snap.Hits {
				if !hit.IsLabel && hit.Label == hint && hit.Layer == button.Layer && hit.Scope == button.Scope {
					notice = true
					break
				}
			}
			if !notice {
				t.Fatal("missing summary notice inside the dialog")
			}
			*copied = ""
			at = center(button.Bounds)
			if err := d.Click(at.X, at.Y); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
			if *copied != "list [3]" || len(f.sent) != 0 {
				t.Fatalf("summary copied %q or requested a drill", *copied)
			}
			if err := d.Key(gfx.KeyEscape, 0); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
			if g.previewDetail != nil || v.state.Selected() != 0 || v.active != 1 || d.Snapshot().Focused != v.state.Rows().At(0) {
				t.Fatal("lost preview cursor")
			}
			if tc.swap {
				// Returning to an ordinary field must also restore the ordinary action.
				previewGridClick(t, d, v, 1, 1)
				analysisClick(t, d, label("desktop.scienceGrid.copyCell"))
				if *copied != "11" {
					t.Fatalf("id was replaced by a summary: %q", *copied)
				}
				return
			}
			previewGridClick(t, d, v, 1, 1)
			if err := d.Chord(ui.Primary, "c"); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
			if *copied != "NULL" {
				t.Fatalf("returned NULL text became unavailable: %q", *copied)
			}
		})
	}
}

func TestScienceGridNestedCopyActions(t *testing.T) {
	f := nestedAnalysisGrid(t, i18n.English, false)
	g := &f.tab.grid
	g.closeDetail()
	d := f.driver(t)
	copied := queryPreviewClipboard(t)
	check := func() {
		t.Helper()
		*copied = ""
		label := i18n.Shared(g.language, "desktop.science.grid.preview.copySummary")
		analysisClick(t, d, label)
		if *copied != "list [3]" || len(f.sent) != 0 {
			t.Fatalf("copied %q or requested a nested value", *copied)
		}
	}
	analysisClick(t, d, i18n.Shared(g.language, "desktop.scienceGrid.actions"))
	check()
	// The right-click target can differ from the active end of a selection.
	g.startCells(0, 2, false)
	g.extendCells(1, 1)
	analysisPaint(t, d)
	cell, ok := g.cellRect(0, 2)
	if !ok {
		t.Fatal("missing nested cell")
	}
	at := center(cell)
	if err := d.ClickButton(at.X, at.Y, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	analysisPaint(t, d)
	check()
}
