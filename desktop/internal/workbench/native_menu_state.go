package workbench

import (
	"github.com/caovc/openide/desktop/internal/agents"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/pluginservice"
	"github.com/caovc/openide/integrations"
)

// nativeMenuState tracks inputs to desktopMenus without formatting titles,
// building commands, copying editor text or crossing the native API per frame.
// Plugin catalogs and editor actions are replaced as whole slices.
type nativeMenuState struct {
	app                               *App
	project                           *project
	text                              *i18n.Messages
	title                             string
	theme                             themeChoice
	language                          string
	fullscreen, vim, blocked, updates bool
	plugins                           *pluginservice.ToolCommand
	agents                            *agents.CatalogAgent
	starts                            int
	tools                             *item
	open                              [slotCount]int

	member                                    string
	standalone, remote, tree, trusted, asking bool
	repo, branch, patch                       bool
	debug                                     *debugSession
	debugState                                string
	resumed, preparing                        bool
	consoleDebug                              debugConsoleTarget
	consoleSelection                          scienceDebugSelection
	selectionBusy                             bool

	provider                                        *integrations.Provider
	profile                                         *integrations.Provider
	canSwitchProfile                                bool
	connected, busy, interrupt, interrupting, table bool
	flowLocked, flowEditing                         bool

	document                                               *document
	path                                                   string
	actions                                                *pluginservice.EditorAction
	focused, composing, readOnly, saving, virtual, scratch bool
	canUndo, canRedo, selected, carets, changes            bool
	terminal, line, file                                   bool
	cells, runCell, runAbove                               bool
	prevCell, nextCell, runPrevCell, runNextCell, runBelow bool
	hasDocs, onDoc                                         bool
	activeDocs                                             int
}

func (a *App) nativeMenuState(code *nativeMenuCode) nativeMenuState {
	next := nativeMenuState{
		app: a, project: a.project, text: a.text, title: a.shownTitle,
		theme: a.settings.Theme, language: a.settings.Language,
		fullscreen: a.fullscreen, vim: a.settings.VimMode,
		blocked: a.overlay.trappedFocus || a.closingProject,
		updates: a.desktopUpdateAvailable(),
	}
	if len(a.pluginCommands) != 0 {
		next.plugins = &a.pluginCommands[0]
	}
	if len(a.agentsView.catalog) != 0 {
		next.agents = &a.agentsView.catalog[0]
		next.starts = len(a.agentsView.starts)
	}
	if c := a.chrome; c != nil {
		next.open = c.open
		if len(c.catalog) != 0 {
			next.tools = &c.catalog[0]
		}
	}
	p := a.project
	if p == nil {
		*code = nativeMenuCode{}
		return next
	}
	if g := p.terms.bench.Group(p.docs.group); g != nil {
		next.member = g.Selected
	}
	next.standalone, next.remote, next.tree = p.standalone, p.remote != nil, p.tree.root != nil
	next.trusted, next.asking = p.trust.allowed(), p.trust.asking
	next.repo, next.branch, next.patch = p.hasRepository(), p.log.current != "" || p.git.branch() != "", a.gitPatchAvailable(p)
	next.debug, next.debugState, next.preparing = p.debug.activeSession(), p.debug.state, p.debug.preparing
	if thread := p.debug.pausedThread; thread != nil {
		next.resumed = p.debug.resumedThreads[*thread]
	}
	s := &p.science
	if scienceProfileVisible(p) {
		next.profile, next.canSwitchProfile = p.scienceProfile(), a.canSwitchScienceProfile(p)
	}
	next.provider, next.connected, next.busy = s.provider, s.client != nil, s.busy
	next.interrupt, next.interrupting, next.table = s.interrupt != nil, s.interrupting, s.tables.recent != nil
	next.flowLocked = s.sasFlowView.locked()
	next.flowEditing = s.sasFlowView.editor != nil || s.sasFlowView.pending != ""

	d := a.selectedEditorDocument()
	if d == nil || d.view == nil {
		*code = nativeMenuCode{}
		return next
	}
	next.document, next.path = d, d.path
	if len(d.actions) > 0 {
		next.actions = &d.actions[0]
	}
	next.focused, next.composing = a.editorFocus == d.id, d.view.IsComposing() || d.caretView().IsComposing()
	next.readOnly, next.saving, next.virtual, next.scratch = d.view.ReadOnly(), d.saving, d.virtual, d.scratch
	next.canUndo, next.canRedo = d.view.CanUndo(), d.view.CanRedo()
	// Projected block counts are cached by the view. Counting requested
	// renders here instead would scan all comments on every frame.
	if d.view.DocBlockCount() != 0 {
		next.hasDocs, next.activeDocs = true, d.view.ActiveDocBlockCount()
		line, _ := d.view.Caret()
		_, _, next.onDoc = d.view.DocBlockAtLine(line)
	}
	start, end := d.view.Selection()
	next.selected, next.carets, next.changes = start != end, d.view.HasExtraCarets(), len(d.gutter.hunks) > 0
	code.update(p, d, start, end)
	next.terminal, next.line, next.file = code.terminal, code.line, code.file
	if code.source == &integrations.R {
		next.consoleDebug = a.debugConsoleTarget(p, d)
		// The selected range and frame identify code that can have side
		// effects. Only compare offsets here, with no text or ID formatting.
		if shown, ok := a.debugMenuSelection(p); ok {
			next.consoleSelection = shown
			next.selectionBusy = p.debug.busyRLocals()
		}
		preview := a.scienceRPreview(p, d, false)
		next.line, next.file = preview.available(scienceRunExpression), preview.available(scienceRunFile)
		next.cells = preview.targets.Cells
		next.runCell, next.runAbove = preview.available(scienceRunCell), preview.available(scienceRunAbove)
		if next.cells {
			next.prevCell, next.nextCell = preview.targets.PreviousStart >= 0, preview.targets.Cell.Next >= 0
			next.runPrevCell, next.runNextCell, next.runBelow = preview.available(scienceRunPreviousCell), preview.available(scienceRunFollowingCell), preview.available(scienceRunBelow)
		}
	}
	return next
}

// Cursor movement and ordinary typing normally leave the menu unchanged.
// Recheck the line/selection only when it moved, and the whole file only on
// edits. Only the resulting availability flags invalidate the catalog.
type nativeMenuCode struct {
	document             *document
	path                 string
	revision, start, end int
	source               *integrations.Provider
	terminal, line, file bool
}

func (code *nativeMenuCode) update(p *project, d *document, start, end int) {
	changed := code.document != d || code.path != d.path || code.revision != d.view.Revision()
	if !changed && code.start == start && code.end == end {
		return
	}
	if changed {
		code.document, code.path, code.revision = d, d.path, d.view.Revision()
		code.source = scienceSource(p, d)
		if d.large {
			code.source = nil
		}
		code.file = code.source == &integrations.SAS && scienceMenuHasCode(d, true)
	}
	code.start, code.end = start, end
	code.terminal = start != end && desktopTerminalSelection(d)
	code.line = code.source == &integrations.SAS && scienceMenuHasCode(d, false)
}
