package workbench

import (
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/desktop/internal/rowkey"
	"github.com/caovc/openide/desktop/internal/treelist"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// The tabs of the Debug tool window under its toolbar, as IntelliJ IDEA names them: the threads
// and variables of the shown session and its console, then the disassembly and, for an adapter
// that reads memory, the memory. The breakpoints are the toolbar's View Breakpoints dialog.
const (
	debugSectionThreads     = "threads"
	debugSectionConsole     = "console"
	debugSectionDisassembly = "disassembly"
	debugSectionMemory      = "memory"
)

// Minimum widths of the call stack and of the pane beside it in Threads & Variables and
// Disassembly, and the share of the call stack before the user moves the divider.
const (
	debugFramesMinWidth    = 160
	debugVariablesMinWidth = 220
	debugFramesRatio       = 0.4
)

// Ark does not currently advertise disassembly. While stopped, the
// running adapter owns the tabs even if the picker changes for the next run.
func (d *debugState) showDisassemblyTab() bool {
	if session := d.activeSession(); session != nil {
		return session.adapterID != integrations.R.DebugAdapterID || d.capabilities != nil && d.capabilities.SupportsDisassembleRequest
	}
	return d.selectedAdapter < 0 || d.selectedAdapter >= len(d.adapters) || d.adapters[d.selectedAdapter].Declaration.AdapterID != integrations.R.DebugAdapterID
}

// debugSections declares the tabs and the chosen tab.
func (a *App) debugSections(c ui.C, p *project) {
	t, d := a.text.Debug, &p.debug
	lang := a.language()
	sections := []string{debugSectionThreads, debugSectionConsole}
	labels := []string{i18n.Shared(lang, "debugger.threadsAndVariables"), i18n.Shared(lang, "debugger.console")}
	if d.showDisassemblyTab() {
		sections = append(sections, debugSectionDisassembly)
		labels = append(labels, t.Disassembly)
	}
	if d.capabilities != nil && d.capabilities.SupportsReadMemoryRequest {
		sections = append(sections, debugSectionMemory)
		labels = append(labels, t.Memory)
	}
	selected := slices.Index(sections, d.section)
	if selected < 0 {
		selected, d.section = 0, debugSectionThreads
	}
	ui.Row(c).FillWidth().Height(panelHeaderHeight).Shrink(0).Items(ui.Center).PadX(6).Children(func() {
		a.toolTabsWith(c.Part("debug-tabs"), selected, labels, func(index int) { d.section = sections[index] })
		if session := d.activeSession(); session != nil && d.section == debugSectionThreads && d.state == "paused" &&
			d.vars.frame >= 0 && d.vars.frame < len(d.frames) {
			label := a.debugFrameLabel(session, d.vars.frame, d.frames[d.vars.frame].Name)
			ui.Text(c, label).Grow(1).MinWidth(0).Shrink(1).TextEnd().PadX(8).
				FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).Ellipsis().EllipsisTooltip(true)
			a.debugScienceSelectionButton(c, p)
			a.debugSciencePrintButton(c, p)
		}
	})
	ui.Divider(c)
	switch d.section {
	case debugSectionConsole:
		a.debugConsole(c, p)
	case debugSectionDisassembly:
		a.debugDisassemblyView(c, p)
	case debugSectionMemory:
		a.debugMemoryView(c, p)
	default:
		a.debugThreadsAndVariables(c, p)
	}
}

// debugThreadsAndVariables declares the Threads & Variables tab: the call stack on the left and,
// past a divider the user moves, the variables of the selected frame.
func (a *App) debugThreadsAndVariables(c ui.C, p *project) {
	a.debugBesideFrames(c, p, "variables", func() { a.debugVariablesView(c, p) })
}

// debugBesideFrames declares the thread picker and call stack on the left of a tab, as IntelliJ
// IDEA keeps them beside the variables and the disassembly, and the tab's own pane past a
// divider the user moves. The tabs share the divider, so the stack keeps its width as the user
// moves between them.
func (a *App) debugBesideFrames(c ui.C, p *project, part string, pane func()) {
	split := &p.panels.debugSplit
	if split.Ratio <= 0 {
		split.Ratio = debugFramesRatio
	}
	var frames, beside ui.Box
	ui.Row(c).Fill().Clip().Children(func() {
		frames = ui.Column(c.Part("frames")).Children(func() { a.debugFrames(c, p) })
		ui.Splitter(c, split).Mins(debugFramesMinWidth, debugVariablesMinWidth).Label(a.text.Panel.Resize)
		beside = ui.Column(c.Part(part)).Children(pane)
	})
	frames.FillHeight().MinWidth(debugFramesMinWidth).Shrink(1)
	beside.Fill().MinWidth(debugVariablesMinWidth)
}

