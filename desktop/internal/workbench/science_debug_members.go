package workbench

import (
	"context"
	"slices"
	"strings"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/integrations"
)

type debugConsoleMembers struct {
	generation uint64
	cancel     func()
}

// A manual request may inspect a list that the caller has not expanded.
// Every ancestor must already be known. Do not evaluate the typed receiver,
// follow expressions, inspect an environment, or fall back to another frame.
func (d *debugState) consoleMemberObject(path []string) *debugVarNode {
	if !d.hasLocalFrame() || d.vars.frame <= 0 || d.vars.json || d.vars.registersView || len(path) == 0 || len(path) >= 16 ||
		!debugLocalName(path[0]) || strings.HasPrefix(path[0], "..") {
		return nil
	}
	for _, scope := range d.vars.scopes {
		if scope.locals && (!scope.expanded || scope.expensive) {
			return nil
		}
	}
	owner := d.debugHoverBinding(path[0])
	for _, name := range path[1:] {
		if !owner.loadedLocalObject() || owner.expensive || owner.resultOf != nil {
			return nil
		}
		var child *debugVarNode
		for n := range owner.namedFields {
			if n.name == name {
				child = n
				break
			}
		}
		owner = child
	}
	if owner == nil || owner.expensive || owner.resultOf != nil || owner.ref <= 0 || owner.ref == owner.parentRef ||
		owner.named < 0 || owner.indexed < 0 || owner.named > debugVariablePageSize || owner.indexed > debugVariablePageSize ||
		owner.named+owner.indexed > debugVariablePageSize {
		return nil
	}
	switch strings.Trim(owner.typeName, "<> ") {
	case "data.frame", "list":
	default:
		return nil
	}
	// Missing or reused handles do not identify a single binding.
	for _, other := range d.localBindings {
		if other != owner && other.ref == owner.ref {
			return nil
		}
	}
	if owner.parent != nil {
		if owner.parent.container == nil {
			return nil
		}
		for _, sibling := range owner.parent.container.nodes {
			if sibling != owner && sibling.ref == owner.ref {
				return nil
			}
		}
	}
	return owner
}

// Retain one page of labels and types while the user narrows a prefix.
// No values, expressions or DAP references are copied into the popup.
type debugMemberSnapshot struct {
	path               []string
	owner              *debugVarNode
	version, selection uint64
	frame              int
	fields             []debugMember
}

type debugMember struct{ name, kind string }

func (d *debugState) cachedConsoleMembers(path []string) integrations.ConsoleNames {
	page := d.vars.memberNames
	if page == nil || page.version != d.vars.version || page.selection != d.vars.selection || page.frame != d.vars.frame ||
		!slices.Equal(page.path, path) || page.owner != d.consoleMemberObject(path) {
		return nil
	}
	return func(yield func(string, string) bool) {
		for _, field := range page.fields {
			if !yield(field.name, field.kind) {
				return
			}
		}
	}
}

// Return only names and types. Ark 0.2.15 can ignore count and return
// an unpaged list. Scan at most one bounded snapshot for duplicates, then
// offer the first page. A full page of unknown total may be incomplete.
func debugConsoleMemberNames(owner *debugVarNode, vars []core.DebugVariable) []debugMember {
	total := owner.named + owner.indexed
	if len(vars) == 0 || len(vars) > 4096 || total > 0 && int64(len(vars)) != total || total == 0 && len(vars) == debugVariablePageSize {
		return nil
	}
	counts := make(map[string]int, len(vars))
	for _, v := range vars {
		if len(v.Name) <= 1024 {
			counts[v.Name]++
		}
	}
	var fields []debugMember
	for _, v := range vars[:min(len(vars), debugVariablePageSize)] {
		if len(v.Name) > 1024 || len(v.Type) > 1024 || counts[v.Name] != 1 || !debugLocalName(v.Name) || strings.Trim(v.Name, "0123456789") == "" {
			continue
		}
		if typ, ok := debugLocalType(v.Type); ok {
			fields = append(fields, debugMember{name: v.Name, kind: typ})
		}
	}
	return fields
}

func (a *App) requestDebugConsoleMembers(p *project, path []string) {
	d, v := &p.debug, &p.science.panels
	owner := d.consoleMemberObject(path)
	if owner == nil {
		return
	}
	m := &v.suggestions
	offer := func(names integrations.ConsoleNames) {
		if names == nil {
			m.close()
			return
		}
		m.suggestFrom(&integrations.R, v.editor, true, integrations.ConsoleScope{Fields: func(current []string) integrations.ConsoleNames {
			if slices.Equal(current, path) {
				return names
			}
			return nil
		}})
		a.showDebugConsoleSuggestions(p)
	}
	if owner.container != nil {
		// A collapsed, previously loaded row still belongs to this frame.
		// Never compete with an in-flight page or fetch another one.
		copy := *owner
		copy.expanded = true
		if copy.loadedLocalObject() {
			offer(func(yield func(string, string) bool) {
				for child, typ := range owner.namedFields {
					if !yield(child.name, typ) {
						return
					}
				}
			})
		}
		return
	}
	request := &debugConsoleMembers{generation: m.inputGen}
	m.members = request
	a.bindConsoleDebugFrame(p)
	reference, start, count := owner.ref, int64(0), int64(debugVariablePageSize)
	drop := func() {
		if m.members == request {
			m.members = nil
			m.close()
		}
	}
	id := a.debugOperation(p, "variables", func(ctx context.Context, session *debugSession, id string) (core.DebugUpdate, error) {
		return a.kernel.InspectDebug(ctx, core.DebugInspectRequest{
			SessionID: session.id, OperationID: id, Kind: "variables", VariablesReference: &reference, Start: &start, Count: &count,
		})
	}, debugOperationHandlers{
		localRead: true, discard: drop, failed: func(*App, string, bool) { drop() },
		done: func(_ *App, result core.DebugOperationResult) {
			if m.members != request {
				return
			}
			m.members = nil
			if result.Kind != "variables" || m.inputGen != request.generation || !m.matches(v.editor) || owner.ref != reference || owner != d.consoleMemberObject(path) {
				m.close()
				return
			}
			fields := debugConsoleMemberNames(owner, result.Variables)
			if len(fields) == 0 {
				m.close()
				return
			}
			d.vars.memberNames = &debugMemberSnapshot{path: path, owner: owner, version: d.vars.version, selection: d.vars.selection, frame: d.vars.frame, fields: fields}
			offer(d.cachedConsoleMembers(path))
		},
	})
	request.cancel = func() { d.vars.takePending(id) }
}
