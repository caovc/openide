package workbench

import (
	"context"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// debugBreakpoint is one source breakpoint of a file. The line is one-based. A condition
// stops only when the expression holds, a hit condition stops on a count, and a log
// message turns the breakpoint into a log point that prints instead of stopping. Core
// validates none of them: the adapter decides what it supports. A disabled breakpoint keeps
// its line and options; Core leaves it out of what it sends to the adapter.
type debugBreakpoint struct {
	line         int64
	disabled     bool
	condition    string
	hitCondition string
	logMessage   string
}

// debugBreakpointEdit is the open breakpoint editor: the breakpoint it edits and the
// text the user is changing. The edit is applied only on Save.
type debugBreakpointEdit struct {
	newPoint     *debugRGutterPoint
	open         bool
	path         string
	line         int64
	original     debugBreakpoint
	condition    ui.Field
	hitCondition ui.Field
	logMessage   ui.Field
}

func (edit *debugBreakpointEdit) setFields(condition, hits, message string) {
	edit.condition.SetText(condition)
	edit.hitCondition.SetText(hits)
	edit.logMessage.SetText(message)
}

// Keep the exact draft and its enabled state with the button press.
// Tab and IME input can change any field before the pointer is released.
type breakpointSaveTarget struct {
	path    string
	point   debugBreakpoint
	enabled bool
}

func (edit *debugBreakpointEdit) target(a *App, p *project) breakpointSaveTarget {
	return breakpointSaveTarget{
		path: edit.path, enabled: edit.canSave(a, p),
		point: debugBreakpoint{line: edit.line, condition: edit.condition.Text(),
			hitCondition: edit.hitCondition.Text(), logMessage: edit.logMessage.Text()},
	}
}

func (edit debugBreakpointEdit) usesArk(p *project) bool {
	session := p.debug.activeSession()
	return integrations.ForSource(edit.path) == &integrations.R && (session == nil || session.adapterID == integrations.R.DebugAdapterID)
}

// Ark treats an invalid counter as an unconditional stop and reports
// the parse error on every hit. Other adapters can accept comparisons.
func (edit *debugBreakpointEdit) validHitCount(p *project) bool {
	value := strings.TrimSpace(edit.hitCondition.Text())
	if value == "" || !edit.usesArk(p) {
		return true
	}
	_, err := strconv.ParseUint(strings.TrimPrefix(value, "+"), 10, 64)
	return err == nil
}

// breakpointIndex finds where line sits in the sorted breakpoints of one file.
func breakpointIndex(lines []debugBreakpoint, line int64) (int, bool) {
	index := sort.Search(len(lines), func(i int) bool { return lines[i].line >= line })
	return index, index < len(lines) && lines[index].line == line
}

// sourceBreakpoints is the file's breakpoints in the form Core sends to the adapter.
func sourceBreakpoints(lines []debugBreakpoint) []core.DebugSourceBreakpoint {
	points := make([]core.DebugSourceBreakpoint, 0, len(lines))
	for _, line := range lines {
		points = append(points, core.DebugSourceBreakpoint{
			Line:         line.line,
			Enabled:      !line.disabled,
			Condition:    line.condition,
			HitCondition: line.hitCondition,
			LogMessage:   line.logMessage,
		})
	}
	return points
}

// breakpointMarker is the short mark a row shows for the options a breakpoint carries.
func breakpointMarker(line debugBreakpoint, conditional, logPoint string) string {
	var marks []string
	if line.condition != "" || line.hitCondition != "" {
		marks = append(marks, conditional)
	}
	if line.logMessage != "" {
		marks = append(marks, logPoint)
	}
	return strings.Join(marks, " ")
}

// openBreakpointEdit opens the editor on one breakpoint, copying its current options.
func (a *App) openBreakpointEdit(p *project, path string, line int64) {
	lines := p.debug.breakpoints[path]
	index, found := breakpointIndex(lines, line)
	if !found {
		return
	}
	current := lines[index]
	p.debug.breakpointEdit = debugBreakpointEdit{
		open:     true,
		path:     path,
		line:     line,
		original: current,
	}
	p.debug.breakpointEdit.setFields(current.condition, current.hitCondition, current.logMessage)
}

// saveBreakpointEdit stores the edited options and, with a session, sends the file's
// breakpoints to the adapter again. A breakpoint removed while the editor was open is
// left alone.
func (a *App) saveBreakpointEdit(p *project) {
	edit := &p.debug.breakpointEdit
	target := edit.target(a, p)
	if !target.enabled {
		return
	}
	point, path := target.point, target.path
	point.condition = strings.TrimSpace(point.condition)
	point.hitCondition = strings.TrimSpace(point.hitCondition)
	point.logMessage = strings.TrimSpace(point.logMessage)
	lines := p.debug.breakpoints[path]
	index, _ := breakpointIndex(lines, point.line)
	if edit.newPoint != nil {
		if p.debug.breakpoints == nil {
			p.debug.breakpoints = make(map[string][]debugBreakpoint)
		}
		p.debug.breakpoints[path] = slices.Insert(lines, index, point)
	} else {
		point.disabled = edit.original.disabled
		lines[index] = point
	}
	*edit = debugBreakpointEdit{}
	if p.debug.activeSession() != nil {
		a.sendDebugBreakpoints(p, path)
	}
}

// setBreakpointEnabled enables or disables one line breakpoint and, with a session, sends the
// file's breakpoints to the adapter again.
func (a *App) setBreakpointEnabled(p *project, path string, line int64, enabled bool) {
	lines := p.debug.breakpoints[path]
	index, found := breakpointIndex(lines, line)
	if !found || lines[index].disabled == !enabled {
		return
	}
	lines[index].disabled = !enabled
	if p.debug.activeSession() != nil {
		a.sendDebugBreakpoints(p, path)
	}
}

// debugBreakpointEditor declares the breakpoint editor modal while it is open.
func (a *App) debugBreakpointEditor(c ui.C, p *project) {
	edit := &p.debug.breakpointEdit
	if !edit.open {
		return
	}
	t := a.text.Debug.Breakpoint
	open := true
	name := debugFileName(edit.path)
	title := t.Title(name, strconv.FormatInt(edit.line, 10))
	spec := ui.ModalSpec{Width: 460}
	if file := p.debugBreakpointFile(edit.path, nil); file != name {
		spec.Description = file
	}
	closed := ui.Modal(c, &open, title, spec, func() {
		ui.Column(c.Part("breakpoint-editor")).FillWidth().Gap(10).Children(func() {
			if edit.newPoint != nil {
				hint, color := i18n.Shared(a.language(), "desktop.science.debug.addPointHint"), a.colors.Subtle
				if !edit.newPoint.current(a, p) {
					hint, color = i18n.Shared(a.language(), "desktop.science.debug.addPointChanged"), a.colors.Warning
				}
				ui.Wrap(c, hint).FillWidth().FontSize(a.theme.Metrics.FontSizeS).LineHeight(18).MinHeight(36).Color(color)
			}
			ui.TextField(c.Part("condition"), &edit.condition, t.Condition, t.ConditionPlaceholder).FillWidth()
			ark, placeholder := edit.usesArk(p), t.HitConditionPlaceholder
			if ark {
				placeholder = i18n.Shared(a.language(), "desktop.science.debug.hitCountPlaceholder")
			}
			ui.TextField(c.Part("hit-condition"), &edit.hitCondition, t.HitCondition, placeholder).FillWidth()
			if ark {
				hint, color := i18n.Shared(a.language(), "desktop.science.debug.hitCountHint"), a.colors.Subtle
				if !edit.validHitCount(p) {
					hint, color = i18n.Shared(a.language(), "desktop.science.debug.hitCountInvalid"), a.theme.Danger
				}
				ui.Wrap(c, hint).FillWidth().FontSize(a.theme.Metrics.FontSizeS).LineHeight(18).MinHeight(36).Color(color)
			}
			ui.TextField(c.Part("log-message"), &edit.logMessage, t.LogMessage, t.LogMessagePlaceholder).FillWidth()
		})
	}, func() {
		if ui.Button(c, t.Cancel).Outline().Clicked() {
			c.After(func() { p.debug.breakpointEdit = debugBreakpointEdit{} })
		}
		target := edit.target(a, p)
		hit := actionTargetID(c, "save-breakpoint", target)
		if ui.Button(c, t.Save).Hit(hit, t.Save).Disabled(!target.enabled).Clicked() {
			c.After(func() {
				if a.project == p && target.enabled && edit.target(a, p) == target {
					a.saveBreakpointEdit(p)
				}
			})
		}
	})
	if closed || !open {
		c.After(func() { p.debug.breakpointEdit = debugBreakpointEdit{} })
	}
}

// Ark rejects setFunctionBreakpoints. Use the running adapter until
// it exits, even if another adapter is selected for the next launch.
func (d *debugState) arkNeedsLineBreakpoints() bool {
	if session := d.activeSession(); session != nil {
		return session.adapter.isPackagedArk()
	}
	return d.selectedAdapter >= 0 && d.selectedAdapter < len(d.adapters) && d.adapters[d.selectedAdapter].isPackagedArk()
}

// addFunctionBreakpoint adds the typed method name. A duplicate or an empty name changes
// nothing; with a session the full set goes to the adapter again.
func (a *App) addFunctionBreakpoint(p *project) {
	if p.debug.arkNeedsLineBreakpoints() {
		return
	}
	name := strings.TrimSpace(p.debug.functionName)
	p.debug.functionName = ""
	if name == "" {
		return
	}
	for _, existing := range p.debug.functionBreakpoints {
		if existing.Name == name {
			return
		}
	}
	p.debug.functionBreakpoints = append(p.debug.functionBreakpoints, core.DebugFunctionBreakpoint{Name: name, Enabled: true})
	a.sendFunctionBreakpoints(p)
}

// removeFunctionBreakpoint drops one named breakpoint and tells the active adapter.
func (a *App) removeFunctionBreakpoint(p *project, index int) {
	if index < 0 || index >= len(p.debug.functionBreakpoints) {
		return
	}
	p.debug.functionBreakpoints = slices.Delete(p.debug.functionBreakpoints, index, index+1)
	a.sendFunctionBreakpoints(p)
}

// sendFunctionBreakpoints replaces the session's function breakpoints; without a session
// they are sent at launch instead.
func (a *App) sendFunctionBreakpoints(p *project) {
	if p == nil || p.debug.activeSession() == nil {
		return
	}
	session := p.debug.activeSession()
	if session.adapter.isPackagedArk() {
		return
	}
	breakpoints := slices.Clone(p.debug.functionBreakpoints)
	a.replaceDebugBreakpoints(p, session, &session.functionRevision, func(ctx context.Context) (core.DebugUpdate, error) {
		return a.kernel.SetDebugFunctionBreakpoints(ctx, session.id, breakpoints)
	})
}

// debugFunctionBreakpoints declares the name field and the list of method breakpoints. A row
// removes its breakpoint when clicked.
func (a *App) debugFunctionBreakpoints(c ui.C, p *project) {
	t := a.text.Debug.Breakpoint
	if p.debug.arkNeedsLineBreakpoints() {
		note := i18n.Shared(a.language(), "desktop.science.debug.functionLine")
		ui.Text(c, note).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).Ellipsis().EllipsisTooltip(true)
		if len(p.debug.functionBreakpoints) > 0 {
			ui.Text(c, i18n.Shared(a.language(), "desktop.science.debug.otherFunctions")).Color(a.colors.Text).Weight(gfx.WeightMedium)
		}
	} else {
		ui.Text(c, t.FunctionName).Color(a.colors.Text).Weight(gfx.WeightMedium)
		ui.Row(c).FillWidth().Height(debugRowHeight + 4).Shrink(0).Items(ui.Center).Gap(6).PadX(8).Children(func() {
			ui.TextField(c.Part("function-name"), &p.debug.functionName, t.FunctionName, t.FunctionPlaceholder).Grow(1)
			if ui.Button(c.Part("add-function"), t.AddFunction).Outline().Disabled(strings.TrimSpace(p.debug.functionName) == "").Clicked() {
				c.After(func() { a.addFunctionBreakpoint(p) })
			}
		})
	}
	for index, breakpoint := range p.debug.functionBreakpoints {
		index, name := index, breakpoint.Name
		ui.Row(c).FillWidth().Height(debugRowHeight).Shrink(0).PadX(8).Items(ui.Center).Children(func() {
			if ui.Button(c.Key("function-"+strconv.Itoa(index)), t.FunctionRow(name)).Small().Outline().Tooltip(t.RemoveFunction).Clicked() {
				c.After(func() { a.removeFunctionBreakpoint(p, index) })
			}
		})
	}
}

