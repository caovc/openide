package workbench

import (
	"context"
	"slices"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
)

// A profile controls the visible tools. The session retains ownership of
// objects, console input, tables and background requests until an explicit
// interpreter change. An unused R layout can start its first session.
func (p *project) scienceProfile() *integrations.Provider {
	if provider := p.scienceLayout.profile; provider != nil {
		return provider
	}
	return p.science.active()
}

func scienceProfileSupports(provider *integrations.Provider, id string) bool {
	return sciencePaneAvailable(provider == &integrations.SAS, id)
}

// The ordinary workspace and the R layout share the R console. Only SAS
// has a separate log, and its reports and graphics live in Results.
func sciencePaneAvailable(sas bool, id string) bool {
	switch id {
	case itemScienceLog:
		return sas
	case itemScienceHistory, itemSciencePlots:
		return !sas
	}
	return true
}

// Older layouts could open a separate R log. Restore the console when
// possible, letting an existing tab in its slot keep priority during Core
// normalization. Never mutate a stored layout or open a deliberately closed dock.
func restoreRConsole(layout core.ChromeLayout) core.ChromeLayout {
	if !slices.Contains(layout.Open, itemScienceLog) {
		return layout
	}
	layout.Open = slices.DeleteFunc(slices.Clone(layout.Open), func(id string) bool { return id == itemScienceLog })
	if !slices.Contains(layout.Open, itemScience) {
		layout.Open = append(layout.Open, itemScience)
	}
	return layout
}

func (a *App) canSwitchScienceProfile(p *project) bool {
	return a.scienceProfileIdle(p) && p.science.workspaceFile == nil
}

func (a *App) scienceProfileIdle(p *project) bool {
	return p != nil && a.project == p && !a.documentOnly && !p.standalone && p.remote == nil &&
		!a.closingProject && !p.trust.asking && !p.science.busy && !p.science.sasFlowView.locked() &&
		p.scienceAgent.pending == nil
}

// Source detection must not relabel an existing draft or stale result with
// a different interpreter, even before the first console execution.
func (s *scienceState) unused() bool {
	return len(s.rSessions) == 0 && s.rSingle.id == "" && s.client == nil && !s.busy &&
		s.console == "" && s.log == "" && s.tables.recent == nil && len(s.tables.open) == 0 &&
		len(s.panels.history) == 0 && s.panels.prompt.Text() == "" && len(s.objects) == 0 && len(s.libraries) == 0 &&
		len(s.plotPaths) == 0 && s.widgetPreview == nil && !s.sasFlowView.locked()
}

// Preserve ordinary IDE controls, including plugin and toolbar placement.
// Move just the science tools, plus the project tree, into the preset zones.
func (a *App) defaultScienceProfile(provider *integrations.Provider) scienceProfileRecord {
	base := a.chrome.restated()
	if p := a.project; p != nil && p.scienceLayout.profile != nil {
		// Never inherit hidden or moved controls from the other language.
		base = core.ChromeLayout(p.scienceLayout.base.Layout)
	}
	layout := core.ChromeLayout{
		Placements: []core.Placement{{ID: itemProject, Zone: zoneNames[zoneLeftTop]}},
	}
	reset := func(id string) bool { return id == itemProject || isScienceItem(id) }
	for _, pos := range base.Placements {
		if !reset(pos.ID) {
			layout.Placements = append(layout.Placements, pos)
		}
	}
	for _, id := range base.Hidden {
		if !reset(id) && !slices.Contains(scienceProfileWorkspaceTools, id) {
			layout.Hidden = append(layout.Hidden, id)
		}
	}
	layout.Shown = slices.Clone(base.Shown)
	place := func(z zone, ids ...string) {
		for _, id := range ids {
			layout.Placements = append(layout.Placements, core.Placement{ID: id, Zone: zoneNames[z]})
		}
	}
	place(zoneBottomLeft, itemScience, itemScienceLog, itemScienceHistory)
	if provider == &integrations.SAS {
		place(zoneLeftBottom, itemScienceVariables)
		place(zoneRightTop, itemScienceHelp, itemSciencePackages)
		place(zoneRightBottom, itemScienceViewer, itemSciencePlots)
		layout.Open = []string{itemProject, itemScienceVariables, itemScienceHelp, itemScienceViewer, itemScienceLog}
		layout.Hidden = append(layout.Hidden, itemSciencePlots, itemScienceHistory)
	} else {
		place(zoneRightTop, itemScienceVariables, itemSciencePackages)
		place(zoneRightBottom, itemSciencePlots, itemScienceViewer, itemScienceHelp)
		layout.Open = append([]string{itemProject}, defaultScienceTools...)
	}
	// The kernel keeps the first open panel in a slot. Other open tools
	// survive in unoccupied slots, including tools supplied by plugins.
	for _, id := range base.Open {
		if !reset(id) {
			layout.Open = append(layout.Open, id)
		}
	}
	sizes := newLayoutState()
	return scienceProfileRecord{Layout: chromeLayoutFields(layout), Sizes: scienceSizesFor(&sizes)}
}