// debugVariableLabel is the text assistive technology reads for one row.
func debugVariableLabel(node *debugVarNode) string {
	switch {
	case node.moreFor != nil:
		return "…"
	case node.value == "":
		return node.name
	}
	return node.name + " = " + node.value
}

// describe, key and label are the Tree's accessors for the flattened rows.
func (v *debugVariables) describe(i int) ui.TreeNode {
	node := v.rows[i]
	return ui.TreeNode{Depth: node.depth, Branch: node.ref > 0 && node.moreFor == nil, Expanded: node.expanded, Selected: node == v.selected}
}

func (v *debugVariables) key(i int) int {
	node := v.rows[i]
	if node.id == 0 {
		v.nextID++
		node.id = v.nextID
	}
	return node.id
}

func (v *debugVariables) label(i int) string { return debugVariableLabel(v.rows[i]) }

// debugVariablesView declares the right pane of Threads & Variables: the field that evaluates an
// expression or adds it as a watch, the watches, and the tree or the JSON text of the selected
// frame's variables with the field that edits the selected one.
func (a *App) debugVariablesView(c ui.C, p *project) {
	t, d := a.text.Debug, &p.debug
	v := &d.vars
	a.debugEvaluateField(c, p)
	a.debugExceptionInfo(c, p)
	a.debugWatchView(c, p)
	if v.registersScope() != nil || v.failure != "" {
		ui.Row(c).FillWidth().Height(panelHeaderHeight).Shrink(0).Items(ui.Center).Gap(6).PadX(8).Children(func() {
			a.debugRegistersTabs(c, p)
			if v.failure != "" {
				ui.Text(c, v.failure).Shrink(1).FontSize(a.theme.Metrics.FontSizeS).Color(a.theme.Danger).Ellipsis().EllipsisTooltip(true)
				if d.activeSession() != nil && d.state == "paused" && !v.loading && len(v.scopes) == 0 &&
					!d.resumedThreads[d.selectedThread] && (len(d.frames) != 0 || d.pausedThread != nil) {
					if ui.Button(c.Part("inspection-retry"), i18n.Shared(a.language(), "ui.retry")).Small().Outline().Disabled(d.busyRLocals()).Clicked() {
						c.After(a.retryDebugInspection(p))
					}
				}
			}
		})
	}
	switch {
	case d.activeSession() == nil || len(v.scopes) == 0 && (v.json || v.evaluation == nil && len(v.watchRoots) == 0):
		message := t.NoVariables
		if v.loading {
			message = t.LoadingVariables
		}
		a.panelMessage(c, message, a.colors.Subtle)
		return
	case v.json:
		a.debugVariablesJSON(c, p)
	default:
		a.debugVariablesTree(c, p)
	}
	a.debugVariableEdit(c, p)
	a.debugVariableBreak(c, p)
}

// Capture which failure the user saw. A retry from an earlier paint cannot
// race a new stack request or a simultaneous manual refresh.
func (a *App) retryDebugInspection(p *project) func() {
	d := &p.debug
	current := a.debugVariableActionGuard(p, true)
	thread, stack := d.selectedThread, len(d.frames) == 0
	return func() {
		if !current() || d.vars.loading || d.vars.failure == "" || len(d.vars.scopes) != 0 ||
			d.selectedThread != thread || stack != (len(d.frames) == 0) {
			return
		}
		if stack {
			a.inspectDebugStack(p, thread)
		} else if d.currentRFrame() {
			a.refreshScienceDebugLocals(p, false)
		} else {
			a.inspectDebugScopes(p)
		}
	}
}