// toggleInstructionBreakpoint adds or removes the breakpoint on one instruction address, then
// sends the full set to the adapter when there is a session. Breakpoints of an earlier process
// are never replayed: their addresses are valid for one run only.
func (a *App) toggleInstructionBreakpoint(p *project, reference string) {
	reference = strings.TrimSpace(reference)
	if reference == "" {
		return
	}
	breakpoints := p.debug.instructionBreakpoints
	index := slices.IndexFunc(breakpoints, func(b core.DebugInstructionBreakpoint) bool {
		return b.InstructionReference == reference
	})
	if index >= 0 {
		p.debug.instructionBreakpoints = slices.Delete(breakpoints, index, index+1)
	} else {
		p.debug.instructionBreakpoints = append(breakpoints, core.DebugInstructionBreakpoint{InstructionReference: reference, Enabled: true})
	}
	if p.debug.activeSession() != nil {
		a.sendInstructionBreakpoints(p)
	}
}

// sendInstructionBreakpoints replaces the session's instruction breakpoints.
func (a *App) sendInstructionBreakpoints(p *project) {
	if p == nil || p.debug.activeSession() == nil {
		return
	}
	session := p.debug.activeSession()
	breakpoints := slices.Clone(p.debug.instructionBreakpoints)
	a.replaceDebugBreakpoints(p, session, &session.instructionRevision, func(ctx context.Context) (core.DebugUpdate, error) {
		return a.kernel.SetDebugInstructionBreakpoints(ctx, session.id, breakpoints)
	})
}

