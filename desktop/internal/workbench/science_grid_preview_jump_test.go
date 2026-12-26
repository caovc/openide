package workbench

import (
	"slices"
	"testing"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestScienceGridPreviewJump(t *testing.T) {
	for _, tc := range []struct {
		name                   string
		lang                   i18n.Language
		width                  int
		swap, dialog, keyboard bool
	}{
		{"slice", i18n.English, 920, false, false, false},
		{"transpose", i18n.Chinese, 300, true, false, true},
		{"dialog", i18n.English, 160, true, true, false},
		{"dialog-key", i18n.Chinese, 320, false, true, true},
		{"slice-first-mount", i18n.English, 160, false, false, true},
		{"dialog-first-mount", i18n.English, 300, false, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := nestedAnalysisGrid(t, tc.lang, tc.swap)
			g := &f.tab.grid
			page, query := g.page, gridQuerySnapshot(g.request)
			d, err := app.NewDriver(ui.Configure(f.page, app.Config{Width: tc.width, Height: 565}), nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(d.Close)
			analysisPaint(t, d)
			v := previewNestedField(t, g, d, tc.swap)
			label := i18n.Shared(tc.lang, "desktop.science.grid.preview.reveal")
			if tc.dialog {
				analysisClick(t, d, i18n.Shared(tc.lang, "desktop.science.grid.preview.openSummary"))
				if g.previewDetail == nil {
					t.Fatal("missing summary dialog")
				}
			}
			if tc.keyboard {
				if err := d.Key(gfx.KeyEnter, gfx.ModifierShift); err != nil {
					t.Fatal(err)
				}
				analysisPaint(t, d)
			} else {
				analysisClick(t, d, label)
			}
			if g.slice.on || g.transpose.on || g.previewDetail != nil || g.currentRow() != 0 || g.active != 2 ||
				g.selected.Len() != 1 || g.page != page || !sameGridQuery(g.request, query) || len(f.sent) != 0 {
				t.Fatalf("failed to reveal source #3: row %d column %d", g.currentRow(), g.active)
			}
			if d.Snapshot().Focused != g.loadedRowFocus(0) {
				t.Fatalf("keyboard focus %v, want grid %v, pending %v", d.Snapshot().Focused, g.loadedRowFocus(0), g.previewFocus)
			}
			if _, _, valid := (gridPreviewRows{g, v}).target(0, 1); valid {
				t.Fatal("closed preview retained a target")
			}
			if level, ok := f.app.gridDrillTarget(g, g.currentRow(), g.active); !ok || level.step.Row != 11 || level.step.Column != 3 {
				t.Fatal("nested source identity lost")
			}
		})
	}
}

func TestScienceGridPreviewJumpHidden(t *testing.T) {
	f := gridPreviewFixture(120, 6, i18n.English, false)
	f.app.project.science.provider = &integrations.SAS
	g := &f.tab.grid
	g.startCells(0, 1, false)
	g.keptColumns = []int{1, 4}
	g.suppressedConstants = []int{3, 6}
	d := f.driver(t)
	g.slice.open = true
	g.slice.draft.SetText("96-98 | 1,3")
	if reason := g.applyLoadedSlice(); reason != "" {
		t.Fatal(reason)
	}
	analysisPaint(t, d)
	v := g.slice.view
	previewGridClick(t, d, v, 1, 2)
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.preview.reveal"))
	if g.slice.on || g.currentRow() != 96 || g.active != 3 || !slices.Equal(g.keptColumns, []int{1, 3, 4}) ||
		!slices.Equal(g.suppressedConstants, []int{6}) || g.state.Scroll.Offset == 0 || len(f.sent) != 0 {
		t.Fatal("the jump did not reveal just the chosen field and record")
	}
}

func TestScienceGridPreviewJumpProjected(t *testing.T) {
	f := projectedPinGrid(i18n.English, false)
	g := &f.tab.grid
	g.frozenRow = g.page.Offset + 1
	d := f.driver(t)
	g.startCells(0, 3, false)
	g.extendCells(1, 4)
	g.toggleTranspose()
	analysisPaint(t, d)
	v := g.transpose.view
	if v == nil || g.transpose.order == nil || g.transpose.order.position(g.transpose.colFirst, 0) != 34 {
		t.Fatal("missing projected field")
	}
	previewGridClick(t, d, v, 0, 1)
	source := gridPreviewRows{g, v}
	pins := g.pinLocals
	g.pinLocals = nil
	if _, _, valid := source.target(0, 1); valid {
		t.Fatal("retired projection remained actionable")
	}
	g.pinLocals = pins
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.preview.reveal"))
	if value, ok := g.currentCell(); !ok || value != "confirmed" || g.active != 3 || g.currentRow() != 0 || g.frozenRow != g.page.Offset+1 || len(f.sent) != 0 {
		t.Fatal("jump lost the projected column or frozen row")
	}
}