func (a *App) debugVariablesTree(c ui.C, p *project) {
	t := a.text.Debug
	v := &p.debug.vars
	if v.tree.Node == nil {
		v.tree.Node, v.tree.Key, v.tree.Label = v.describe, v.key, v.label
		v.tree.RowHeight, v.tree.Indent = debugRowHeight, treelist.Indent
	}
	if filter := v.filter; filter != nil && !v.registersView {
		a.debugRVariableSearch(c.Part("r-filter"), v, filter)
	}
	rows := v.filteredRVariables()
	if len(rows) == 0 && v.filter != nil && v.filter.term != "" {
		a.panelMessage(c, i18n.Shared(a.language(), "desktop.science.debug.noVisibleMatches"), a.colors.Subtle)
		return
	}
	ui.Tree(c, &v.tree, len(rows), v.label, func(i int) {
		node := rows[i]
		if node.moreFor != nil {
			a.debugVariableStatusRow(c, node, t.LoadingVariables, t.LoadMore)
			return
		}
		a.debugVariableRow(c, p, v.tree.RowID(i), node)
	}).Scrollbars().Grow(1).FillWidth()
	if i, ok := v.tree.Toggled(); ok && i < len(rows) {
		node := rows[i]
		current := a.debugVariableActionGuard(p, true)
		c.After(func() {
			if !current() {
				return
			}
			if node.expanded {
				a.collapseDebugNode(p, node)
			} else {
				a.expandDebugNode(p, node)
			}
		})
	}
	if i, ok := v.tree.Chosen(); ok && i < len(rows) {
		node := rows[i]
		current := a.debugVariableActionGuard(p, node.moreFor != nil)
		c.After(func() {
			if current() {
				a.chooseDebugVariable(p, node)
			}
		})
	}
}

// debugVariableRow draws the tree icon, name and any type or value returned
// by the adapter. A scope has a name only.
func (a *App) debugVariableRow(c ui.C, p *project, row gfx.ID, node *debugVarNode) {
	icon, tint := icons.Variable, a.colors.Subtle
	r := p.debug.rWatchSession() != nil
	switch {
	case node.scope && node.resultOf != nil && node.resultOf.tree == node:
		icon = icons.Eye
	case node.scope:
		icon = icons.Folder
	case r && node.typeName != "":
		icon, tint = a.debugRTypeIcon(node.typeName)
	case node.ref > 0:
		icon = icons.Braces
	}
	glyph := ui.Icon(c, icon).Size(treelist.Icon, treelist.Icon).Shrink(0).Color(tint)
	if r && node.ref <= 0 {
		// Viva reserves disclosure space only for branches. Keep R leaves
		// aligned with expandable objects at the same depth.
		glyph.MarginLeft(treeChevron)
	}
	local := (!node.scope || node.resultOf != nil) && p.debug.currentRFrame()
	caption := node.name
	if local {
		// Ark preserves column names, even line breaks and suffixes that
		// distinguish two long headings. Keep the original in the menu and
		// tree label, and reserve space for the value on this one line.
		if strings.IndexFunc(caption, unicode.IsControl) >= 0 {
			quoted := strconv.Quote(caption)
			caption = quoted[1 : len(quoted)-1]
		}
		caption = c.Canvas().FitLineMiddle(caption, 12.5, gfx.WeightMedium, 148)
	}
	name := ui.Text(c, caption).Shrink(0).FontSize(12.5).Color(treelist.Text(a.colors.Dark)).Weight(gfx.WeightMedium).LabelFor(row)
	if local {
		name.MinWidth(0).Shrink(1).Ellipsis()
		if caption != node.name {
			name.OverflowTooltip(node.name)
		} else {
			name.EllipsisTooltip(true)
		}
	}
	a.debugVariableMenu(c, name, p, node)
	if node.scope || (node.value == "" && node.typeName == "") {
		return
	}
	ui.Text(c, "=").Shrink(0).FontSize(12.5).Color(a.colors.Subtle)
	if label := debugTypeCaption(node.typeName, node.value, r); label != "" {
		kind := ui.Text(c, label).Shrink(0).FontSize(12.5).Color(a.colors.Subtle)
		if local {
			kind.MaxWidth(100).MinWidth(0).Shrink(1).Ellipsis().EllipsisTooltip(true)
		}
	}
	if node.value != "" {
		value := ui.Text(c, node.value).Shrink(1).FontSize(12.5).Color(a.colors.Text).Ellipsis().Mono()
		if local {
			value.MinWidth(0).EllipsisTooltip(true)
		}
	}
}

