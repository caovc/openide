package workbench

import (
	"strconv"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

// Consume only the local fence mask. Source and matching summaries may use
// different fences and require explicit source positions to locate records.
func (g *scienceGrid) loadedOutlierCount() int {
	p := g.currentLoadedProfile()
	if p == nil || !p.fences || p.mode != gridProfileNumbers || len(p.marked) != p.rows || len(p.outside) > p.valid {
		return 0
	}
	return len(p.outside)
}

func (g *scienceGrid) selectLoadedOutliers() bool {
	n := g.loadedOutlierCount()
	if n == 0 {
		return false
	}
	p := g.overview.profile
	rows := make([]int, 0, n)
	for r, marked := range p.marked {
		if !marked {
			continue
		}
		row := g.page.Rows[r]
		if len(rows) >= n || p.local >= len(row) || row[p.local] == nil || *row[p.local] != p.outside[len(rows)] {
			return false
		}
		rows = append(rows, r)
	}
	if len(rows) != n {
		return false
	}
	g.commitOverviewSelection(rows[0], p.local+1, rows)
	return true
}

func gridSelectOutliersLabel(lang i18n.Language, count int) string {
	return i18n.SharedFormat(lang, "desktop.science.grid.profile.selectOutliers", map[string]string{"count": strconv.Itoa(count)})
}

func (a *App) gridSelectOutliers(c ui.C, g *scienceGrid, busy bool) bool {
	n := g.loadedOutlierCount()
	if n == 0 {
		return false
	}
	hint := i18n.SharedFormat(g.language, "desktop.science.grid.profile.outliersHint", map[string]string{
		"column": strconv.Itoa(g.overview.profile.absolute),
	})
	button := ui.Button(c.Part("select-outliers"), gridSelectOutliersLabel(g.language, n)).Small().Ghost().FillWidth().Shrink(0).Tooltip(hint).Disabled(busy || g.open)
	if c.Bounds().Width < 245 {
		button.Children(func() {
			caption := i18n.SharedFormat(g.language, "desktop.science.grid.analysis.outliers", map[string]string{"count": strconv.Itoa(n)})
			ui.Icon(c, icons.ListChecks).Size(14, 14).Shrink(0)
			ui.Text(c, caption).MinWidth(0).Shrink(1).Ellipsis().EllipsisTooltip(true)
		})
	} else {
		button.Icon(icons.ListChecks)
	}
	return !busy && !g.open && button.Clicked()
}