// debugDataBreakpoint is a data breakpoint with the flag Core gave its identity. An identity that
// does not persist is dropped when the session ends, so it is never sent to a later session.
type debugDataBreakpoint struct {
	core.DebugDataBreakpoint
	persist bool
}

type debugDataOwner struct {
	plugin, version, declaration, adapter string
}

func (s *debugSession) dataOwner() debugDataOwner {
	return debugDataOwner{s.adapter.PluginID, s.adapter.Version, s.adapter.Declaration.ID, s.adapterID}
}

// Each live adapter keeps the set it actually received. Save individual
// changes for future launches, without replacing a sibling session's set
// or resurrecting a point removed in another session.
func (d *debugState) saveDataBreakpoint(point debugDataBreakpoint, remove bool) {
	if !point.persist {
		return
	}
	owner := d.activeSession().dataOwner()
	points := d.savedDataBreakpoints[owner]
	index := slices.IndexFunc(points, func(bp debugDataBreakpoint) bool { return bp.DataID == point.DataID })
	if remove {
		if index >= 0 {
			d.savedDataBreakpoints[owner] = slices.Delete(points, index, index+1)
		}
		return
	}
	if index >= 0 {
		points[index] = point
		return
	}
	if d.savedDataBreakpoints == nil {
		d.savedDataBreakpoints = make(map[debugDataOwner][]debugDataBreakpoint)
	}
	d.savedDataBreakpoints[owner] = append(points, point)
}

