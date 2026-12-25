package workbench

import (
	"strconv"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

// Only a read of the current named grid owns its stop button. An initial
// object lookup or a pinned preview may be resolving a different value.
func (tab *scienceTableTab) prepareGridRead(client *datasession.Client, req *datasession.Request) *datasession.Interrupt {
	if tab != nil && tab.page != nil && tab.page == tab.grid.page {
		tab.grid.addColumnPins(req)
	}
	if tab == nil || tab.page == nil || tab.page.Name != req.Name || tab.page.PreviewID != "" {
		return nil
	}
	tab.grid.readInterrupt = client.PrepareInterrupt(req)
	return tab.grid.readInterrupt
}

// An interrupted read leaves the accepted page and all query controls alone.
// In particular it must not open the console, activate a hidden tab or let a
// partial result mark an old page current.
func (a *App) finishGridRead(p *project, tab *scienceTableTab, handle *datasession.Interrupt, interrupted bool) bool {
	if tab == nil || handle == nil || tab.grid.readInterrupt != handle {
		return false
	}
	g := &tab.grid
	g.readInterrupt = nil
	if !interrupted {
		return false
	}
	if p.science.tables.open[tab.member] == tab {
		g.auto.cancel()
		g.refreshFailed = false
		if group := p.terms.bench.GroupOf(tab.member); group != nil && group.Selected == tab.member {
			a.notify(i18n.Shared(a.language(), "desktop.science.interrupted"))
		}
	}
	return true
}

func (a *App) gridInterruptButton(c ui.C, g *scienceGrid) bool {
	p, handle := a.project, g.readInterrupt
	if p == nil || handle == nil || !p.science.busy || p.science.interrupt != handle {
		return false
	}
	stopping := p.science.interrupting
	hint, icon := i18n.Shared(g.language, "desktop.science.interruptHint"), icons.CircleSlash
	if stopping {
		hint, icon = i18n.Shared(g.language, "desktop.science.interrupting"), icons.LoaderCircle
	}
	label := i18n.Shared(g.language, "desktop.science.interrupt")
	s := &p.science
	key := "read-stop/" + strconv.FormatUint(s.rGeneration, 10) + "/" + strconv.FormatUint(s.interruptSerial, 10)
	ui.Row(c.Key(key)).Shrink(0).Children(func() {
		if a.runToolButtonWithHint(c, label, hint, icon, a.colors.Warning, stopping) {
			c.After(func() { a.interruptScience(p, handle, surfaceButton) })
		}
	})
	return true
}