// debugVariableStatusRow is the last row of a container that has more children,
// is loading them or failed: it loads the next page when clicked.
func (a *App) debugVariableStatusRow(c ui.C, node *debugVarNode, loading, more string) {
	container := node.moreFor.container
	text, color := more, a.colors.Accent
	switch {
	case container.failure != "":
		text, color = container.failure, a.theme.Danger
	case container.loading:
		text, color = loading, a.colors.Subtle
	}
	ui.Text(c, text).Shrink(1).FontSize(12).Color(color).Ellipsis()
}

// chooseDebugVariable selects a row, or loads the next page for the status row.
func (a *App) chooseDebugVariable(p *project, node *debugVarNode) {
	v := &p.debug.vars
	if node.moreFor != nil {
		if node.moreFor.container.failure != "" {
			node.moreFor.container.failure = ""
		}
		a.loadDebugContainer(p, node.moreFor)
		return
	}
	v.selected = node
}

// debugVariablesJSON shows the loaded variables as JSON text. The text is
// rebuilt only when the tree changed.
func (a *App) debugVariablesJSON(c ui.C, p *project) {
	v := &p.debug.vars
	if v.jsonVersion != v.version || v.jsonLines == nil {
		v.jsonLines = strings.Split(debugJSONText(v.scopes), "\n")
		v.jsonVersion = v.version
	}
	lines := v.jsonLines
	v.jsonList.Label = func(i int) string { return lines[i] }
	ui.List(c, &v.jsonList, len(lines), func(row ui.ListRow) {
		row.Element.Height(debugRowHeight).PadX(10).Items(ui.Center)
		ui.Text(row.C, lines[row.Index]).FontSize(12.5).Color(a.colors.Text).Mono()
	}).Scrollbars().Label(a.text.Debug.ViewJSON).FillWidth().Grow(1)
}

// debugVariableEdit declares the field that gives the selected variable a new
// value. It is shown only for a variable Core would let the user change.
func (a *App) debugVariableEdit(c ui.C, p *project) {
	t, d := a.text.Debug, &p.debug
	v := &d.vars
	if !canEditDebugVariable(d, v.selected) || v.json {
		return
	}
	if v.edit.node != v.selected {
		v.edit.node = v.selected
		v.edit.field.SetText(v.selected.value)
	}
	ui.Divider(c)
	ui.Row(c).FillWidth().Height(panelHeaderHeight).Shrink(0).Items(ui.Center).Gap(6).PadX(8).Children(func() {
		ui.Text(c, v.selected.name).Shrink(0).FontSize(12.5).Color(a.colors.Text).Weight(gfx.WeightMedium)
		ui.TextField(c, &v.edit.field, t.EditValue, t.EditValue).Grow(1)
		if ui.Button(c, t.SetValue).Clicked() {
			c.After(a.submitDebugVariableEdit(p))
		}
	})
}

func (a *App) submitDebugVariableEdit(p *project) func() {
	v := &p.debug.vars
	current := a.debugVariableActionGuard(p, true)
	node, text := v.selected, v.edit.field.Text()
	return func() {
		if current() && !v.json && v.selected == node && v.edit.node == node && v.edit.field.Text() == text {
			a.setDebugVariable(p, node, text)
		}
	}
}

// The final view keeps the last negotiated filters for the next run.
// Its owner uses the packaged declaration ID, not a newly selected adapter.
func (d *debugState) arkFiltersForNextRun() bool {
	owner := d.exceptions.owner
	return d.activeSession() == nil && d.capabilities != nil && len(d.capabilities.ExceptionBreakpointFilters) > 0 &&
		owner.plugin == scienceArkID && owner.version != "" && owner.adapter == integrations.R.DebugAdapterID
}

// Translate only the filters shipped by Ark. Another adapter, or a
// custom Ark build using the same id with different semantics, keeps
// its original label and description.
func debugExceptionText(lang i18n.Language, adapterID string, filter core.DebugExceptionFilter) (string, string) {
	if adapterID == integrations.R.DebugAdapterID {
		switch filter.Filter {
		case "error":
			if filter.Label == "Errors" && filter.Description == "Break on uncaught R errors" {
				return i18n.Shared(lang, "desktop.problems.severity.error"), i18n.Shared(lang, "desktop.science.debug.errorHint")
			}
		case "warning":
			if filter.Label == "Warnings" && filter.Description == "Break on R warnings" {
				return i18n.Shared(lang, "desktop.problems.severity.warning"), i18n.Shared(lang, "desktop.science.debug.warningHint")
			}
		case "interrupt":
			if filter.Label == "Interrupts" && filter.Description == "Break when execution is interrupted" {
				return i18n.Shared(lang, "desktop.science.debug.interrupts"), i18n.Shared(lang, "desktop.science.debug.interruptHint")
			}
		}
	}
	return filter.Label, filter.Description
}

