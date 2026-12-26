package workbench

import (
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

type gridProfileSelection struct {
	first, end, count int
}

// A source or matched profile may cover the same number of rows but use
// different values, precision or ordering. Only the loaded view is local.
func (g *scienceGrid) currentLoadedProfile() *gridProfileView {
	p := g.overview.profile
	if !g.overview.open || p == nil || p.gridColumnProfile == nil || p.scope != gridProfileScopeLoaded ||
		p.remote != nil || p.loading || p.failed || p.unavailable || p.incomplete || p.nested || p.valid <= 0 ||
		g.page == nil || g.stale || g.page.Stale || g.scrollPending() || p.loadedPage != g.page || p.loadedSAS != g.overview.sas ||
		p.rows != g.Len() || p.column != p.local || p.local < 0 || p.local >= len(g.page.Columns) ||
		p.absolute != g.page.ColumnOffset+p.local+1 || p.field != g.page.Columns[p.local] {
		return nil
	}
	return p
}

// Resolve only the displayed bins here. A repaint never scans the data.
func (g *scienceGrid) loadedProfileSelection() (gridProfileSelection, bool) {
	p := g.currentLoadedProfile()
	if p == nil {
		return gridProfileSelection{}, false
	}
	bins, first := p.choiceBins()
	end := first + 1
	if p.span != nil {
		first, end = p.span.first, p.span.end
	}
	if first < 0 || first >= end || end > len(bins) ||
		p.mode != gridProfileNumbers && (p.mode != gridProfileValues || end != first+1) {
		return gridProfileSelection{}, false
	}
	count := 0
	for _, bin := range bins[first:end] {
		if bin.truncated || bin.others != 0 || bin.count < 0 || bin.count > p.rows-count {
			return gridProfileSelection{}, false
		}
		count += bin.count
	}
	return gridProfileSelection{first, end, count}, true
}

// Revisit one column only on confirmation. Use the original endpoints
// and category text, never the shortened captions or formatted cells.
func (g *scienceGrid) selectLoadedProfile() bool {
	selection, ok := g.loadedProfileSelection()
	if !ok || selection.count == 0 {
		return false
	}
	p := g.overview.profile
	bins, _ := p.choiceBins()
	rows := g.matchProfileRows(p.local+1, p.loadedSAS, nil, bins, selection)
	if len(rows) == 0 {
		return false
	}
	g.commitOverviewSelection(rows[0], p.local+1, rows)
	return true
}

// An overview covers all loaded rows. An aggregate bar covers only the
// selection captured for that chart, even when an identical value is visible
// elsewhere. Both use the same open upper boundary except in the final bin.
func (g *scienceGrid) matchProfileRows(column int, sas bool, scope []int, bins []gridProfileBin, selection gridProfileSelection) []int {
	bin := bins[selection.first]
	upper := bins[selection.end-1].upper
	inclusive := selection.end == len(bins)
	field := gridField(g.page, column)
	mode := gridProfileModeOf(field)
	missing := gridMissingFor(field, sas)
	integer64 := strings.EqualFold(field.Type, "integer64")
	n := g.Len()
	if scope != nil {
		n = len(scope)
	}
	if selection.count <= 0 || selection.count > n {
		return nil
	}
	rows := make([]int, 0, selection.count)
	for i := range n {
		r := i
		if scope != nil {
			r = scope[i]
		}
		value, present := gridFieldValue(g.page, r, column)
		if !present {
			return nil
		}
		if missing.matches(value) {
			continue
		}
		if mode == gridProfileNumbers {
			n, valid := gridProfileFinite(*value, integer64)
			if !valid || n < bin.lower || n > upper || !inclusive && n == upper {
				continue
			}
		} else if *value != bin.value {
			continue
		}
		rows = append(rows, r)
	}
	if len(rows) != selection.count {
		return nil
	}
	return rows
}

func gridProfileSelectLabel(lang i18n.Language, count int) string {
	return i18n.SharedFormat(lang, "desktop.science.grid.profile.selectLoaded", map[string]string{"count": strconv.Itoa(count)})
}

func (a *App) gridProfileSelectLoaded(c ui.C, g *scienceGrid, busy bool) {
	selection, ok := g.loadedProfileSelection()
	if !ok {
		return
	}
	label := gridProfileSelectLabel(g.language, selection.count)
	hint := i18n.SharedFormat(g.language, "desktop.science.grid.profile.selectHint", map[string]string{
		"column": strconv.Itoa(g.overview.profile.absolute),
	})
	disabled := busy || g.open || selection.count == 0
	button := ui.Button(c, label).Small().Outline().FillWidth().Shrink(0).Tooltip(hint).Disabled(disabled)
	if c.Bounds().Width < 245 {
		button.Children(func() {
			caption := i18n.SharedFormat(g.language, "desktop.science.grid.profile.selectShort", map[string]string{"count": strconv.Itoa(selection.count)})
			ui.Icon(c, icons.ListChecks).Size(14, 14).Shrink(0)
			ui.Text(c, caption).MinWidth(0).Shrink(1).Ellipsis().EllipsisTooltip(true)
		})
	} else {
		button.Icon(icons.ListChecks)
	}
	if !disabled && button.Clicked() && g.selectLoadedProfile() {
		g.focusLoadedRow(c.Canvas(), g.currentRow())
	}
}
