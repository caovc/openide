package workbench

import (
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/desktop/internal/shortcuts"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

const (
	debugRowHeight = 24
	// debugDisabledOpacity is the opacity of a disabled breakpoint's row, the fade the earlier
	// client gave it.
	debugDisabledOpacity = 0.55
	// debugAdapterPickerWidth fits an adapter's display name such as "Go (Delve)" without
	// taking the toolbar's free space.
	debugAdapterPickerWidth = 160
	// debugGutterDot is the side of an instruction breakpoint's dot, the editor gutter's
	// breakpoint size; debugGutterRing is the outline of a muted one and debugGutterHintAlpha
	// how strongly the dot a click would set shows under the pointer.
	debugGutterDot       = 12
	debugGutterRing      = 1.5
	debugGutterHintAlpha = 0.35
)

// debugView declares the Debug tool window the way IntelliJ IDEA lays it out: one row of icon
// actions for the session that ends with the adapter picker, the session picker, then the
// tabs of the shown session (see debugSections): its threads and variables, its console, and
// the disassembly and memory where the adapter serves them.
func (a *App) debugView(c ui.C, p *project) {
	t, d := a.text.Debug, &p.debug
	if !d.loaded && !d.loading {
		a.loadDebugAdapters(p)
	}
	ui.Column(c).Fill().Background(a.colors.Editor).Children(func() {
		a.debugToolbar(c, p)
		ui.Divider(c)
		if len(d.sessions) > 1 {
			a.debugSessionRow(c, p)
		}
		if d.activeSession() == nil && len(d.adapters) > 0 && debugAttachOnly(d.adapters[d.selectedAdapter]) {
			a.debugAttachForm(c)
		}
		a.debugRemotePrompt(c, p)
		// The breakpoint editor is declared after the breakpoints dialog it opens from, so it
		// stacks above that dialog.
		a.debugBreakpointsDialog(c, p)
		a.debugBreakpointEditor(c, p)
		a.debugRTableDialog(c, p)
		if d.rTimeoutID != "" {
			ui.Column(c).FillWidth().Shrink(0).PadX(shellContentPad).PadY(6).Children(func() {
				ui.Paragraph(c, a.scienceDebugTimeoutHint(), 3).Color(a.colors.Warning)
			})
		}
		failure := d.failure
		if failure == "" {
			failure = d.resumeFailure
		}
		if s := d.activeSession(); s != nil && failure == "" {
			failure = s.pause.failure
		}
		if failure != "" {
			ui.Column(c).FillWidth().Shrink(0).PadX(shellContentPad).PadY(6).Children(func() {
				ui.Paragraph(c, failure, 3).Color(a.theme.Danger)
			})
		}
		if len(d.adapters) == 0 && !d.loading {
			a.panelMessage(c, t.NoAdapters, a.colors.Subtle)
			return
		}
		a.debugSections(c, p)
	})
}

// debugToolbar declares the Debug window's actions as IntelliJ IDEA groups them: rerun and
// stop the session; resume, pause and the steps of the paused thread; the breakpoints dialog
// and the switch that mutes every breakpoint; then the More menu. Start stands in for Stop
// while no session runs. Each icon names its action when the pointer rests on it, followed by
// its active shortcut when bound. The status of the shown session and the compact adapter
// picker close the row.
func (a *App) debugToolbar(c ui.C, p *project) {
	t, d := a.text.Debug, &p.debug
	lang := a.language()
	session := d.activeSession()
	// Stop and Start occupy the same slot. A mouse release must still
	// belong to the session on which the press began, even when the
	// debuggee exits or another session becomes visible between paints.
	scope := "debug-idle"
	if session != nil {
		scope = "debug-session-" + session.id
	}
	after := func(action func()) {
		c.After(func() {
			if a.project == p && d.activeSession() == session {
				action()
			}
		})
	}
	ui.Row(c.Key(scope)).FillWidth().Height(panelHeaderHeight).Shrink(0).Items(ui.Center).Gap(2).PadX(6).Children(func() {
		failedR := session == nil && d.state == "terminated" && d.rExitCode != 0
		rerun := i18n.Shared(lang, "native.rerun")
		rerunHint := rerun
		if failedR && d.rerun != nil && !d.preparing {
			rerunHint = i18n.Shared(lang, "desktop.science.debug.rerunAfterError")
		}
		if a.runToolButtonWithHint(c.Part("rerun"), rerun, rerunHint, icons.RotateCcw, a.colors.Success, d.rerun == nil || d.preparing) {
			after(func() { a.rerunDebug(p) })
		}
		if session == nil {
			hint, disabled := a.actionTooltip(t.Start, "debug.start"), len(d.adapters) == 0 || d.preparing
			if p.debugNeedsRScript() {
				hint, disabled = i18n.Shared(lang, "desktop.science.debug.scriptRequired"), true
			}
			if a.runToolButtonWithHint(c.Part("start"), t.Start, hint, icons.Bug, a.colors.Success, disabled) {
				after(func() {
					a.performed("debug.start", surfaceButton)
					a.startDebug(p)
				})
			}
		} else if a.runToolButtonWithHint(c.Part("stop"), t.Stop, a.actionTooltip(t.Stop, shortcuts.Stop), icons.Square, a.theme.Danger, false) {
			after(func() { a.stopDebugByUser(p) })
		}
		a.debugToolbarDivider(c)
		if a.runToolButtonWithHint(c.Part("continue"), t.Continue, a.actionTooltip(t.Continue, shortcuts.Continue), debugContinueIcon, a.colors.Success, !d.canContinue()) {
			after(func() { a.continueDebug(p) })
		}
		if a.runToolButtonWithHint(c.Part("pause"), t.Pause, a.actionTooltip(t.Pause, shortcuts.Pause), icons.Pause, a.colors.Warning, !d.canPause()) {
			after(func() { a.pauseDebug(p) })
		}
		stepDisabled := !d.canStep()
		granularity := debugStepGranularity(d)
		if _, clicked := a.toolIconButtonWithShortcut(c.Part("step-over"), t.StepOver, shortcuts.StepOver, icons.RedoDot, false, stepDisabled); clicked {
			after(func() { a.executeDebugWithGranularity(p, "next", granularity) })
		}
		if _, clicked := a.toolIconButtonWithShortcut(c.Part("step-into"), t.StepInto, shortcuts.StepInto, icons.ArrowDownToDot, false, stepDisabled); clicked {
			after(func() { a.executeDebugWithGranularity(p, "stepIn", granularity) })
		}
		if _, clicked := a.toolIconButtonWithShortcut(c.Part("step-out"), t.StepOut, shortcuts.StepOut, icons.ArrowUpFromDot, false, stepDisabled); clicked {
			after(func() { a.executeDebugWithGranularity(p, "stepOut", granularity) })
		}
		a.debugToolbarDivider(c)
		if _, clicked := a.toolIconButton(c.Part("view-breakpoints"), i18n.Shared(lang, "native.viewBreakpoints"), icons.CircleDot, p.panels.breakpointsOpen, false); clicked {
			c.After(func() {
				a.performed("debug.viewBreakpoints", surfaceButton)
				p.panels.breakpointsOpen = true
			})
		}
		mute := i18n.Shared(lang, "native.muteBreakpoints")
		if d.muted {
			mute = i18n.Shared(lang, "desktop.debug.unmuteBreakpoints")
		}
		if _, clicked := a.toolIconButton(c.Part("mute"), mute, icons.CircleSlash, d.muted, false); clicked {
			c.After(func() { a.toggleMuteBreakpoints(p) })
		}
		more, clicked := a.toolIconButton(c.Part("more"), i18n.Shared(lang, "native.moreActions"), icons.EllipsisVertical, p.panels.debugMoreOpen, false)
		if clicked {
			c.After(func() { p.panels.debugMoreOpen = !p.panels.debugMoreOpen })
		}
		if p.panels.debugMoreOpen {
			a.debugMoreMenu(c, more, p)
		}
		ui.Spacer(c)
		status, tint := d.status, a.colors.Subtle
		if session != nil && session.pause.id != "" {
			status, tint = i18n.Shared(lang, "desktop.debug.pause.pending"), a.colors.Warning
		} else if failedR {
			status = i18n.SharedFormat(lang, "desktop.science.debug.exitCode", map[string]string{"code": strconv.FormatInt(d.rExitCode, 10)})
			tint = a.theme.Danger
		}
		if status != "" {
			// The picker names the session's adapter while it shows that adapter; a child
			// session, or a session whose adapter the user switched away from, is named here.
			if session != nil && !d.pickerShows(session) {
				status = a.debugSessionLabel(session) + " · " + status
			}
			ui.Text(c, status).Shrink(1).MinWidth(0).PadX(6).FontSize(a.theme.Metrics.FontSizeS).Color(tint).Ellipsis().EllipsisTooltip(true)
		}
		a.debugAdapterPicker(c, p)
	})
}

// pickerShows reports whether the toolbar's adapter picker shows the adapter session runs: a
// session the user started from it, not one another session started.
func (d *debugState) pickerShows(session *debugSession) bool {
	if session.parent != nil || len(d.adapters) == 0 {
		return false
	}
	picked := d.adapters[d.selectedAdapter]
	return picked.PluginID == session.adapter.PluginID && picked.Declaration.ID == session.adapter.Declaration.ID
}

// A vertical stop marker distinguishes Resume from the ordinary Run
// triangle. The console and debugger use the same target and glyph.
var debugContinueIcon = gfx.Icon{
	ViewBox: 24,
	Stroke:  2,
	Cap:     gfx.CapRound,
	Join:    gfx.JoinRound,
	Commands: []gfx.PathCommand{
		gfx.MoveTo(3, 4),
		gfx.LineTo(3, 20),
		gfx.MoveTo(9, 4),
		gfx.LineTo(21, 12),
		gfx.LineTo(9, 20),
		gfx.ClosePath(),
	},
}

func (d *debugState) canContinue() bool {
	return d.activeSession() != nil && d.state == "paused" && !d.resumingRFrame()
}

// The adapter decides which steps it serves and Core reports unsupported
// commands. An already resumed thread must not receive a step.
func (d *debugState) canStep() bool {
	return d.canContinue() && (d.pausedThread == nil || !d.resumedThreads[*d.pausedThread])
}

// debugStepGranularity is the unit the toolbar's steps take: one instruction while the
// Disassembly tab is shown and the adapter accepts a granularity, as IntelliJ IDEA steps in its
// disassembly view, and the adapter's own unit otherwise. Core forwards the granularity only
// when the adapter advertised it.
func debugStepGranularity(d *debugState) string {
	if d.section == debugSectionDisassembly && d.capabilities != nil && d.capabilities.SupportsSteppingGranularity {
		return "instruction"
	}
	return ""
}

// debugToolbarDivider is the thin rule between two groups of the toolbar's actions.
func (a *App) debugToolbarDivider(c ui.C) {
	ui.Row(c).Height(16).Shrink(0).PadX(4).Children(func() {
		ui.Column(c).Width(1).FillHeight().Background(a.colors.Line)
	})
}

// debugMoreMenu declares the Debug toolbar's More menu: how the variables are shown, whether
// the stack folds the frames the stepping filters match, and, while the Disassembly tab is
// shown, the way back to the current instruction.
func (a *App) debugMoreMenu(c ui.C, anchor ui.Box, p *project) {
	t, d := a.text.Debug, &p.debug
	open := true
	ui.Menu(c, anchor, &open, func(menu *ui.MenuItems) {
		if menu.Item(t.ViewTree).Chosen(!d.vars.json).Clicked() {
			c.After(func() { d.vars.json = false })
		}
		if menu.Item(t.ViewJSON).Chosen(d.vars.json).Clicked() {
			c.After(func() {
				d.vars.json = true
				d.vars.filter = nil
			})
		}
		if d.rWatchSession() != nil && menu.Item(i18n.Shared(a.language(), "desktop.science.debug.filterVariables")).
			Checked(d.vars.filter != nil).Disabled(!p.trust.allowed() || !d.canFilterRVariables()).Clicked() {
			c.After(a.toggleDebugRVariableFilter(p))
		}
		menu.Separator()
		if menu.Item(i18n.Shared(a.language(), "native.collapseFilteredFrames")).Checked(d.hideFiltered).Clicked() {
			c.After(func() {
				a.performed("debug.collapseFilteredFrames", surfaceMenu)
				d.hideFiltered, d.framesExpanded = !d.hideFiltered, false
			})
		}
		if d.rWatchSession() != nil && menu.Item(i18n.Shared(a.language(), "desktop.science.debug.foldNonProject")).
			Checked(d.foldRExternal).Disabled(!d.currentRFrame() || !p.trust.allowed()).Clicked() {
			c.After(a.toggleDebugRFrameFolding(p))
		}
		if d.section == debugSectionDisassembly {
			menu.Separator()
			if menu.Item(t.Reload).Disabled(!canDisassemble(d) || d.disassembly.loading).Clicked() {
				c.After(func() {
					a.performed("debug.disassembly.currentInstruction", surfaceMenu)
					a.loadDisassembly(p)
				})
			}
		}
	})
	if !open {
		p.panels.debugMoreOpen = false
	}
}

// debugAdapterPicker declares the compact adapter picker at the end of the toolbar. It stays
// switchable while a session runs, as IntelliJ IDEA's run configuration does: a running
// session keeps its adapter, and the choice is the one Start and the next session use.
func (a *App) debugAdapterPicker(c ui.C, p *project) {
	d := &p.debug
	if len(d.adapters) == 0 {
		return
	}
	indexes := make([]int, len(d.adapters))
	for index := range indexes {
		indexes[index] = index
	}
	ui.Select(c.Part("adapter"), &d.selectedAdapter, indexes, func(index int) string {
		return d.adapters[index].Declaration.DisplayName
	}).Label(i18n.Shared(a.language(), "desktop.debug.adapter")).Width(debugAdapterPickerWidth).Height(24).Shrink(1)
}

// debugAttachOnly is true for an adapter that has no launch: the target is a
// running debuggee whose host and port the user names.
func debugAttachOnly(adapter debugAdapter) bool {
	return !adapter.Declaration.Serves("launch") && adapter.Declaration.AcceptsConnection
}

// debugAttachForm declares the host and port of the debuggee to attach to. An
// empty host means this machine.
func (a *App) debugAttachForm(c ui.C) {
	t := a.text.Debug
	ui.Row(c).FillWidth().Height(panelHeaderHeight).Shrink(0).Items(ui.Center).Gap(6).PadX(8).Children(func() {
		ui.TextField(c, &a.debugAttach.host, t.AttachHost, t.AttachHost).Grow(2)
		ui.TextField(c, &a.debugAttach.port, t.AttachPort, t.AttachPort).Grow(1)
	})
}

// debugRemotePrompt asks before attaching to an endpoint Core could not prove
// local. The answer is for this start only; closing the dialog is a refusal.
func (a *App) debugRemotePrompt(c ui.C, p *project) {
	t, d := a.text.Debug, &p.debug
	open := &p.panels.remoteOpen
	*open = d.remote != nil
	if !*open {
		return
	}
	endpoint := d.remote.endpoint
	closed := ui.Modal(c, open, t.RemoteTitle, ui.ModalSpec{}, func() {
		ui.Paragraph(c, t.RemotePrompt(endpoint), 4).Color(a.colors.Warning)
	}, func() {
		if ui.Button(c, t.RemoteCancel).Outline().Clicked() {
			*open = false
		}
		if ui.Button(c, t.RemoteAttach).Clicked() {
			c.After(func() {
				a.performed("debug.remote.attach", surfaceButton)
				a.confirmRemoteDebug(p)
			})
		}
	})
	if closed || !*open {
		d.remote = nil
	}
}

// debugBreakpointRow is one stored breakpoint line.
type debugBreakpointRow struct {
	path, file string
	short      string
	breakpoint debugBreakpoint
}

// Count the directory suffixes once per distinct script, even when
// several breakpoints or recursive calls refer to that same file.
// Only the visible caption is shortened. Menus, accessible labels and
// tooltips keep the full location.
func debugShortSourcePaths(files map[string]string) map[string]string {
	if len(files) == 0 {
		return nil
	}
	counts := make(map[string]int)
	for _, file := range files {
		path := filepath.ToSlash(file)
		for {
			_, tail, more := strings.Cut(path, "/")
			if !more {
				break
			}
			counts[path]++
			path = tail
		}
	}
	short := make(map[string]string, len(files))
	for path, file := range files {
		full := filepath.ToSlash(file)
		suffix := full
		for {
			_, tail, more := strings.Cut(suffix, "/")
			if !more || counts[tail] != 1 {
				break
			}
			suffix = tail
		}
		if suffix == full {
			short[path] = file
		} else if filepath.IsAbs(file) {
			short[path] = filepath.ToSlash(filepath.VolumeName(file)) + "/…/" + suffix
		} else {
			short[path] = "…/" + suffix
		}
	}
	return short
}

// Leave room for the status or function name. If the shortest distinct
// path is still too wide, fit its middle to the actual row allocation so
// the basename and line at the end remain visible.
func debugSourceCaption(c ui.C, full, short string, limit float32, color gfx.Color) {
	const size = 12.5
	width := c.Canvas().TextWidth(full, size)
	if width > limit {
		full = short
		width = min(limit, c.Canvas().TextWidth(full, size))
	}
	ui.Row(c).Height(debugRowHeight).Width(width + 1).MinWidth(0).Shrink(1).Draw(func(dc *ui.DrawContext) {
		text := full
		if dc.Canvas.TextWidth(text, size) > dc.Rect.Width {
			text = dc.Canvas.FitLineMiddle(short, size, 0, dc.Rect.Width)
		}
		dc.Canvas.Label(text, dc.Rect, gfx.TextStyle{Size: size, Color: dc.Fade(color)})
	})
}

// debugBreakpointList lists the stored breakpoints by file and line.
func debugBreakpointList(p *project) []debugBreakpointRow {
	d := &p.debug
	paths := make([]string, 0, len(d.breakpoints))
	counts := make(map[string]int)
	for path, points := range d.breakpoints {
		if len(points) == 0 {
			continue
		}
		counts[debugFileName(path)]++
		paths = append(paths, path)
	}
	sort.Strings(paths)
	var qualified map[string]string
	var rows []debugBreakpointRow
	for _, path := range paths {
		file := p.debugBreakpointFile(path, counts)
		if file != debugFileName(path) {
			if qualified == nil {
				qualified = make(map[string]string)
			}
			qualified[path] = file
		}
		for _, breakpoint := range d.breakpoints[path] {
			rows = append(rows, debugBreakpointRow{path: path, file: file, breakpoint: breakpoint})
		}
	}
	if short := debugShortSourcePaths(qualified); short != nil {
		for i := range rows {
			rows[i].short = short[rows[i].path]
		}
	}
	return rows
}

// debugBreakpointsHeight is the height of the breakpoints dialog's list of lines.
const debugBreakpointsHeight = 220

// debugBreakpointsDialog declares the dialog the toolbar's View Breakpoints opens, IntelliJ
// IDEA's Breakpoints dialog: the action that toggles a breakpoint on the caret's line, the
// method breakpoints, the line breakpoints and the exception filters the adapter offers.
func (a *App) debugBreakpointsDialog(c ui.C, p *project) {
	open := &p.panels.breakpointsOpen
	if !*open {
		return
	}
	t := a.text.Debug
	k := c.Part("breakpoints-dialog")
	closed := ui.Modal(k, open, t.Breakpoints, ui.ModalSpec{Width: 560}, func() {
		ui.Column(k).FillWidth().Gap(6).Children(func() {
			a.debugBreakpoints(k, p)
			a.debugExceptionsView(k, p)
		})
	}, func() {
		if ui.Button(k, i18n.Shared(a.language(), "ui.done")).Clicked() {
			*open = false
		}
	})
	if closed {
		*open = false
	}
}

// debugBreakpoints declares the toggle action and the stored breakpoints: the method names,
// then the lines. R rows navigate and expose a separate removal button.
func (a *App) debugBreakpoints(c ui.C, p *project) {
	t, d := a.text.Debug, &p.debug
	ui.Row(c).FillWidth().Height(panelHeaderHeight).Shrink(0).Items(ui.Center).Gap(6).Children(func() {
		ui.Text(c, i18n.Shared(a.language(), "native.lineBreakpoints")).Color(a.colors.Text).Weight(gfx.WeightMedium).Shrink(0)
		ui.Spacer(c)
		if ui.Button(c, t.ToggleBreakpoint).Outline().Clicked() {
			c.After(func() {
				a.performed("debug.toggleBreakpoint", surfaceButton)
				a.toggleBreakpoint(p)
			})
		}
	})
	rows := debugBreakpointList(p)
	ui.Column(c).FillWidth().Height(debugBreakpointsHeight).Shrink(0).Border(1, a.colors.Line).Clip().Children(func() {
		if len(rows) == 0 {
			a.panelMessage(c, t.NoBreakpoints, a.colors.Subtle)
			return
		}
		list := &p.panels.breakpoints
		bindBreakpointRows(c, p, list, rows)
		list.Label = func(i int) string {
			return rows[i].file + ":" + strconv.FormatInt(rows[i].breakpoint.line, 10)
		}
		ui.List(c, list, len(rows), func(row ui.ListRow) {
			spec := rows[row.Index]
			status, tint := a.breakpointStatus(p, spec.path, spec.breakpoint)
			hint := t.RemoveBreakpoint
			ark := spec.ark(p)
			if ark {
				hint = i18n.Shared(a.language(), "git.jumpToSource")
			}
			if status == "" && d.muted && ark {
				status = i18n.Shared(a.language(), "desktop.debug.breakpoint.muted")
				tint = a.colors.Subtle
			}
			if status != "" {
				// The row's tooltip is also its accessible description.
				hint = i18n.SharedFormat(a.language(), "desktop.debug.breakpoint.tooltip", map[string]string{
					"status": status, "action": hint,
				})
			}
			hint = a.debugBreakpointDetails(p, spec.path, spec.breakpoint, hint)
			if spec.short != "" || ark {
				hint = list.Label(row.Index) + "\n" + hint
			}
			row.Element.Height(debugRowHeight).PadX(10).Items(ui.Center).Gap(6).Tooltip(hint).
				Hover(ui.Look{}.Background(a.colors.Hover))
			// A disabled breakpoint is shown faded, as the earlier client's list showed it, and
			// so is every breakpoint while they are muted.
			if ark {
				icon, color := icons.CircleDot, a.theme.Danger
				if spec.breakpoint.logMessage != "" {
					icon, color = icons.Square, a.colors.Warning
				}
				if spec.breakpoint.disabled || d.muted {
					color = a.colors.Subtle
				}
				if row.Selected() {
					row.Element.Background(a.colors.Selection)
				}
				ui.Icon(row.C, icon).Size(12, 12).Shrink(0).Color(color)
			} else {
				if spec.breakpoint.disabled || d.muted {
					row.Element.Opacity(debugDisabledOpacity)
				}
				ui.Icon(row.C, icons.CircleX).Size(12, 12).Shrink(0).Color(a.theme.Danger)
			}
			if spec.short != "" {
				debugSourceCaption(row.C, spec.file, spec.short, 260, a.colors.Text)
			} else {
				name := ui.Text(row.C, spec.file).MinWidth(0).Shrink(1).FontSize(12.5).Color(a.colors.Text).Ellipsis()
				if ark && status != "" {
					// The warning can itself name another R script. Keep
					// the affected file legible beside that long message.
					name.MinWidth(min(180, c.Canvas().TextWidth(spec.file, 12.5)+1))
				}
			}
			ui.Text(row.C, ":"+strconv.FormatInt(spec.breakpoint.line, 10)).Shrink(0).FontSize(11.5).Color(a.colors.Subtle)
			if marker := breakpointMarker(spec.breakpoint, t.Breakpoint.Conditional, t.Breakpoint.LogPoint); marker != "" {
				ui.Text(row.C, marker).Shrink(0).FontSize(11.5).Color(a.colors.Accent).Ellipsis()
			}
			if status != "" {
				label := ui.Text(row.C, status).Grow(1).MinWidth(0).Shrink(1).TextEnd().
					FontSize(a.theme.Metrics.FontSizeS).Color(tint).Ellipsis().EllipsisTooltip(true)
				if spec.short != "" || ark {
					label.MinWidth(80)
				}
			}
			if ark {
				if status == "" {
					ui.Spacer(row.C)
				}
				a.debugRRemoveBreakpoint(row, p, spec, list.Label(row.Index))
			}
			a.debugBreakpointMenu(row.C, row.Element, p, spec)
			if row.Element.Clicked() {
				if ark {
					row.C.After(func() { a.goToRBreakpoint(p, spec, surfaceButton) })
				} else {
					row.C.After(func() { a.removeBreakpoint(p, spec.path, spec.breakpoint.line) })
				}
			}
		}).Scrollbars().Label(t.Breakpoints).Fill()
	})
	a.debugFunctionBreakpoints(c, p)
}

// removeBreakpoint drops one stored line and tells the active adapter.
func (a *App) removeBreakpoint(p *project, path string, line int64) {
	lines := p.debug.breakpoints[path]
	index, found := breakpointIndex(lines, line)
	if !found {
		return
	}
	lines = append(lines[:index], lines[index+1:]...)
	if len(lines) == 0 {
		delete(p.debug.breakpoints, path)
	} else {
		p.debug.breakpoints[path] = lines
	}
	if p.debug.activeSession() != nil {
		a.sendDebugBreakpoints(p, path)
	}
}

// Calls from a single file, including recursion, can keep the basename.
// An external script must not look like a file under the project root.
func debugRFrameFiles(root string, frames []core.DebugStackFrame) map[string]string {
	first := make(map[string]string)
	var files map[string]string
	for _, frame := range frames {
		path := frame.SourcePath
		if path == "" || frame.SourceReference != nil {
			continue
		}
		name := debugFileName(path)
		other := first[name]
		if other == "" {
			first[name] = path
			continue
		}
		if other == path || files[path] != "" {
			continue
		}
		if files == nil {
			files = make(map[string]string)
		}
		for _, source := range []string{other, path} {
			if relative, ok := debugScriptRelative(root, source); ok {
				files[source] = relative
			} else {
				files[source] = source
			}
		}
	}
	return files
}

func debugFrameLocation(path string, frame core.DebugStackFrame) string {
	return path + ":" + strconv.FormatInt(frame.Line, 10) + ":" + strconv.FormatInt(frame.Column, 10)
}

type debugFrameViewport struct {
	frame   *core.DebugStackFrame
	row     int
	cursor  int
	offset  float32
	mounted bool
}

// Ark can pause dozens of calls above the user's code. Reveal the
// inspected frame once, even if preceding library calls are collapsed.
// A locals refresh keeps the same stack and must not move the list.
func (d *debugState) followRFrame(c ui.C, list *ui.ListState, area ui.Box) {
	if !d.currentRFrame() {
		d.frameSession = ""
		return
	}
	session, view := d.activeSession().id, &d.frameView
	frame := &d.frames[d.vars.frame]
	row := d.vars.frame
	if (d.hideFiltered || d.foldRExternal) && !d.framesExpanded {
		for i, r := range d.frameRows {
			if r.hidden == 0 && r.frame == d.vars.frame {
				row = i
				break
			}
		}
	}
	scroll := area.ScrollState()
	switch {
	case view.frame != frame || view.row != row:
		// Declare the list before selecting: its previous length and
		// scroll range can still belong to a much shorter stack.
		*view = debugFrameViewport{frame: frame, row: row, cursor: row}
		list.Select(row)
		list.ScrollIntoView(row)
	case d.frameSession != session || view.mounted && scroll.Viewport == 0:
		// Another session used the list, or the tab was closed.
		list.Select(view.cursor)
		scroll.ScrollTo(view.offset)
	default:
		if scroll.Viewport > 0 {
			view.cursor, view.offset, view.mounted = list.Selected(), scroll.Offset, true
		}
		return
	}
	view.mounted = scroll.Viewport > 0
	d.frameSession = session
	c.Canvas().RequestFrame()
}

// debugFrames declares the left pane of Threads & Variables: the thread picker and the paused
// thread's call stack, each frame written "name (file:line)" as IntelliJ IDEA writes it and
// faded when the stepping filters match it. A click selects the frame and opens its source.
func (a *App) debugFrames(c ui.C, p *project) {
	t, d := a.text.Debug, &p.debug
	a.debugThreadPicker(c, p)
	if len(d.frames) == 0 {
		d.frameSession = ""
		message := i18n.Shared(a.language(), "debugger.stackEmpty")
		if d.activeSession() != nil {
			message = t.NoFrames
		}
		a.panelMessage(c, message, a.colors.Subtle)
		return
	}
	list := &p.panels.frames
	rows := d.debugFrameRows(d.frameRows[:0])
	d.frameRows = rows
	language := a.language()
	hiddenLabel := func(n int) string {
		return i18n.SharedFormat(language, "desktop.debug.filteredFrames", map[string]string{"count": strconv.Itoa(n)})
	}
	list.Label = func(i int) string {
		if r := rows[i]; r.hidden > 0 {
			return hiddenLabel(r.hidden)
		}
		frame := d.frames[rows[i].frame]
		if file := d.frameFiles[frame.SourcePath]; file != "" {
			return frame.Name + " (" + file + ")"
		}
		return frame.Name
	}
	area := ui.List(c, list, len(rows), func(row ui.ListRow) {
		r := rows[row.Index]
		element := row.Element.Height(debugRowHeight).PadX(10).Items(ui.Center).Gap(4).Hover(ui.Look{}.Background(a.colors.Hover))
		if r.hidden > 0 {
			// Reveal folded calls until a new stack arrives.
			if d.foldRExternal {
				ui.Icon(row.C, icons.ChevronRight).Size(14, 14).Color(a.colors.Subtle)
				element.Tooltip(i18n.Shared(language, "desktop.science.debug.showAllFrames"))
			}
			ui.Text(row.C, hiddenLabel(r.hidden)).Grow(1).Shrink(1).FontSize(12).Color(a.colors.Subtle).Ellipsis()
			if element.Clicked() {
				current := a.debugViewActionGuard(p)
				row.C.After(func() {
					if current() {
						d.framesExpanded = true
						d.frameView = debugFrameViewport{}
					}
				})
			}
			return
		}
		frame := d.frames[r.frame]
		index := r.frame
		if index == d.vars.frame {
			element.Background(a.colors.Active)
		}
		color, place := a.colors.Text, a.colors.Subtle
		if frame.IsFiltered {
			color = a.colors.Subtle
		}
		ui.Text(row.C, frame.Name).Shrink(1).FontSize(12.5).Color(color).Ellipsis()
		file, qualified := d.frameFiles[frame.SourcePath]
		if !qualified && frame.SourcePath != "" {
			file = debugFileName(frame.SourcePath)
		}
		hint := t.OpenFrame
		edited := frame.SourcePath != "" && d.activeSession().sourcePathEdited(p, frame.SourcePath)
		if edited {
			message := i18n.Shared(language, "desktop.debug.breakpoint.changed")
			hint = message
			if index == d.vars.frame {
				ui.Text(row.C, message).Shrink(1).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Warning).Ellipsis().EllipsisTooltip(true)
			} else if qualified {
				debugSourceCaption(row.C, "("+file+")", "("+d.frameShort[frame.SourcePath]+")", 180, place)
			} else {
				ui.Text(row.C, "("+file+")").Shrink(1).FontSize(12.5).Color(place).Ellipsis()
			}
		} else if frame.SourcePath != "" {
			end := ":" + strconv.FormatInt(frame.Line, 10) + ")"
			position := "(" + file + end
			if qualified {
				debugSourceCaption(row.C, position, "("+d.frameShort[frame.SourcePath]+end, 180, place)
			} else {
				ui.Text(row.C, position).Shrink(0).FontSize(12.5).Color(place)
			}
		}
		ui.Spacer(row.C)
		a.debugFrameMenu(row.C, element, p, index)
		if frame.SourcePath != "" {
			if qualified {
				location := frame.SourcePath
				if !edited {
					location = debugFrameLocation(location, frame)
				}
				hint = location + "\n" + hint
			}
			element.Tooltip(hint)
		}
		if element.Clicked() && !d.resumingRFrame() {
			session, selection := d.activeSession(), d.vars.selection
			row.C.After(func() { a.activateDebugFrame(p, session, selection, index) })
		}
	}).Scrollbars().Label(t.Frames).Fill()
	d.followRFrame(c, list, area)
}