func (d *debugState) dataBreakpointSet() []core.DebugDataBreakpoint {
	points := make([]core.DebugDataBreakpoint, 0, len(d.dataBreakpoints))
	for _, point := range d.dataBreakpoints {
		points = append(points, point.DebugDataBreakpoint)
	}
	return points
}

// dataBreakpointAccess picks the access a "break when the value changes" breakpoint uses: write
// when the adapter offers it, else the first access it offers.
func dataBreakpointAccess(types []string) string {
	if slices.Contains(types, "write") {
		return "write"
	}
	if len(types) > 0 {
		return types[0]
	}
	return ""
}

// requestDataBreakpoint asks the adapter for the identity of a paused variable. The answer comes back
// as an operation result and is stored by addDataBreakpoint.
func (a *App) requestDataBreakpoint(p *project, name string, variablesReference int64) {
	if p == nil || a.project != p || a.closingProject || p.debug.state != "paused" || p.debug.activeSession() == nil ||
		p.debug.capabilities == nil || !p.debug.capabilities.SupportsDataBreakpoints || variablesReference <= 0 {
		return
	}
	// Continuing before dataBreakpointInfo returns invalidates the variable
	// reference. Hand off to the actual write before releasing this lookup.
	s := p.debug.activeSession()
	// The adapter may give two different bindings the same opaque ID.
	// Remember the sequence before this inspection so a later removal
	// overrides its answer, without blocking a fresh user request.
	before := p.debug.vars.sequence
	s.breakpointWrites++
	discard := func() { a.finishDebugBreakpointChange(p, s, false) }
	a.debugOperation(p, "dataBreakpointInfo", func(ctx context.Context, session *debugSession, operationID string) (core.DebugUpdate, error) {
		return a.kernel.DebugDataBreakpointInfo(ctx, session.id, operationID, name, variablesReference)
	}, debugOperationHandlers{discard: discard, failed: func(_ *App, message string, _ bool) {
		p.debug.vars.failure = message
		discard()
	}, done: func(a *App, result core.DebugOperationResult) {
		if result.Kind != "dataBreakpointInfo" || result.DataID == "" ||
			p.debug.capabilities == nil || !p.debug.capabilities.SupportsDataBreakpoints {
			// The adapter has no data breakpoint for the variable.
			discard()
			a.operationRejected("debug_data_breakpoint", "data_unavailable")
			a.notifyError(a.text.Debug.Breakpoint.DataUnavailable)
			return
		}
		if s.removedDataIDs[result.DataID] <= before {
			a.addDataBreakpoint(p, result)
		}
		a.finishDebugBreakpointChange(p, s, true)
	}})
}

