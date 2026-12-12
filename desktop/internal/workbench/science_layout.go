package workbench

import (
	"context"
	"slices"

	"github.com/1lck/Lithe-IDEA/desktop/internal/core"
	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
	"github.com/1lck/Lithe-IDEA/desktop/internal/i18n"
	"github.com/1lck/Lithe-IDEA/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/ui"
)

// Every pane has its own native stripe placement. Tabs mirror neighbours
// in that zone, so a move never duplicates a console or loses its draft.
type scienceLayout struct {
	initialized bool
	menu        string
	expanded    string
}

var scienceTools = []string{itemScience, itemScienceLog, itemScienceVariables, itemSciencePackages, itemSciencePlots, itemScienceViewer, itemScienceHelp}

func isScienceItem(id string) bool { return slices.Contains(scienceTools, id) }

func (a *App) detectScienceProject(p *project) {
	if p.standalone || p.remote != nil {
		return
	}
	root := p.root
	a.background(p, 0, func(ctx context.Context) func(*App) {
		if !integrations.AnalysisFolder(root) || ctx.Err() != nil {
			return nil
		}
		return func(a *App) { a.ensureScienceLayout(p) }
	})
}

func (a *App) ensureScienceLayout(p *project) {
	if p == nil || p != a.project || p.standalone || p.remote != nil || p.scienceLayout.initialized {
		return
	}
	p.scienceLayout.initialized = true
	// Don't undo a saved rearrangement or reopen a panel the user closed.
	for _, id := range scienceTools {
		idx := catalogIndex[id]
		if a.chrome.isOpen(idx) || a.chrome.zoneOf(idx) != catalog[idx].zone || a.chrome.isHidden(idx) {
			return
		}
	}
	for _, id := range []string{itemScienceVariables, itemSciencePlots, itemScience} {
		s, _ := a.chrome.zoneOf(catalogIndex[id]).slot()
		if a.chrome.open[s] < 0 {
			a.openToolWindow(id)
		}
	}
}

func (a *App) restoreScienceLayout(p *project) {
	if p == nil || p != a.project || p.standalone || p.remote != nil {
		return
	}
	p.scienceLayout = scienceLayout{initialized: true}
	for _, id := range scienceTools {
		index := catalogIndex[id]
		target := catalog[index].zone
		if a.chrome.zoneOf(index) != target {
			a.reduceChrome(core.MoveChrome(id, zoneNames[target], ""))
		}
		if a.chrome.isHidden(index) {
			a.reduceChrome(core.SetChromeHidden(id, false))
		}
	}
	a.layout.left, a.layout.right = shellLeftDefault, shellRightDefault
	a.layout.bottom, a.layout.rightLower = 0, shellColumnLowerDefault
	for _, id := range []string{itemProject, itemScienceVariables, itemSciencePlots, itemScience} {
		a.openToolWindow(id)
	}
}

func (a *App) selectScienceTool(p *project, id string) {
	if p == nil || p != a.project || p.remote != nil || p.standalone {
		return
	}
	a.ensureScienceLayout(p)
	if p.scienceLayout.expanded != "" {
		p.scienceLayout.expanded = id
	}
	a.openToolWindow(id)
	s := &p.science
	if id == itemScience {
		s.panels.focusConsole = true
	}
	if id == itemSciencePackages && s.active().Packages && s.packages == nil && !s.busy {
		a.sendScience(p, datasession.Request{Op: "packages"})
	}
}

func (a *App) scienceHeader(c ui.C, p *project, id string) {
	lang := a.language()
	index := catalogIndex[id]
	at := a.chrome.zoneOf(index)
	var peers, labels []string
	for _, other := range a.chrome.items[at] {
		it := a.chrome.catalog[other]
		if isScienceItem(it.id) {
			peers = append(peers, it.id)
			labels = append(labels, it.label(a.text))
		}
	}
	if !slices.Contains(peers, id) {
		peers = append(peers, id)
		labels = append(labels, a.chrome.catalog[index].label(a.text))
	}
	a.toolTabsWith(c.Part("tabs"), slices.Index(peers, id), labels, func(i int) { a.selectScienceTool(p, peers[i]) })
	if id == itemScience {
		a.scienceSessionActions(c.Part("runtime"), p)
	} else {
		ui.Spacer(c)
	}
	if id == itemScienceVariables && p.science.table != nil {
		if _, clicked := a.toolIconButton(c.Part("table"), i18n.Shared(lang, "desktop.science.reopenTable"), icons.LayoutGrid, false, false); clicked {
			c.After(func() { a.openScienceTable(p) })
		}
	}
	l := &p.scienceLayout
	expanded := l.expanded == id
	icon, label := icons.ArrowUpRight, i18n.Shared(lang, "desktop.science.maximize")
	if expanded {
		icon, label = icons.ArrowDownLeft, i18n.Shared(lang, "desktop.science.restorePane")
	}
	if _, clicked := a.toolIconButton(c.Part("expand"), label, icon, expanded, false); clicked {
		c.After(func() {
			if expanded {
				l.expanded = ""
			} else {
				l.expanded = id
			}
		})
	}
	menuOpen := l.menu == id
	anchor, clicked := a.toolIconButton(c.Part("options"), i18n.Shared(lang, "desktop.science.panelOptions"), icons.Ellipsis, menuOpen, false)
	if clicked {
		menuOpen = !menuOpen
		l.menu = id
	}
	if menuOpen {
		ui.Menu(c.Part("menu"), anchor, &menuOpen, func(menu *ui.MenuItems) {
			a.stripeMoveMenu(c, menu, index, at)
			menu.Separator()
			if menu.Item(i18n.Shared(lang, "desktop.science.restoreLayout")).Clicked() {
				c.After(func() { a.restoreScienceLayout(p) })
			}
			if menu.Item(i18n.Shared(lang, "desktop.science.install")).Clicked() {
				c.After(func() { a.openPluginSettings(surfaceButton) })
			}
		})
	}
	if l.menu == id && !menuOpen {
		l.menu = ""
	}
}

// Keep both sidebars full height and place the console directly under the
// editor. Two bottom panels use the workbench's full-width split as usual.
func (a *App) scienceShell(open [slotCount]int) bool {
	if open[slotBottomRight] >= 0 && open[slotBottomLeft] >= 0 {
		return false
	}
	for _, index := range open {
		if index >= 0 && isScienceItem(a.chrome.catalog[index].id) {
			return true
		}
	}
	return false
}
