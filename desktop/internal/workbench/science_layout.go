package workbench

import (
	"context"
	"slices"
	"strconv"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/desktop/internal/sciencework"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// Every pane has its own native stripe placement. Tabs mirror neighbours
// in that zone, so a move never duplicates a console or loses its draft.
type scienceLayout struct {
	initialized                                     bool
	rStartQueued, rStartAttempted, rLanguageWaiting bool
	profile                                         *integrations.Provider
	base                                            scienceProfileRecord
	baseClosed                                      []string
	sizes                                           scienceProfileSizes
	menu                                            string
	expanded                                        string
	// work is the R script or notebook preset. Empty means script.
	// SAS layouts ignore it. The two R presets keep separate saved files.
	work string
}

var scienceTools = []string{itemScience, itemScienceLog, itemScienceHistory, itemScienceVariables, itemSciencePackages, itemSciencePlots, itemScienceViewer, itemScienceHelp}
var defaultScienceTools = []string{itemScienceVariables, itemSciencePlots, itemScience}

func isScienceItem(id string) bool { return slices.Contains(scienceTools, id) }

func (c *chromeState) isScienceDefault(id string) bool {
	return slices.Contains(c.scienceDefaults, id)
}

// The same window can open another local project without reloading chrome.
// Discard just the panes it opened on detection, preserving subsequent edits.
func (c *chromeState) clearScienceDefaults() {
	if len(c.scienceDefaults) == 0 {
		return
	}
	layout := c.layout
	layout.Open = slices.DeleteFunc(slices.Clone(layout.Open), c.isScienceDefault)
	c.scienceDefaults = nil
	c.apply(layout)
}

func (c *chromeState) rememberScienceAction(action core.ChromeAction) {
	if action == core.ResetChrome() {
		c.scienceDefaults, c.closedScience = nil, nil
		return
	}
	// A moved default is now an explicit placement. A replaced one is no
	// longer temporary, even if its user later opens it again by hand.
	c.scienceDefaults = slices.DeleteFunc(c.scienceDefaults, func(id string) bool {
		i := catalogIndex[id]
		return !c.isOpen(i) || c.zoneOf(i) != catalog[i].zone
	})
	// Only a direct close opts out. Opening a terminal in the console's
	// slot, for example, should not disable the console in other projects.
	for _, id := range scienceTools {
		if action != core.ToggleChrome(id) && action != core.SetChromeOpen(id, false) && action != core.SetChromeOpen(id, true) {
			continue
		}
		for _, pane := range defaultScienceTools {
			if catalog[catalogIndex[pane]].zone != catalog[catalogIndex[id]].zone {
				continue
			}
			at := slices.Index(c.closedScience, pane)
			if c.isOpen(catalogIndex[id]) {
				if at >= 0 {
					c.closedScience = slices.Delete(c.closedScience, at, at+1)
				}
			} else if at < 0 {
				c.closedScience = append(c.closedScience, pane)
			}
			return
		}
	}
}

func (a *App) detectScienceProject(p *project) {
	if p.standalone || p.remote != nil {
		return
	}
	if provider := a.preferredScienceProfile(p); provider != nil {
		p.scienceLayout.work = a.preferredScienceWork(p)
		if a.loadScienceProfile(p, provider, false) {
			return
		}
		p.scienceLayout.work = ""
	}
	root := p.root
	a.background(p, 0, func(ctx context.Context) func(*App) {
		provider := integrations.AnalysisProfile(root)
		if provider == nil || ctx.Err() != nil {
			return nil
		}
		return func(a *App) {
			if p != a.project || p.scienceLayout.initialized {
				return
			}
			if provider == &integrations.SAS {
				a.loadScienceProfile(p, provider, false)
				return
			}
			a.ensureScienceLayout(p)
		}
	})
}

func (a *App) ensureScienceLayout(p *project) {
	if p == nil || p != a.project || p.standalone || p.remote != nil || p.scienceLayout.initialized {
		return
	}
	defer a.queueScienceRStart(p)
	provider := p.scienceProfile()
	if record, ok := a.loadScienceProfileRecord(p, provider); ok && a.installScienceProfile(p, provider, record) {
		return
	}
	if provider == &integrations.SAS && a.loadScienceProfile(p, provider, false) {
		return
	}
	p.scienceLayout.initialized = true
	// A saved Results or Help pane only occupies its own slot. Refill the
	// other default slots without disturbing moved, hidden or closed panes.
	for _, id := range defaultScienceTools {
		idx := catalogIndex[id]
		if a.chrome.isOpen(idx) || a.chrome.zoneOf(idx) != catalog[idx].zone ||
			a.chrome.isHidden(idx) || slices.Contains(a.chrome.closedScience, id) {
			continue
		}
		// Check the kernel layout, which also remembers remote panels such
		// as Ports that are not visible in a local project's slots.
		at := a.chrome.zoneOf(catalogIndex[id])
		occupied := slices.ContainsFunc(a.chrome.layout.Open, func(other string) bool {
			i, known := a.chrome.index[other]
			return known && a.chrome.zoneOf(i) == at
		})
		if !occupied && a.applyChrome(core.SetChromeOpen(id, true)) {
			a.chrome.scienceDefaults = append(a.chrome.scienceDefaults, id)
		}
	}
}

func (a *App) restoreScienceLayout(p *project) {
	if !a.canSwitchScienceProfile(p) {
		return
	}
	// The first detected R workspace may still be borrowing the ordinary
	// layout. Keep explicit resets in a profile regardless of the entry point.
	provider := p.scienceProfile()
	if p.scienceLayout.profile == nil {
		a.switchScienceProfile(p, provider)
	}
	if p.scienceLayout.profile == provider && a.installScienceProfile(p, provider, a.defaultScienceWorkRecord(p, provider)) {
		a.saveCurrentScienceProfile(p)
	}
}

func (a *App) selectScienceTool(p *project, id string) {
	if p == nil || p != a.project || p.remote != nil || p.standalone {
		return
	}
	a.ensureScienceLayout(p)
	if !scienceProfileSupports(p.scienceProfile(), id) {
		return
	}
	if p.scienceLayout.expanded != "" {
		p.scienceLayout.expanded = id
	}
	a.openToolWindow(id)
	if i := slices.Index(a.chrome.scienceDefaults, id); i >= 0 {
		a.chrome.scienceDefaults = slices.Delete(a.chrome.scienceDefaults, i, i+1)
		a.saveChrome()
	}
	s := &p.science
	if p.scienceProfile() != s.active() {
		return
	}
	if id == itemScience {
		s.panels.focusConsole = true
	}
	if id == itemSciencePackages && s.active().Packages && s.packages == nil && !s.busy {
		a.sendScience(p, datasession.Request{Op: "packages"})
	}
}

func (a *App) scienceHeader(c ui.C, p *project, id string) {
	// Measure the room beside the shell's hide button for every pane.
	// Without a container even a wide console takes the overflow path.
	ui.Container(c.Part("controls")).Row().Grow(1).Basis(0).MinWidth(0).Height(panelHeaderHeight).
		Items(ui.Center).Gap(shellHeaderGap).Children(func() { a.scienceHeaderControls(c, p, id) })
}

type scienceHeaderFit struct {
	compact, picker, iconOnly bool
	status, statusHint        string
	color                     gfx.Color
	buttons                   []scienceHeaderButton
}

// Budget for real tab labels, including the language and any science panes
// moved into this dock. The shell has already reserved its own Hide button.
// Collapse the status text before moving tabs or session actions to menus.
func (a *App) fitScienceHeader(c ui.C, p *project, id string, labels []string, selected int, reopen bool) scienceHeaderFit {
	const action = shellHideSize + shellHeaderGap
	const indicator = 13 + 2*4 // circle and the compact row's two gaps
	var fit scienceHeaderFit
	var tabs float32
	for _, label := range labels {
		tabs += c.Canvas().TextWidth(label, a.theme.Metrics.FontSizeM) + 2*toolTabPad + 3
	}
	fixed := float32(2 * action)     // Expand and More
	extra := float32(shellHeaderGap) // flexible space after the tabs
	if reopen {
		fixed += action
	}
	if id == itemScience {
		fit.status, fit.color = a.scienceSessionStatus(p)
		fit.compact = !c.AtLeast(ui.Width(sciencework.ConsoleActionsMinWidth))
		if fit.status != "" {
			extra = indicator
		}
		if !fit.compact {
			fit.buttons = a.scienceSessionButtons(p)
			fixed += float32(len(fit.buttons) * action)
			// Leave enough room for the current pane's name and picker arrow
			// even when Run, Debug, Interrupt, Restart and Stop all appear.
			title := min(tabs, c.Canvas().TextWidth(labels[selected], a.theme.Metrics.FontSizeM)+44)
			fit.compact = !c.AtLeast(ui.Width(fixed + title + extra))
		}
	} else {
		fit.compact = !c.AtLeast(ui.Width(176))
	}
	if fit.compact {
		fixed = action // only More
		fit.buttons = nil
	}
	fit.picker = len(labels) > 1 && !c.AtLeast(ui.Width(fixed+tabs+extra))
	if fit.status != "" {
		status := c.Canvas().TextWidth(fit.status, a.theme.Metrics.FontSizeS) + 13 + 3*shellHeaderGap + 1
		fit.iconOnly = fit.picker || !c.AtLeast(ui.Width(fixed+tabs+status))
		// A stop can change files on every step. Spend spare width on
		// the location only after the tabs, controls and status fit.
		if a.sharedConsoleStop(p) && p.debug.currentRFrame() {
			if place := a.debugConsoleFrameLocation(p, p.debug.vars.frame); place != "" {
				owner := a.text.Debug.Paused
				if p.debug.vars.frame > 0 {
					owner = i18n.SharedFormat(a.language(), "desktop.science.debug.session.frameButton", map[string]string{"number": strconv.Itoa(p.debug.vars.frame + 1)})
				}
				detail := " · " + owner + " · " + place
				if !fit.iconOnly && c.AtLeast(ui.Width(fixed+tabs+status+c.Canvas().TextWidth(detail, a.theme.Metrics.FontSizeS))) {
					fit.status += detail
				} else {
					fit.statusHint = fit.status + detail
				}
			}
		}
	}
	return fit
}

func (a *App) scienceHeaderControls(c ui.C, p *project, id string) {
	lang := a.language()
	index := catalogIndex[id]
	at := a.chrome.zoneOf(index)
	var peers, labels []string
	for _, other := range a.chrome.items[at] {
		it := a.chrome.catalog[other]
		if !scienceProfileSupports(p.scienceProfile(), it.id) {
			continue
		}
		if isScienceItem(it.id) {
			peers = append(peers, it.id)
			labels = append(labels, a.toolTitle(it))
		}
	}
	if !slices.Contains(peers, id) {
		peers = append(peers, id)
		labels = append(labels, a.toolTitle(a.chrome.catalog[index]))
	}
	selected := slices.Index(peers, id)
	reopen := id == itemScienceVariables && p.scienceProfile() == p.science.active() && p.science.tables.recent != nil
	fit := a.fitScienceHeader(c, p, id, labels, selected, reopen)
	compact, picker := fit.compact, fit.picker
	narrowConsole := id == itemScience && compact
	contents := func() {
		if picker {
			title := labels[selected]
			if ui.Select(c.Part("tabs"), &selected, indexRange(len(labels)), func(i int) string { return labels[i] }).
				Label(title).Height(shellHideSize).Grow(1).Basis(0).MinWidth(0).EllipsisTooltip(true).Changed() {
				c.After(func() { a.selectScienceTool(p, peers[selected]) })
			}
		} else {
			a.toolTabsWith(c.Part("tabs"), selected, labels, func(i int) { a.selectScienceTool(p, peers[i]) })
		}
		if fit.status != "" {
			a.scienceSessionIndicator(c, fit.status, fit.statusHint, fit.color, fit.iconOnly)
		}
		if !picker {
			ui.Spacer(c)
		}
	}
	if fit.iconOnly {
		ui.Row(c.Part("current")).Grow(1).Basis(0).MinWidth(0).Height(shellHideSize).Items(ui.Center).Gap(4).Children(contents)
	} else {
		contents()
	}
	a.scienceSessionActions(c, p, fit.buttons)
	if reopen && !compact {
		if _, clicked := a.toolIconButton(c.Part("table"), i18n.Shared(lang, "desktop.science.reopenTable"), icons.History, false, false); clicked {
			c.After(func() { a.openScienceTable(p) })
		}
	}
	l := &p.scienceLayout
	expanded := l.expanded == id
	icon, label := icons.Maximize2, i18n.Shared(lang, "desktop.science.maximize")
	if expanded {
		icon, label = icons.Minimize2, i18n.Shared(lang, "desktop.science.restorePane")
	}
	toggleExpanded := func() {
		c.After(func() {
			if expanded {
				l.expanded = ""
			} else {
				l.expanded = id
			}
		})
	}
	if !compact {
		if _, clicked := a.toolIconButton(c.Part("expand"), label, icon, expanded, false); clicked {
			toggleExpanded()
		}
	}
	menuOpen := l.menu == id
	anchor, clicked := a.toolIconButton(c.Part("options"), i18n.Shared(lang, "desktop.science.panelOptions"), icons.Ellipsis, menuOpen, false)
	if clicked {
		menuOpen = !menuOpen
		l.menu = id
	}
	if menuOpen {
		scope := c.Part("menu")
		if narrowConsole {
			key := "console-menu"
			paused := a.hasPausedRDebugger(p) || a.sharedConsoleStop(p)
			if shown, ok := a.debugMenuSelection(p); ok {
				key += "/" + shown.controlKey()
				paused = true
			}
			scope = bindActionTarget(c, "console-menu", scienceSessionTarget{p.science.client, scienceSessionKey(p, key, paused)})
		}
		ui.Menu(scope, anchor, &menuOpen, func(menu *ui.MenuItems) {
			if narrowConsole {
				// The console can be docked halfway up a narrow sidebar.
				// Flipping a tall menu above the anchor can put the first
				// command under the window caption buttons. Open alongside
				// the panel and keep the session list in its own submenu.
				menu.Beside()
				if fit.statusHint != "" {
					menu.Label(fit.statusHint)
				} else if fit.status != "" {
					menu.Label(fit.status)
				}
				a.scienceSessionMenu(c, menu, p)
			}
			if compact {
				if reopen && menu.Item(i18n.Shared(lang, "desktop.science.reopenTable")).Icon(icons.History).Clicked() {
					c.After(func() { a.openScienceTable(p) })
				}
				if menu.Item(label).Icon(icon).Clicked() {
					toggleExpanded()
				}
				menu.Separator()
			}
			if id == itemScience && p.science.active() == &integrations.R && p.scienceProfile() == &integrations.R {
				if narrowConsole {
					menu.Sub(i18n.Shared(lang, "desktop.science.session.menu"), func(sub *ui.MenuItems) {
						a.scienceRSessionMenu(c, sub, p)
					})
				} else {
					a.scienceRSessionMenu(c, menu, p)
				}
				menu.Separator()
				a.sciencePipeMenu(c, menu)
				menu.Separator()
			}
			a.stripeMoveMenu(c, menu, index, at)
			menu.Separator()
			if menu.Item(i18n.Shared(lang, "desktop.science.restoreLayout")).Disabled(!a.canSwitchScienceProfile(p)).Clicked() {
				c.After(func() { a.restoreScienceLayout(p) })
			}
			if menu.Item(i18n.Shared(lang, "desktop.science.install")).Clicked() {
				c.After(func() { a.openPluginSettings(surfaceButton) })
			}
		})
	}
	if l.menu == id && !menuOpen {
		if id == itemScience {
			p.science.stopRDiscovery()
		}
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
