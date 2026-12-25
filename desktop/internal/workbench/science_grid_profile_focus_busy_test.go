package workbench

import (
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestScienceGridProfileHeaderBusyFocus(t *testing.T) {
	for _, target := range []string{"frozen", "body", "header"} {
		t.Run(target, func(t *testing.T) {
			f := scoreAnalysisGrid(i18n.English, false)
			g, s := &f.tab.grid, &f.app.project.science
			if target == "frozen" {
				g.toggleFrozenRow(1)
			}
			// The normal analysis fixture runs every paint idle. A real
			// columnProfile keeps the session busy until its reply arrives.
			f.page = ui.NewPage(ui.PageConfig{Theme: &f.app.theme, View: func(c ui.C) {
				f.app.scienceGridPage(c, g, s.busy, func(req datasession.Request) {
					f.sent = append(f.sent, req)
					s.busy = true
				})
			}})
			d := f.driver(t)
			if target == "header" {
				profileHeaderMenu(t, d, g, 2)
			} else {
				cell, ok := g.cellRect(1, 2)
				if !ok {
					t.Fatal("expected a visible score")
				}
				if err := d.Click(center(cell).X, center(cell).Y); err != nil {
					t.Fatal(err)
				}
				analysisPaint(t, d)
				if err := d.Key(gfx.KeyF10, ui.Ctrl|ui.Shift); err != nil {
					t.Fatal(err)
				}
				analysisPaint(t, d)
			}
			menu := g.cells.menu
			if menu == nil || !menu.open || menu.column != 2 || menu.row >= 0 || menu.focus.IsZero() {
				t.Fatal("no score header menu")
			}
			if target == "frozen" && menu.focus != g.frozenCells.At(2) || target == "body" && menu.focus != g.state.Rows().At(1) {
				t.Fatal("wrong originating cell")
			}
			analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.analysis.summary"))
			if !s.busy || !g.overview.open || len(f.sent) != 1 || f.sent[0].Op != "columnProfile" || f.sent[0].ProfileColumn != 2 {
				t.Fatal("summary did not start a single pending read")
			}
			if err := d.Key(gfx.KeyEscape, 0); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
			analysisPaint(t, d)
			if !s.busy || g.overview.open || g.cells.menu != nil || d.Snapshot().Focused != menu.focus {
				t.Fatalf("Escape during the read returned focus to %v, wanted %v", d.Snapshot().Focused, menu.focus)
			}
			s.busy = false
			f.reply(t, d, analysisScoreReply)
			if g.overview.open || g.overview.profile != nil || g.cells.menu != nil || d.Snapshot().Focused != menu.focus || len(f.sent) != 1 {
				t.Fatal("late summary revived a dismissed view or stole focus")
			}
		})
	}
}