// Install the whole layout in a single normalization, so intermediate slots
// never trigger tool activation, restart sessions or write global defaults.
func (a *App) installScienceProfile(p *project, provider *integrations.Provider, record scienceProfileRecord) bool {
	if p == nil || p != a.project || p.standalone || p.remote != nil || a.documentOnly || scienceProfileKey(provider) == "" {
		return false
	}
	saved := core.ChromeLayout(record.Layout)
	if provider == &integrations.R {
		saved = restoreRConsole(saved)
	}
	ctx, cancel := context.WithTimeout(a.operationContext(context.Background()), kernelCallTimeout)
	defer cancel()
	layout, _, err := a.kernel.ReduceChromeLayout(ctx, a.chrome.coreItems, saved, core.NormalizeChrome())
	if err != nil {
		a.operationFailed("science_profile_layout", err)
		a.notifyError(a.text.Errors.Core(err.Error()))
		return false
	}
	l := &p.scienceLayout
	if l.profile == nil {
		l.base = scienceProfileRecord{Layout: chromeLayoutFields(a.chrome.withAbsent(a.chrome.layout)), Sizes: scienceSizesFor(&a.layout)}
		l.baseClosed = slices.Clone(a.chrome.closedScience)
	}
	a.dnd.tool.Cancel()
	a.drag = dragState{}
	p.science.stopRDiscovery()
	l.initialized, l.profile, l.expanded, l.menu = true, provider, "", ""
	record.applySizes(&a.layout)
	l.sizes = scienceSizesFor(&a.layout)
	a.chrome.scienceDefaults, a.chrome.closedScience = nil, nil
	a.chrome.saved, a.chrome.sasProfile = saved, provider == &integrations.SAS
	a.chrome.apply(layout)
	a.chrome.saved = a.chrome.withAbsent(layout)
	// Choose a language for a completely new workspace only. A live or
	// previously edited console must never be interpreted in another language.
	s := &p.science
	if s.unused() && p.trust.allowed() && slices.Contains(integrations.Providers(), provider) {
		s.provider = provider
	}
	if !a.chrome.isOpen(catalogIndex[itemGitHub]) {
		a.closePullRequests()
	} else {
		a.ensurePullRequests(p)
	}
	if !a.chrome.isOpen(catalogIndex[itemFind]) {
		a.cancelProjectSearch(p)
	}
	if !a.chrome.isOpen(catalogIndex[itemProblems]) {
		a.resetProblems()
	}
	a.invalidator.Invalidate()
	a.queueScienceRStart(p)
	return true
}

func (a *App) scienceProfileSaveError() {
	a.notifyError(i18n.Shared(a.language(), "desktop.science.profile.saveFailed"))
}

func (a *App) saveCurrentScienceProfile(p *project) bool {
	l := &p.scienceLayout
	if !a.saveScienceProfileRecord(p, l.profile) {
		a.scienceProfileSaveError()
		return false
	}
	l.sizes = scienceSizesFor(&a.layout)
	a.chrome.saved = a.chrome.withAbsent(a.chrome.layout)
	return true
}

// A first explicit switch migrates pre-profile user choices to the R layout.
// Simply detecting an R project still leaves an untouched user store alone.
func (a *App) switchScienceProfile(p *project, provider *integrations.Provider) {
	if !a.canSwitchScienceProfile(p) || scienceProfileKey(provider) == "" {
		return
	}
	a.performed("science.layout"+provider.Name, surfaceToolbar)
	if !a.loadScienceProfile(p, provider, true) {
		return
	}
	if !a.rememberScienceProfile(p, provider) {
		a.scienceProfileSaveError()
	}
}