// debugConsole declares the Console tab: the output the adapter reported for the session, in
// a list that follows new lines while it shows its end.
func (a *App) debugConsole(c ui.C, p *project) {
	d, panels := &p.debug, &p.panels
	// A condition can stop R before it prints anything. Keep that
	// transient message separate from the adapter's output history.
	if d.showingRCondition() {
		a.debugRCondition(c.Part("r-condition"), p)
		ui.Divider(c)
	}
	if len(d.output) == 0 {
		a.panelMessage(c, i18n.Shared(a.language(), "desktop.debug.consoleEmpty"), a.colors.Subtle)
		return
	}
	list := &panels.console
	if panels.consoleSeen != d.outputCount {
		if panels.consoleSeen == 0 || list.AtEnd() {
			list.ScrollToEnd()
		}
		panels.consoleSeen = d.outputCount
	}
	lines := d.output
	if panels.consoleBase != d.rOutputBase {
		list.Select(-1)
		panels.consoleBase = d.rOutputBase
	}
	if base := d.rOutputBase; base != 0 {
		list.Key = func(i int) int { return scienceRowKey(base, i) }
		list.Label = func(i int) string { return debugROutputText(lines[i], debugRLinePreview) }
	} else {
		list.Key = nil
		list.Label = func(i int) string { return lines[i] }
	}
	ui.List(c, list, len(lines), func(row ui.ListRow) {
		row.Element.Height(debugRowHeight - 4).PadX(10).Items(ui.Center)
		if d.rOutputBase != 0 {
			a.debugROutputRow(row, p, list.Label(row.Index))
			return
		}
		ui.Text(row.C, lines[row.Index]).FontSize(12.5).Color(a.colors.Text).Mono()
	}).Scrollbars().Label(i18n.Shared(a.language(), "debugger.console")).Fill()
}