func (a *App) changeDebugExceptionFilter(p *project, filter core.DebugExceptionFilter, enabled bool) func() {
	current, capabilities := a.debugViewActionGuard(p), p.debug.capabilities
	return func() {
		if current() && capabilities != nil && capabilities == p.debug.capabilities &&
			slices.Contains(capabilities.ExceptionBreakpointFilters, filter) {
			a.setDebugException(p, filter.Filter, enabled)
		}
	}
}

// debugExceptionsView declares the breakpoints dialog's exception breakpoints: one checkbox per
// filter the adapter offers. The choice is the user's and outlives the session.
func (a *App) debugExceptionsView(c ui.C, p *project) {
	t, d := a.text.Debug, &p.debug
	ui.Text(c, t.Exceptions).Color(a.colors.Text).Weight(gfx.WeightMedium)
	if d.capabilities == nil || len(d.capabilities.ExceptionBreakpointFilters) == 0 {
		ui.Text(c, t.NoExceptionFilters).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle)
		return
	}
	adapterID := ""
	if session := d.activeSession(); session != nil {
		adapterID = session.adapterID
	} else if d.arkFiltersForNextRun() {
		adapterID = integrations.R.DebugAdapterID
		note := i18n.SharedFormat(a.language(), "desktop.science.debug.filtersNext", map[string]string{"version": d.exceptions.owner.version})
		tint := a.colors.Subtle
		if d.muted {
			note, tint = i18n.Shared(a.language(), "desktop.debug.breakpoint.muted"), a.colors.Warning
		}
		ui.Text(c, note).FontSize(a.theme.Metrics.FontSizeS).Color(tint).Ellipsis().EllipsisTooltip(true)
	}
	ui.Column(c).FillWidth().Gap(4).PadX(8).Children(func() {
		// The filters are the adapter's own list, which nothing keeps free of repeats.
		var keys rowkey.Keys
		for _, filter := range d.capabilities.ExceptionBreakpointFilters {
			enabled := d.exceptions.exceptionEnabled(filter)
			label, description := debugExceptionText(a.language(), adapterID, filter)
			check := ui.Checkbox(c.Key(keys.Next(filter.Filter)), &enabled, label)
			if description != "" {
				check = check.Tooltip(description)
			}
			if check.Clicked() {
				c.After(a.changeDebugExceptionFilter(p, filter, enabled))
			}
		}
	})
}

// debugDisassemblyView declares the Disassembly tab: the call stack on the left, as in Threads &
// Variables, and the instructions of the selected frame beside it. Choosing another frame
// shows that frame's code.
func (a *App) debugDisassemblyView(c ui.C, p *project) {
	a.debugBesideFrames(c, p, "disassembly", func() { a.debugInstructions(c, p) })
}