// addDataBreakpoint stores the identity Core resolved and sends the set to the adapter.
func (a *App) addDataBreakpoint(p *project, result core.DebugOperationResult) {
	if p.debug.activeSession() == nil {
		return
	}
	for _, existing := range p.debug.dataBreakpoints {
		if existing.DataID == result.DataID {
			return
		}
	}
	label := result.Description
	if label == "" {
		label = result.DataID
	}
	point := debugDataBreakpoint{
		DebugDataBreakpoint: core.DebugDataBreakpoint{DataID: result.DataID, Label: label, Enabled: true, AccessType: dataBreakpointAccess(result.AccessTypes)},
		persist:             result.CanPersist,
	}
	p.debug.dataBreakpoints = append(p.debug.dataBreakpoints, point)
	p.debug.saveDataBreakpoint(point, false)
	a.sendDataBreakpoints(p)
}

// removeDataBreakpoint drops one data breakpoint and sends the rest.
func (a *App) removeDataBreakpoint(p *project, index int) {
	s := p.debug.activeSession()
	if s == nil || index < 0 || index >= len(p.debug.dataBreakpoints) {
		return
	}
	point := p.debug.dataBreakpoints[index]
	if s.breakpointWrites > 0 {
		if s.removedDataIDs == nil {
			s.removedDataIDs = make(map[string]uint64)
		}
		s.removedDataIDs[point.DataID] = p.debug.vars.sequence
	}
	p.debug.saveDataBreakpoint(point, true)
	p.debug.dataBreakpoints = slices.Delete(p.debug.dataBreakpoints, index, index+1)
	a.sendDataBreakpoints(p)
}

// sendDataBreakpoints replaces the session's data breakpoints with the stored set.
func (a *App) sendDataBreakpoints(p *project) {
	if p == nil || p.debug.activeSession() == nil {
		return
	}
	session := p.debug.activeSession()
	breakpoints := p.debug.dataBreakpointSet()
	a.replaceDebugBreakpoints(p, session, &session.dataRevision, func(ctx context.Context) (core.DebugUpdate, error) {
		return a.kernel.SetDebugDataBreakpoints(ctx, session.id, breakpoints)
	})
}

// debugVariableBreak declares the "break when the value changes" action of the selected variable,
// and the data breakpoints already set. It shows only while paused on an adapter that supports them.
func (a *App) debugVariableBreak(c ui.C, p *project) {
	t, d := a.text.Debug, &p.debug
	node := d.vars.selected
	if node == nil || node.scope || node.parentRef <= 0 || d.state != "paused" || d.capabilities == nil || !d.capabilities.SupportsDataBreakpoints {
		return
	}
	name, parent := node.name, node.parentRef
	visible := a.debugVariableActionGuard(p, true)
	current := func() bool {
		return visible() && d.vars.selected == node && d.capabilities != nil && d.capabilities.SupportsDataBreakpoints
	}
	ui.Row(c).FillWidth().Height(panelHeaderHeight).Shrink(0).Items(ui.Center).Gap(6).PadX(8).Children(func() {
		if ui.Button(c, t.Breakpoint.BreakOnChange).Outline().Clicked() {
			c.After(func() {
				if current() {
					a.requestDataBreakpoint(p, name, parent)
				}
			})
		}
	})
	for index, breakpoint := range d.dataBreakpoints {
		index, label := index, breakpoint.Label
		ui.Row(c).FillWidth().Height(debugRowHeight).Shrink(0).PadX(8).Items(ui.Center).Children(func() {
			if ui.Button(c.Key("data-bp-"+strconv.Itoa(index)), t.Breakpoint.DataRow(label)).Small().Outline().Tooltip(t.Breakpoint.RemoveData).Clicked() {
				c.After(func() {
					if current() && index < len(d.dataBreakpoints) && d.dataBreakpoints[index] == breakpoint {
						a.removeDataBreakpoint(p, index)
					}
				})
			}
		})
	}
}