func (a *App) loadScienceProfile(p *project, provider *integrations.Provider, explicit bool) bool {
	l := &p.scienceLayout
	if l.profile == provider {
		return true
	}
	if l.profile != nil && l.sizes != scienceSizesFor(&a.layout) && !a.saveCurrentScienceProfile(p) {
		return false
	}
	if l.profile == nil && l.initialized && explicit {
		if _, found := a.loadScienceProfileRecord(p, p.scienceProfile()); !found && !a.saveScienceProfileRecord(p, p.scienceProfile()) {
			a.scienceProfileSaveError()
			return false
		}
	}
	record, ok := a.loadScienceProfileRecord(p, provider)
	if !ok {
		record = a.defaultScienceWorkRecord(p, provider)
	}
	return a.installScienceProfile(p, provider, record)
}

func (a *App) setScienceProfileTool(p *project, id string, visible bool) {
	if !a.canSwitchScienceProfile(p) || !scienceProfileSupports(p.scienceProfile(), id) {
		return
	}
	i, ok := a.chrome.index[id]
	if !ok || !a.chrome.catalog[i].panel || !a.chrome.present(i) {
		return
	}
	menu := p.scienceLayout.menu
	if p.scienceLayout.profile == nil {
		a.switchScienceProfile(p, p.scienceProfile())
		if p.scienceLayout.profile == nil {
			return
		}
		p.scienceLayout.menu = menu
	}
	if a.chrome.isHidden(i) != visible {
		return
	}
	z := a.chrome.zoneOf(i)
	wasOpen := a.chrome.isOpen(i)
	if !a.applyChrome(core.SetChromeHidden(id, !visible)) {
		return
	}
	// Fill empty slots only for analysis tabs. Restoring a workspace button
	// such as Terminal must not start a process or move keyboard focus.
	// Use layout actions here: activating Packages would query the interpreter.
	reveal := ""
	if slot, ok := z.slot(); ok && isScienceItem(id) && a.chrome.open[slot] < 0 {
		if visible {
			reveal = id
		} else if wasOpen {
			for _, peer := range a.chrome.items[z] {
				if candidate := a.chrome.catalog[peer].id; isScienceItem(candidate) {
					reveal = candidate
					break
				}
			}
		}
	}
	if reveal != "" && !a.applyChrome(core.SetChromeOpen(reveal, true)) {
		reveal = ""
	}
	if !visible && p.scienceLayout.expanded == id {
		p.scienceLayout.expanded = reveal
	}
	a.saveCurrentScienceProfile(p)
}

// User drags are saved once on leaving the profile. Do not write for each
// pointer event, or overwrite a newer layout when closing an untouched tab.
func (a *App) leaveScienceProfile(p *project) {
	l := &p.scienceLayout
	if l.profile == nil {
		return
	}
	if l.sizes != scienceSizesFor(&a.layout) {
		a.saveCurrentScienceProfile(p)
	}
	l.base.applySizes(&a.layout)
	a.chrome.sasProfile = false
	a.chrome.scienceDefaults, a.chrome.closedScience = nil, l.baseClosed
	a.chrome.saved = core.ChromeLayout(l.base.Layout)
	// The plugin catalog can change while a language profile is visible.
	// Keep absent entries in saved, but only mount currently available ones.
	ctx, cancel := context.WithTimeout(a.operationContext(context.Background()), kernelCallTimeout)
	defer cancel()
	layout, _, err := a.kernel.ReduceChromeLayout(ctx, a.chrome.coreItems, a.chrome.saved, core.NormalizeChrome())
	if err != nil {
		a.operationFailed("science_profile_leave", err)
		layout = defaultLayout()
	}
	a.chrome.apply(layout)
	p.scienceLayout = scienceLayout{}
}

// Follow a deliberate interpreter change or source execution. The last
// manually chosen layout remains the startup preference for this project.
func (a *App) showScienceSessionProfile(p *project, provider *integrations.Provider) {
	if p != a.project || p.standalone || p.remote != nil {
		return
	}
	if p.scienceLayout.profile != nil && p.scienceLayout.profile != provider ||
		p.scienceLayout.profile == nil && provider == &integrations.SAS {
		a.loadScienceProfile(p, provider, false)
	}
}
