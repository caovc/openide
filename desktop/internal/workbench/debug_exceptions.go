package workbench

import (
	"context"
	"slices"
	"sort"

	"github.com/caovc/openide/desktop/internal/core"
)

// Only replay a previously negotiated selection to the same adapter.
type debugExceptionOwner struct {
	plugin, version, adapter string
}

// The project retains explicit choices and the complete set negotiated on
// the last run. Recompute defaults when a fresh capability list arrives.
type debugExceptions struct {
	owner      debugExceptionOwner
	enabled    map[string]bool
	configured []core.DebugExceptionBreakpoint
}

// exceptionEnabled is what the checkbox of one filter shows: the user's choice,
// or the adapter's declared default until the user chose.
func (e *debugExceptions) exceptionEnabled(filter core.DebugExceptionFilter) bool {
	if choice, ok := e.enabled[filter.Filter]; ok {
		return choice
	}
	return filter.Default
}

// selection is the complete list Core replaces its selection with. Core sorts,
// de-duplicates and keeps disabled filters without sending them.
func (e *debugExceptions) selection(filters []core.DebugExceptionFilter) []core.DebugExceptionBreakpoint {
	selection := make([]core.DebugExceptionBreakpoint, 0, len(filters))
	for _, filter := range filters {
		selection = append(selection, core.DebugExceptionBreakpoint{Filter: filter.Filter, Enabled: e.exceptionEnabled(filter)})
	}
	sort.Slice(selection, func(i, j int) bool { return selection[i].Filter < selection[j].Filter })
	return selection
}

// setDebugException records one filter choice and tells the live session.
func (a *App) setDebugException(p *project, filter string, enabled bool) {
	d := &p.debug
	if d.exceptions.enabled == nil {
		d.exceptions.enabled = make(map[string]bool)
	}
	d.exceptions.enabled[filter] = enabled
	a.sendDebugExceptions(p)
}

// sendDebugExceptions replaces the session's exception filters by the user's
// selection. Before the user chose anything it sends nothing: Core adopts the
// adapter's declared defaults itself.
func (a *App) sendDebugExceptions(p *project) {
	if p == nil {
		return
	}
	d := &p.debug
	if d.capabilities == nil || d.exceptions.enabled == nil {
		return
	}
	selection := d.exceptions.selection(d.capabilities.ExceptionBreakpointFilters)
	if slices.Equal(selection, d.exceptions.configured) {
		return
	}
	d.exceptions.configured = selection
	if d.savedExceptions == nil {
		d.savedExceptions = make(map[debugExceptionOwner]debugExceptions)
	}
	d.savedExceptions[d.exceptions.owner] = d.exceptions
	session := d.activeSession()
	if session == nil {
		return
	}
	revision := session.exceptionRevision.Add(1)
	a.background(p, debugOperationTimeout, func(ctx context.Context) func(*App) {
		session.operationMu.Lock()
		defer session.operationMu.Unlock()
		if session.stopped.Load() || session.exceptionRevision.Load() != revision {
			return nil
		}
		update, err := a.kernel.SetDebugExceptionBreakpoints(ctx, session.id, selection)
		if err != nil {
			return func(a *App) { a.finishDebugError(p, session, err) }
		}
		if err := session.writeFrames(update.OutboundFrames); err != nil {
			return func(a *App) { a.finishDebugError(p, session, err) }
		}
		a.postDebugUpdate(p, session, update)
		return nil
	})
}