// debugInstructions declares the instruction window of the selected frame as IntelliJ IDEA
// shows it: no actions of its own. The toolbar's steps take one instruction while the tab is
// shown (see debugStepGranularity), the toolbar's More menu goes back to the current
// instruction, scrolling to either end loads more code, and a click in the gutter sets or
// removes an instruction breakpoint, drawn as the editor draws a line breakpoint.
func (a *App) debugInstructions(c ui.C, p *project) {
	t, d := a.text.Debug, &p.debug
	w := &d.disassembly
	if !canDisassemble(d) {
		a.panelMessage(c, t.NoDisassembly, a.colors.Subtle)
		return
	}
	if len(w.rows) == 0 && !w.loading && w.failure == "" {
		// Ask on this paint, as the memory section does: the section is also shown by a menu's
		// Show Disassembly, after which an ordinary paint declares it, and a deferred callback
		// of an ordinary paint is dropped. The load marks itself loading before it returns.
		a.loadDisassembly(p)
	}
	if w.failure != "" {
		ui.Row(c).FillWidth().Height(panelHeaderHeight).Shrink(0).Items(ui.Center).Gap(8).PadX(10).Children(func() {
			ui.Text(c, w.failure).Shrink(1).FontSize(a.theme.Metrics.FontSizeS).Color(a.theme.Danger).Ellipsis()
			// A failed load is not asked again by itself; this asks once more.
			if ui.Button(c.Part("disassembly-retry"), i18n.Shared(a.language(), "desktop.debug.disassemblyRetry")).Small().Outline().Disabled(w.loading).Clicked() {
				c.After(func() {
					a.performed("debug.disassembly.retry", surfaceButton)
					a.retryDisassembly(p)
				})
			}
		})
	}
	if len(w.rows) == 0 {
		if w.loading {
			a.panelMessage(c, t.LoadingVariables, a.colors.Subtle)
		}
		return
	}
	// The last paint's rows say whether the user scrolled to an end; asked on this paint for
	// the same reason as the first window.
	a.loadDisassemblyAtEdges(p)
	rows := w.rows
	breakpoints := d.capabilities.SupportsInstructionBreakpoints
	execution := a.colors.Accent
	execution.Alpha *= debugExecutionAlpha
	w.list.Label = func(i int) string { return rows[i].Address + " " + rows[i].Instruction }
	ui.List(c, &w.list, len(rows), func(row ui.ListRow) {
		instruction := rows[row.Index]
		current := strings.EqualFold(strings.TrimSpace(instruction.Address), strings.TrimSpace(w.anchor))
		element := row.Element.Height(debugRowHeight).PadSides(0, 10, 0, 4).Items(ui.Center).Gap(10)
		if current {
			element.Background(execution)
		}
		if breakpoints {
			a.debugInstructionGutter(row.C, p, instruction.Address)
		}
		ui.Text(row.C, instruction.Address).Shrink(0).FontSize(12).Color(a.colors.Subtle).Mono()
		if instruction.Symbol != "" {
			ui.Text(row.C, instruction.Symbol).Shrink(0).FontSize(12).Color(a.colors.Accent)
		}
		ui.Text(row.C, instruction.Instruction).Grow(1).Shrink(1).FontSize(12.5).Color(a.colors.Text).Mono().Ellipsis()
		if instruction.SourcePath != "" && instruction.Line != nil {
			ui.Text(row.C, debugFileName(instruction.SourcePath)+":"+strconv.FormatInt(*instruction.Line, 10)).Shrink(0).FontSize(11.5).Color(a.colors.Subtle)
		}
		a.debugInstructionMenu(row.C, row.Element, p, instruction)
	}).Scrollbars().Label(t.Disassembly).FillWidth().Grow(1)
}

// debugInstructionGutter declares the breakpoint mark at the start of one instruction's row,
// the dot the editor's gutter draws for a line breakpoint: filled while the instruction has a
// breakpoint, an outline while the breakpoints are muted, and a faint dot under the pointer
// where a click would set one. A click sets or removes the breakpoint.
func (a *App) debugInstructionGutter(c ui.C, p *project, address string) {
	d := &p.debug
	lang := a.language()
	index := slices.IndexFunc(d.instructionBreakpoints, func(b core.DebugInstructionBreakpoint) bool {
		return b.InstructionReference == address
	})
	label := i18n.Shared(lang, "debugger.disassembly.setBreakpoint")
	if index >= 0 {
		label = i18n.Shared(lang, "debugger.disassembly.removeBreakpoint")
	}
	k := c.Part("insn-bp")
	// The dot is the target; its pointer region reaches the whole gutter cell of the row.
	reach := float32(debugRowHeight-debugGutterDot) / 2
	dot := ui.Column(k).Width(debugGutterDot).Height(debugGutterDot).Shrink(0).Radius(debugGutterDot/2).
		HitWith(ui.ID(k), label, gfx.HitOptions{Role: gfx.RoleButton, Cursor: gfx.PointerCursorHand}).
		HitOutset(reach, 4, reach, 4)
	color := a.theme.Danger
	switch {
	case index < 0:
		faint := color
		faint.Alpha *= debugGutterHintAlpha
		dot.Hover(ui.Look{}.Background(faint))
	case d.muted || !d.instructionBreakpoints[index].Enabled:
		dot.Border(debugGutterRing, color)
	default:
		dot.Background(color)
	}
	if dot.Clicked() {
		c.After(func() {
			a.performed("debug.instruction.toggleBreakpoint", surfaceButton)
			a.toggleInstructionBreakpoint(p, address)
		})
	}
}
