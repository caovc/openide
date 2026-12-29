package workbench

import (
	"fmt"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/desktop/internal/shortcuts"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// The process can exit without a user session switch. Couple its actual
// client to the action as well as its visible generation.
type scienceSessionTarget struct {
	client *datasession.Client
	key    string
}

type scienceHeaderButton struct {
	part, label, hint string
	icon              gfx.Icon
	tint              gfx.Color
	disabled          bool
	pausedFrame       bool
	selectionKey      string
	run               func()
}

func (a *App) hasPausedRDebugger(p *project) bool {
	return a.project == p && !a.closingProject && p.trust.allowed() &&
		p.scienceProfile() == &integrations.R && p.science.active() == &integrations.R &&
		p.debug.currentRFrame()
}

// A mouse press can outlive a document, selection or console switch.
// Identify the intended command without copying or parsing editor text.
type scienceRunOrigin struct {
	provider                *integrations.Provider
	client                  *datasession.Client
	generation, trust       uint64
	doc                     *document
	path                    string
	revision, anchor, caret int
}

func consoleRunOrigin(p *project) scienceRunOrigin {
	s := &p.science
	o := scienceRunOrigin{provider: s.active(), client: s.client, generation: s.rGeneration, trust: p.trust.revision}
	if d := p.selectedDocument(p.docs.group); scienceSource(p, d) != nil {
		o.doc, o.path, o.revision = d, d.path, d.view.Revision()
		o.anchor, o.caret = d.view.SelectionOffsets()
	}
	return o
}

func (o scienceRunOrigin) key() string {
	id := 0
	if o.doc != nil {
		id = o.doc.id
	}
	return fmt.Sprintf("%s/%d/%d/%t/%d/%d/%d/%d/%s", o.provider.Name, o.generation, o.trust, o.client != nil, id, o.revision, o.anchor, o.caret, o.path)
}

// Menu items and icon hits use their position in their parent. A press
// over Show debugger must not launch a file if R exits before release.
func scienceSessionKey(p *project, part string, paused bool) string {
	s := &p.science
	interrupt := part == "interrupt" || part == "console-menu" && s.busy && s.interrupt != nil
	// Compose one key. An independent paused debugger can appear in the
	// same menu as ordinary Run, or Interrupt for a live command.
	ordinaryMenu := part == "console-menu" && s.debugging == nil
	if ordinaryMenu {
		part += "/" + consoleRunOrigin(p).key()
	}
	if paused {
		// A separate debugger can remain paused while an ordinary
		// console command finishes or another one takes its place.
		if interrupt {
			part = fmt.Sprintf("%s/interrupt/%d", part, s.interruptSerial)
		}
		d := &p.debug
		// Show debugger disappears while a resume is pending. A release
		// over its replacement must not stop the script (or vice versa).
		return fmt.Sprintf("%s/%d/%d/%d/%t/%s", part, s.rGeneration, d.vars.selection, d.vars.sourceSerial, d.currentRFrame(), d.activeSession().id)
	}
	if s.debugging != nil && (part == shortcuts.Pause || part == "console-menu" && p.debug.state == "running") {
		return fmt.Sprintf("%s/pause/%s/%d/%d/%d/%s", part, s.debugging.id, s.rGeneration, p.debug.vars.selection, s.debugging.pause.sequence, s.debugging.pause.id)
	}
	// In a narrow console the same row can change from Stop Debugging
	// or Interrupt to Restart. Bind the menu to the original operation,
	// just like the individual controls in a wide header.
	if s.debugging != nil && (part == "stop-debug" || part == "console-menu") {
		return part + "/" + s.debugging.id
	}
	if interrupt {
		return fmt.Sprintf("%s/%d/%d", part, s.rGeneration, s.interruptSerial)
	}
	if ordinaryMenu {
		return part
	}
	if part == "start" || part == "stop" || part == "restart" {
		return fmt.Sprintf("%s/%s/%d/%d", part, s.active().Name, s.rGeneration, p.trust.revision)
	}
	return part
}

func (a *App) pausedRDebuggerButton(p *project) scienceHeaderButton {
	d, s := &p.debug, &p.science
	current := a.debugViewActionGuard(p)
	client, generation, trust := s.client, s.rGeneration, p.trust.revision
	frame := d.vars.frame
	hint := a.debugFrameLabel(d.activeSession(), frame, d.frames[frame].Name)
	if a.sharedConsoleStop(p) {
		if place := a.debugConsoleFrameLocation(p, frame); place != "" {
			hint += " · " + place
		}
	}
	return scienceHeaderButton{
		part: "debug-paused", label: i18n.Shared(a.language(), "desktop.science.debug.showPaused"),
		hint: hint,
		icon: icons.Bug, tint: a.colors.Warning, pausedFrame: true,
		run: func() {
			if !current() || !a.hasPausedRDebugger(p) || p.trust.revision != trust ||
				s.client != client || s.rGeneration != generation {
				return
			}
			p.scienceLayout.expanded = ""
			d.section = debugSectionThreads
			a.openToolWindow(itemDebug)
		},
	}
}

func (a *App) scienceSessionStatus(p *project) (string, gfx.Color) {
	s, lang := &p.science, a.language()
	if p.scienceProfile() != s.active() {
		return "", gfx.Color{}
	}
	status, color := i18n.Shared(lang, "desktop.science.notStarted"), a.colors.Subtle
	if s.debugging != nil {
		status, color = i18n.Shared(lang, "desktop.science.debug.session.active"), a.colors.Warning
		if a.sharedConsoleDebugger(p) && p.debug.state == "running" {
			if pause := s.debugging.pause; pause.id != "" {
				status = i18n.Shared(lang, "desktop.debug.pause.pending")
			} else if pause.failure != "" {
				status, color = debugExpressionPreview(pause.failure), a.theme.Danger
			}
		}
	} else if s.client.ArkDebugFailed() {
		status, color = i18n.Shared(lang, "desktop.science.debug.session.restart"), a.theme.Danger
	} else if s.interrupting {
		status, color = i18n.Shared(lang, "desktop.science.interrupting"), a.colors.Accent
	} else if s.live != nil && s.live.input != nil && !s.live.input.sending {
		status, color = i18n.Shared(lang, "desktop.science.input.waiting"), a.colors.Warning
	} else if s.busy {
		status, color = i18n.Shared(lang, "desktop.science.busy"), a.colors.Accent
	} else if s.client != nil {
		status, color = i18n.Shared(lang, "desktop.science.running"), a.colors.Success
	}
	if label := a.rSessionHeader(lang, s, status); label != "" {
		status = label
	}
	return status, color
}

func (a *App) scienceSessionIndicator(c ui.C, status, hint string, color gfx.Color, compactStatus bool) {
	if compactStatus || hint != "" {
		if hint == "" {
			hint = status
		}
		ui.Row(c).Size(13, shellHideSize).Shrink(0).Center().
			HitWith(ui.ID(c.Part("status")), status, gfx.HitOptions{Role: gfx.RoleStatus, SkipFocus: true, Hint: hint}).
			Tooltip(hint).Children(func() {
			ui.Icon(c, icons.CircleDot).Size(13, 13).Color(color)
		})
		if compactStatus {
			return
		}
	} else {
		ui.Icon(c, icons.CircleDot).Size(13, 13).Color(color)
	}
	ui.Text(c, status).Color(a.colors.Subtle).FontSize(a.theme.Metrics.FontSizeS).Ellipsis()

}

func (a *App) scienceSessionActions(c ui.C, p *project, buttons []scienceHeaderButton) {
	for _, action := range buttons {
		target := action.selectionKey
		if target == "" {
			target = scienceSessionKey(p, action.part, action.pausedFrame)
		}
		hit := actionTargetID(c, action.part, scienceSessionTarget{p.science.client, target})
		hint := action.hint
		if hint == "" {
			hint = action.label
		}
		if a.runToolIconWithHint(c.Part(action.part), hit, action.label, hint, action.icon, action.tint, false, action.disabled,
			gfx.HitOptions{Role: gfx.RoleButton, Disabled: action.disabled}) {
			c.After(action.run)
		}
	}
}

func (a *App) sharedConsoleDebugger(p *project) bool {
	s, d := &p.science, &p.debug
	return s.debugging != nil && a.project == p && !a.closingProject && !p.trust.asking && p.trust.allowed() &&
		p.scienceProfile() == &integrations.R && s.active() == &integrations.R && d.rWatchSession() == s.debugging &&
		!s.debugging.stopped.Load() && s.debugging.console.matches(p)
}

// A shared R console can resume the same stop as the debugger, even
// before the first stack page arrives. Independent sessions keep Run.
func (a *App) sharedConsoleStop(p *project) bool {
	return a.sharedConsoleDebugger(p) && p.debug.state == "paused"
}

// Pause targets the debugger, not the ordinary console's interrupt path.
// Wait for the adapter's stopped event before offering resume or evaluation.
func (a *App) consoleDebugPause(p *project) scienceHeaderButton {
	d, session := &p.debug, p.science.debugging
	label := a.text.Debug.Pause
	current, sequence := a.debugViewActionGuard(p), session.pause.sequence
	available := func() bool { return a.sharedConsoleDebugger(p) && d.canPause() }
	hint := a.actionTooltip(label, shortcuts.Pause)
	if session.pause.id != "" {
		hint = i18n.Shared(a.language(), "desktop.debug.pause.pending")
	} else if session.pause.failure != "" {
		hint += " · " + debugExpressionPreview(session.pause.failure)
	}
	return scienceHeaderButton{
		part: shortcuts.Pause, label: label, icon: icons.Pause, tint: a.colors.Warning, hint: hint, disabled: !available(),
		run: func() {
			if current() && session.pause.sequence == sequence && available() {
				a.runDebugShortcut(shortcuts.Pause, p)
			}
		},
	}
}

func (a *App) pausedConsoleExecutionButtons(p *project) []scienceHeaderButton {
	d, labels := &p.debug, a.text.Debug
	current := a.debugViewActionGuard(p)
	thread := d.pausedThread
	action := func(id, title string, icon gfx.Icon, tint gfx.Color, available func() bool) scienceHeaderButton {
		return scienceHeaderButton{
			part: id, label: title, icon: icon, tint: tint, pausedFrame: true,
			hint: a.actionTooltip(title, id), disabled: !available(),
			run: func() {
				if current() && d.pausedThread == thread && a.sharedConsoleStop(p) && available() {
					a.runDebugShortcut(id, p)
				}
			},
		}
	}
	return []scienceHeaderButton{
		action(shortcuts.Continue, labels.Continue, debugContinueIcon, a.colors.Success, d.canContinue),
		action(shortcuts.StepOver, labels.StepOver, icons.RedoDot, a.colors.Text, d.canStep),
		action(shortcuts.StepInto, labels.StepInto, icons.ArrowDownToDot, a.colors.Text, d.canStep),
		action(shortcuts.StepOut, labels.StepOut, icons.ArrowUpFromDot, a.colors.Text, d.canStep),
	}
}

// scienceSessionButtons is the console header's session actions. A narrow
// header draws the same actions from the overflow menu.
func (a *App) scienceSessionButtons(p *project) []scienceHeaderButton {
	s, lang := &p.science, a.language()
	provider := p.scienceProfile()
	if provider != s.active() {
		return nil
	}
	var buttons []scienceHeaderButton
	d := a.selectedEditorDocument()
	if a.sharedConsoleStop(p) {
		buttons = a.pausedConsoleExecutionButtons(p)
		if shown, ok := a.debugMenuSelection(p); ok {
			title := shown.label(lang)
			buttons = append(buttons, scienceHeaderButton{
				part: "debug-evaluate", label: title, hint: debugSelectionHint(lang, title, a.debugSelectionKeys()),
				icon: icons.SquareDashedMousePointer, tint: a.colors.Accent, disabled: p.debug.busyRLocals(),
				selectionKey: shown.controlKey(),
				run: func() {
					if shown.inCurrentRSession(p) {
						a.evaluateScienceSelection(p, shown, false)
					}
				},
			})
		}
	} else if s.debugging != nil {
		if p.debug.state == "running" {
			buttons = append(buttons, a.consoleDebugPause(p))
		}
	} else if source := scienceSource(p, d); source != nil {
		origin := consoleRunOrigin(p)
		key := origin.key()
		guarded := func(run func()) func() {
			return func() {
				if a.project == p && s.debugging == nil && p.scienceProfile() == provider && consoleRunOrigin(p) == origin {
					run()
				}
			}
		}
		line := scienceHeaderButton{
			part: "run-line", label: i18n.Shared(lang, "desktop.science.run"), icon: icons.Play, tint: a.colors.Success, disabled: s.busy,
			selectionKey: "run-line/" + key,
			run:          guarded(func() { a.runScience(p, d, false) }),
		}
		file := scienceHeaderButton{
			part: "run-file", label: i18n.Shared(lang, "desktop.science.runFile"), icon: icons.FileCode, tint: a.colors.Success, disabled: s.busy,
			selectionKey: "run-file/" + key,
			run:          guarded(func() { a.runScience(p, d, true) }),
		}
		if source == &integrations.R && !d.large {
			preview := a.scienceRPreview(p, d, false)
			line.hint = a.debugConsoleRunLabel(p, a.scienceRLabels(preview, lang).expressionHint)
			line.label = a.debugConsoleRunLabel(p, line.label)
			file.label = a.debugConsoleRunLabel(p, file.label)
			line.disabled = line.disabled || !preview.available(scienceRunExpression) || d.view.IsComposing()
		}
		buttons = append(buttons, line, file)
		if !a.hasPausedRDebugger(p) && canDebugScienceFile(p, d) {
			buttons = append(buttons, scienceHeaderButton{
				part: "debug-file", label: i18n.Shared(lang, "desktop.science.debug"), icon: icons.Bug, tint: a.colors.Success,
				disabled:     p.debug.activeSession() != nil || p.debug.preparing,
				selectionKey: "debug-file/" + key,
				run:          guarded(func() { a.debugScienceFile(p, d) }),
			})
		}
	}
	if a.hasPausedRDebugger(p) {
		buttons = append(buttons, a.pausedRDebuggerButton(p))
	}
	if running := s.debugging; running != nil {
		return append(buttons, scienceHeaderButton{
			part: "stop-debug", label: a.text.Debug.Stop, icon: icons.Square, tint: a.theme.Danger, disabled: !p.debug.hasSession(running),
			run: func() {
				if a.project == p && s.debugging == running && p.debug.hasSession(running) {
					a.endDebugSession(p, running)
				}
			},
		})
	}
	// Unlike Run, session actions must survive ordinary editor changes
	// but never move to the console that replaced the pressed one.
	client, generation, trust := s.client, s.rGeneration, p.trust.revision
	current := func() bool {
		return a.project == p && !a.closingProject && p.trust.revision == trust && s.client == client && s.rGeneration == generation &&
			s.active() == provider && p.scienceProfile() == provider && s.debugging == nil
	}
	if s.client == nil {
		icon := icons.CircleDot
		if item := a.chromeItemIcon(catalogIndex[itemScience]); item != nil {
			icon = *item
		}
		buttons = append(buttons, scienceHeaderButton{
			part: "start", label: i18n.Shared(lang, "desktop.science.start"), icon: icon, tint: a.colors.Success, disabled: s.busy,
			run: func() {
				if current() && !s.busy {
					a.sendScience(p, datasession.Request{Op: "start"})
				}
			},
		})
	} else {
		if s.busy && s.interrupt != nil {
			hint := i18n.Shared(lang, "desktop.science.interruptHint")
			icon := icons.CircleSlash
			if s.interrupting {
				hint, icon = i18n.Shared(lang, "desktop.science.interrupting"), icons.LoaderCircle
			}
			handle := s.interrupt
			buttons = append(buttons, scienceHeaderButton{
				part: "interrupt", label: i18n.Shared(lang, "desktop.science.interrupt"), hint: hint,
				icon: icon, tint: a.colors.Warning, disabled: s.interrupting,
				run: func() { a.interruptScience(p, handle, surfaceButton) },
			})
		}
		buttons = append(buttons, scienceHeaderButton{
			part: "restart", label: i18n.Shared(lang, "desktop.science.restart"), icon: icons.RotateCcw, tint: a.colors.Accent, disabled: s.busy,
			run: func() {
				if current() && !s.busy {
					a.changeScience(p, provider, func() { a.sendScience(p, datasession.Request{Op: "start"}) })
				}
			},
		})
		buttons = append(buttons, scienceHeaderButton{
			part: "stop", label: i18n.Shared(lang, "desktop.science.stop"), icon: icons.Square, tint: a.theme.Danger,
			run: func() {
				if current() {
					a.changeScience(p, provider, nil)
				}
			},
		})
	}
	return buttons
}

func (a *App) scienceSessionMenu(c ui.C, menu *ui.MenuItems, p *project) {
	buttons := a.scienceSessionButtons(p)
	if len(buttons) == 0 {
		return
	}
	// A shared debugger cannot launch a second copy. Its disabled
	// launcher would insert a row above Continue on switching to an
	// R file, redirecting a pressed Step Over to the wrong command.
	if p.science.debugging == nil {
		a.debugConsoleMenuItem(c, menu, p, a.selectedEditorDocument(), surfaceButton)
	}
	for _, action := range buttons {
		action := action
		row := menu.Item(action.label).Icon(action.icon).Disabled(action.disabled)
		switch action.part {
		case shortcuts.Continue, shortcuts.StepOver, shortcuts.StepInto, shortcuts.StepOut:
			// Use the same key column as the Run menu. Repeating each action
			// in a description risks clipping Stop in a short console.
			row = a.withCommandKeys(row, action.part)
		case "debug-paused", shortcuts.Pause:
			row = row.Description(action.hint)
		}
		if !action.disabled && row.Clicked() {
			c.After(func() {
				if a.project == p && p.scienceProfile() == p.science.active() {
					action.run()
				}
			})
		}
	}
	menu.Separator()
}

func (a *App) drawScience(c ui.C, p *project, id string) {
	provider := p.scienceProfile()
	if provider != p.science.active() {
		a.drawScienceProfilePreview(c, p, id, provider)
		return
	}
	if id == itemScienceHistory {
		if provider == &integrations.R {
			a.drawScienceHistory(c, p)
		} else {
			a.panelMessage(c, i18n.Shared(a.language(), "desktop.science.unsupported"), a.colors.Subtle)
		}
		return
	}
	if provider == &integrations.SAS {
		switch id {
		case itemScienceVariables:
			a.drawSASLibraries(c, p)
			return
		case itemSciencePackages:
			a.drawSASTasks(c, p)
			return
		case itemScienceHelp:
			a.drawSASFlow(c, p)
			return
		case itemScienceViewer:
			a.drawSASResults(c, p)
			return
		case itemScienceLog:
			a.drawSASLog(c, p)
			return
		}
	}
	if (id == itemSciencePackages && !provider.Packages) || (id == itemScienceHelp && !provider.Help) || (id == itemScienceViewer && !provider.Widgets) {
		a.panelMessage(c, i18n.Shared(a.language(), "desktop.science.unsupported"), a.colors.Subtle)
		return
	}
	switch id {
	case itemSciencePlots:
		a.drawSciencePlots(c, p)
	case itemScienceViewer:
		a.drawScienceWidget(c, p)
	default:
		a.drawSciencePanels(c, p, id)
	}
}
