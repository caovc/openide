package workbench

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

// The context menus of the Debug tool window, with the items the earlier client's debugger
// had: a stack frame copies its method name, its instruction address and its source location,
// shows its disassembly, and copies, resumes or pauses its thread; an instruction of
// the disassembly takes or loses a breakpoint, has the memory at its address read and copies
// its address or its text; a variable is given
// a new value, watched or copied; a watch is evaluated again, copied or removed; a line
// breakpoint is edited, enabled or disabled, shown in its file or removed, alone or with the
// others. Each item acts
// through the action the panel's own controls run.

// copyDebugText puts one value the debugger shows on the clipboard.
func (a *App) copyDebugText(action, text string) {
	a.performed(action, surfaceContextMenu)
	_ = app.SetClipboardText(text)
}

// debugThreadItems are the selected thread's items at the end of a stack frame's menu: the
// picker above the stack fills its row, so the thread is reached through its frames. They copy
// the thread's name and, when the adapter supports it, resume or pause that thread alone.
func (a *App) debugThreadItems(c ui.C, menu *ui.MenuItems, p *project) {
	thread := threadIndexOf(p.debug.threads, p.debug.selectedThread)
	if thread >= len(p.debug.threads) {
		return
	}
	lang := a.language()
	name, id := p.debug.threads[thread].Name, p.debug.threads[thread].ID
	menu.Separator()
	if menu.Item(i18n.Shared(lang, "native.copyThreadName")).Disabled(name == "").Clicked() {
		c.After(func() { a.copyDebugText("debug.thread.copyName", name) })
	}
	if command, enabled := canExecuteDebugThread(&p.debug, id); command != "" {
		label := i18n.Shared(lang, "native.resumeThread")
		if command == "pause" {
			label = i18n.Shared(lang, "native.pauseThread")
		}
		if menu.Item(label).Disabled(!enabled).Clicked() {
			c.After(func() {
				a.performed("debug.thread."+command, surfaceContextMenu)
				a.executeDebugThread(p, id)
			})
		}
	}
}

// debugFrameMenu is the menu of the stack frame at index, followed by its thread's items.
func (a *App) debugFrameMenu(c ui.C, row ui.Box, p *project, index int) {
	// A list row can keep its identity across two stops. Pin the R stack
	// while its menu is open, just as the editor pins its selection.
	var stack *func() bool
	var current func() bool
	if p.debug.pausedRFrame() {
		stack = ui.State[func() bool](c, "debug-frame-stack")
		current, *stack = *stack, nil
	}
	ui.ContextMenu(c, row, func(menu *ui.MenuItems) {
		d := &p.debug
		if index >= len(d.frames) {
			return
		}
		lang := a.language()
		frame := d.frames[index]
		menu.WidthRange(180, 260)
		if menu.Item(i18n.Shared(lang, "native.copyMethodName")).Clicked() {
			c.After(func() { a.copyDebugText("debug.frame.copyName", frame.Name) })
		}
		if stack != nil {
			if current == nil {
				current = a.debugRStackGuard(p)
			}
			*stack = current
			if menu.Item(i18n.Shared(lang, "desktop.science.debug.copyStack")).Disabled(!current()).Clicked() {
				c.After(a.copyDebugRStack(p, nil))
			}
		}
		if address := frame.InstructionPointerReference; address != "" {
			if menu.Item(i18n.Shared(lang, "debugger.disassembly.copyAddress")).Clicked() {
				c.After(func() { a.copyDebugText("debug.frame.copyAddress", address) })
			}
			if d.capabilities != nil && d.capabilities.SupportsDisassembleRequest &&
				menu.Item(i18n.Shared(lang, "debugger.disassembly.showDisassembly")).Disabled(d.state != "paused").Clicked() {
				c.After(func() { a.showFrameDisassembly(p, index) })
			}
		}
		if frame.SourcePath != "" {
			menu.Separator()
			if menu.Item(i18n.Shared(lang, "native.copySourceLocation")).Clicked() {
				location := debugFrameLocation(frame.SourcePath, frame)
				c.After(func() { a.copyDebugText("debug.frame.copyLocation", location) })
			}
			relative, local := filepath.Base(frame.SourcePath), true
			if session := d.activeSession(); session != nil && session.adapterID == integrations.R.DebugAdapterID {
				relative, local = debugScriptRelative(p.root, frame.SourcePath)
				local = local && frame.SourceReference == nil
			}
			if menu.Item(i18n.Shared(lang, "native.copyRelativeLocation")).Disabled(!local).Clicked() {
				location := debugFrameLocation(relative, frame)
				c.After(func() { a.copyDebugText("debug.frame.copyRelativeLocation", location) })
			}
		}
		a.debugThreadItems(c, menu, p)
	})
}

// showFrameDisassembly makes the frame at index current and shows the Disassembly section,
// which loads the code around that frame's instruction pointer.
func (a *App) showFrameDisassembly(p *project, index int) {
	if p.debug.resumingRFrame() {
		return
	}
	a.performed("debug.frame.showDisassembly", surfaceContextMenu)
	if index != p.debug.vars.frame {
		a.selectDebugFrame(p, index)
	}
	p.debug.section = debugSectionDisassembly
}

// debugInstructionMenu is the menu of one instruction of the disassembly.
func (a *App) debugInstructionMenu(c ui.C, row ui.Box, p *project, instruction core.DebugInstruction) {
	ui.ContextMenu(c, row, func(menu *ui.MenuItems) {
		d := &p.debug
		lang := a.language()
		menu.WidthRange(200, 280)
		address := instruction.Address
		if d.capabilities != nil && d.capabilities.SupportsInstructionBreakpoints {
			label := i18n.Shared(lang, "debugger.disassembly.setBreakpoint")
			if slices.ContainsFunc(d.instructionBreakpoints, func(b core.DebugInstructionBreakpoint) bool { return b.InstructionReference == address }) {
				label = i18n.Shared(lang, "debugger.disassembly.removeBreakpoint")
			}
			if menu.Item(label).Clicked() {
				c.After(func() {
					a.performed("debug.instruction.toggleBreakpoint", surfaceContextMenu)
					a.toggleInstructionBreakpoint(p, address)
				})
			}
			menu.Separator()
		}
		if d.capabilities != nil && d.capabilities.SupportsReadMemoryRequest &&
			menu.Item(i18n.Shared(lang, "debugger.disassembly.readMemoryAtAddress")).Disabled(d.state != "paused" || d.memory.loading).Clicked() {
			c.After(func() {
				a.performed("debug.instruction.readMemory", surfaceContextMenu)
				a.readDebugMemoryAt(p, address)
			})
		}
		if menu.Item(i18n.Shared(lang, "debugger.disassembly.copyAddress")).Clicked() {
			c.After(func() { a.copyDebugText("debug.instruction.copyAddress", address) })
		}
		if menu.Item(i18n.Shared(lang, "debugger.disassembly.copyInstruction")).Clicked() {
			text := instruction.Instruction
			c.After(func() { a.copyDebugText("debug.instruction.copyInstruction", text) })
		}
	})
}

// A generated R watch runs again in different frames. Keep the helpers
// isolated from shadowing in the user's frame and copy only the binding,
// as in the R session browser. substitute() on the original global frame
// skips its bindings. A private copy can be examined without forcing a
// delayed argument, including when its expression is still a call or name.
func debugRLocalWatch(lang i18n.Language, root string, fields ...string) string {
	// substitute() can keep the original expression even after force().
	// Only an already loaded rlang can distinguish it from a lazy argument.
	// Query the private copy and read that same binding only on a definite
	// FALSE. An unavailable watch is a DAP failure, distinct from R NULL
	// or any symbol the user's model happens to contain.
	unverified := strconv.Quote(i18n.Shared(lang, "desktop.science.debug.argumentUnverified"))
	body := `v <- NULL; if(!base::bindingIsActive(n,e)) { ` +
		`box <- new.env(parent=emptyenv()); .Internal(importIntoEnv(box,"item",e,n)); ` +
		`v <- substitute(item,box); if(is.call(v)||is.symbol(v)) { ` +
		`if(!isNamespaceLoaded("rlang") || !("env_binding_are_lazy" %in% getNamespaceExports("rlang")) || ` +
		`!identical(unname(rlang::env_binding_are_lazy(box,"item")),FALSE)) base::stop(` + unverified + `,call.=FALSE); ` +
		`v <- base::get("item",envir=box,inherits=FALSE) } }`
	args := `n=` + strconv.Quote(root) + `,e=base::environment()`
	if len(fields) != 0 {
		// A new owner may have an active environment member, duplicate
		// labels or a custom [[ method. Only an exact, unique list position
		// is safe. Even the names vector must not dispatch a comparison.
		body += `; for(k in keys) { if(base::typeof(v)!="list") {v <- NULL; break}; ` +
			`b <- base::attr(v,"names",exact=TRUE); if(is.object(b)||base::typeof(b)!="character") {v <- NULL; break}; ` +
			`i <- which(b==k); if(length(i)!=1L) {v <- NULL; break}; v <- base::.subset2(v,i) }`
		keys := make([]string, len(fields))
		for i, key := range fields {
			keys[i] = strconv.Quote(key)
		}
		args += `,keys=base::c(` + strings.Join(keys, ",") + `)`
	}
	return `base::eval(base::quote({` + body + `; v}),base::list(` + args + `),base::baseenv())`
}

// Ark omits evaluateName even for a local binding. A direct local can be
// used as an R symbol. A child needs a verified owner and an exact key.
func (d *debugState) variableExpressions(lang i18n.Language, node *debugVarNode) (copyText, watch string) {
	if node.scope || node.moreFor != nil || node.resultOf != nil {
		return "", ""
	}
	if node.evaluateName != "" {
		return node.evaluateName, node.evaluateName
	}
	if session := d.activeSession(); session == nil || session.adapterID != integrations.R.DebugAdapterID {
		return node.name, ""
	}
	if node.depth == 1 && node.parentRef > 0 && validScienceObjectRoot(node.name) {
		for _, scope := range d.vars.scopes {
			if scope.locals && scope.ref == node.parentRef {
				// A watch also runs after changing frames. Without the
				// explicit lookup R can silently return a global instead.
				const frame = "base::environment()"
				return scienceObjectRootIn(node.name, frame), debugRLocalWatch(lang, node.name)
			}
		}
	}
	if path := d.localFieldPath(node); len(path) > 0 {
		// The readable expression can be copied into an R script.
		// Watches run repeatedly. Avoid partial matching, global fallback
		// and dispatching a user-defined [[ method at any level.
		const frame = "base::environment()"
		copyText = scienceObjectRootIn(path[0], frame)
		for _, name := range path[1:] {
			copyText += "[[" + strconv.Quote(name) + "]]"
		}
		return copyText, debugRLocalWatch(lang, path[0], path[1:]...)
	}
	return "", ""
}

// A queued action belongs to the view that declared it. Leaving and
// returning to a session cancels its source selection even if the same
// thread, frame and watch rows are still present.
func (a *App) debugViewActionGuard(p *project) func() bool {
	d, v := &p.debug, &p.debug.vars
	session, state, thread := d.activeSession(), d.state, d.selectedThread
	selection, serial := v.selection, v.sourceSerial
	return func() bool {
		return a.project == p && !a.closingProject && d.activeSession() == session &&
			(session == nil || !session.stopped.Load()) && d.state == state && d.selectedThread == thread &&
			v.selection == selection && v.sourceSerial == serial
	}
}

// A field path can disappear when any ancestor is collapsed. A menu click
// delivered after a session or frame switch cannot use that old path.
func (a *App) debugVariableActionGuard(p *project, field bool) func() bool {
	d := &p.debug
	current := a.debugViewActionGuard(p)
	version := d.vars.version
	ready := !d.busyRLocals()
	return func() bool {
		return ready && current() && d.state == "paused" && !d.busyRLocals() && (!field || d.vars.version == version)
	}
}

func (a *App) startDebugVariableEdit(p *project, node *debugVarNode) func() {
	d := &p.debug
	current, selected := a.debugVariableActionGuard(p, true), d.vars.selected
	return func() {
		if !current() || !canEditDebugVariable(d, node) || d.vars.selected != selected && d.vars.selected != node {
			return
		}
		a.performed("debug.variable.setValue", surfaceContextMenu)
		d.vars.json, d.vars.selected = false, node
	}
}

// debugVariableMenu is the menu of one variable, opened from its name or anywhere on its row:
// Set Value selects the row, which shows the field that gives it a new value; Break on Field
// Access watches it; Add to Watches evaluates its expression at each stop.
func (a *App) debugVariableMenu(c ui.C, name ui.Box, p *project, node *debugVarNode) {
	d := &p.debug
	ui.ContextMenu(c, name, func(menu *ui.MenuItems) {
		lang := a.language()
		menu.WidthRange(180, 260)
		if p.trust.allowed() && d.canViewRTable(node) && menu.Item(i18n.Shared(lang, "desktop.science.debug.table.action")).Icon(icons.Sheet).Clicked() {
			c.After(a.openDebugRTable(p, node))
		}
		edits := canEditDebugVariable(d, node)
		if edits && menu.Item(i18n.Shared(lang, "native.setValue")).Clicked() {
			c.After(a.startDebugVariableEdit(p, node))
		}
		if !node.scope && node.resultOf == nil && node.parentRef > 0 && d.state == "paused" && d.capabilities != nil && d.capabilities.SupportsDataBreakpoints &&
			menu.Item(i18n.Shared(lang, "native.breakOnFieldAccess")).Clicked() {
			name, parent := node.name, node.parentRef
			current := a.debugVariableActionGuard(p, true)
			c.After(func() {
				if !current() {
					return
				}
				a.performed("debug.variable.breakOnAccess", surfaceContextMenu)
				a.requestDataBreakpoint(p, name, parent)
			})
		}
		expression, watched := d.variableExpressions(lang, node)
		field := node.evaluateName == "" && node.depth >= 2 && watched != ""
		if !node.scope {
			menu.Separator()
			if menu.Item(i18n.Shared(lang, "native.copyValue")).Clicked() {
				value := node.value
				c.After(func() { a.copyDebugText("debug.variable.copyValue", value) })
			}
			if expression != "" && menu.Item(i18n.Shared(lang, "native.copyExpression")).Clicked() {
				current := a.debugVariableActionGuard(p, field)
				c.After(func() {
					if !field || current() {
						a.copyDebugText("debug.variable.copyExpression", expression)
					}
				})
			}
		}
		if menu.Item(i18n.Shared(lang, "native.copyName")).Clicked() {
			name := node.name
			c.After(func() { a.copyDebugText("debug.variable.copyName", name) })
		}
		if watched != "" {
			menu.Separator()
			if menu.Item(i18n.Shared(lang, "native.addToWatches")).Disabled(d.state != "paused" || d.busyRLocals()).Clicked() {
				current := a.debugVariableActionGuard(p, field)
				label := ""
				if field {
					label = expression
				} else if node.evaluateName == "" {
					// The synthesized lookup can exceed the pane width.
					// Show the variable name with control characters escaped.
					quoted := strconv.Quote(node.name)
					label = quoted[1 : len(quoted)-1]
				}
				c.After(func() {
					if !current() {
						return
					}
					a.performed("debug.variable.addWatch", surfaceContextMenu)
					a.addDebugWatchExpression(p, watched, label)
				})
			}
		}
	})
}

// The R Evaluate field can already hold a new draft. Copy exactly what
// the user selected in the previous result, without another DAP request.
func (a *App) debugEvaluationMenu(c ui.C, row ui.Box, p *project, entry *debugWatchEntry) {
	ui.ContextMenu(c, row, func(menu *ui.MenuItems) {
		lang := a.language()
		menu.WidthRange(160, 240)
		if entry.failure != "" {
			if menu.Item(i18n.Shared(lang, "desktop.science.debug.copyMessage")).Clicked() {
				c.After(a.copyDebugEvaluation(p, entry, "debug.evaluate.copyMessage", entry.failure))
			}
		} else if menu.Item(i18n.Shared(lang, "native.copyValue")).Disabled(entry.value == "").Clicked() {
			c.After(a.copyDebugEvaluation(p, entry, "debug.evaluate.copyValue", entry.value))
		}
		if menu.Item(i18n.Shared(lang, "native.copyExpression")).Clicked() {
			c.After(a.copyDebugEvaluation(p, entry, "debug.evaluate.copyExpression", entry.expression))
		}
	})
}

func (a *App) copyDebugEvaluation(p *project, entry *debugWatchEntry, action, text string) func() {
	current := a.debugViewActionGuard(p)
	return func() {
		if current() && p.trust.allowed() && p.debug.currentRFrame() && p.debug.watch.evaluated == entry {
			a.copyDebugText(action, text)
		}
	}
}

// debugWatchMenu is the menu of the watch at index.
func (a *App) debugWatchMenu(c ui.C, row ui.Box, p *project, index int) {
	d, w := &p.debug, &p.debug.watch
	session, entry := d.activeSession(), w.entries[index]
	ui.ContextMenu(c, row, func(menu *ui.MenuItems) {
		if d.activeSession() != session || index >= len(w.entries) || w.entries[index] != entry {
			return
		}
		t, lang := a.text.Debug, a.language()
		menu.WidthRange(160, 240)
		if d.pausedRFrame() {
			busy := d.busyRLocals() || entry.pending != "" || !p.trust.allowed()
			if menu.Item(entry.refreshLabel(lang, true)).Disabled(busy).Clicked() {
				c.After(a.refreshRWatch(p, index, surfaceContextMenu))
			}
		}
		if menu.Item(i18n.Shared(lang, "native.refreshWatches")).Disabled(p.debug.busyRLocals()).Clicked() {
			current := a.debugVariableActionGuard(p, false)
			c.After(func() {
				if !current() || index >= len(w.entries) || w.entries[index] != entry {
					return
				}
				a.performed("debug.watch.refresh", surfaceContextMenu)
				a.refreshDebugWatches(p)
			})
		}
		if menu.Item(i18n.Shared(lang, "native.editWatch")).Clicked() {
			c.After(a.debugWatchAction(p, index, func() {
				a.performed("debug.watch.edit", surfaceContextMenu)
				w.beginEdit(index)
			}))
		}
		menu.Separator()
		pending := d.pendingRExpression(entry)
		if d.pausedRFrame() && entry.failure != "" && !pending {
			if menu.Item(i18n.Shared(lang, "desktop.science.debug.copyMessage")).Clicked() {
				request, message := entry.request, entry.failure
				c.After(a.debugWatchAction(p, index, func() {
					if d.currentRFrame() && p.trust.allowed() && entry.request == request && entry.failure == message {
						a.copyDebugText("debug.watch.copyMessage", message)
					}
				}))
			}
		} else if menu.Item(i18n.Shared(lang, "native.copyValue")).Disabled(pending || entry.value == "").Clicked() {
			value := entry.value
			c.After(func() { a.copyDebugText("debug.watch.copyValue", value) })
		}
		if menu.Item(i18n.Shared(lang, "native.copyExpression")).Clicked() {
			c.After(func() { a.copyDebugText("debug.watch.copyExpression", entry.expression) })
		}
		menu.Separator()
		if menu.Item(t.RemoveWatch).Clicked() {
			c.After(a.debugWatchAction(p, index, func() {
				a.performed("debug.watch.remove", surfaceContextMenu)
				a.removeDebugWatch(p, index)
			}))
		}
	})
}

// debugBreakpointMenu is the menu of the line breakpoint in path at line.
func (a *App) debugBreakpointMenu(c ui.C, row ui.Box, p *project, spec debugBreakpointRow) {
	path, line, disabled := spec.path, spec.breakpoint.line, spec.breakpoint.disabled
	var slot **debugRBoundLine
	var prior *debugRBoundLine
	if spec.ark(p) {
		slot = ui.State[*debugRBoundLine](c, "r-bound-menu")
		prior, *slot = *slot, nil
	}
	ui.ContextMenu(c, row, func(menu *ui.MenuItems) {
		t := a.text.Debug
		lang := a.language()
		menu.WidthRange(160, 240)
		if menu.Item(t.Breakpoint.Edit).Clicked() {
			c.After(func() { a.openBreakpointEdit(p, path, line) })
		}
		toggle, action := i18n.Shared(lang, "debugger.disableBreakpoint"), "debug.breakpoint.disable"
		if disabled {
			toggle, action = i18n.Shared(lang, "debugger.enableBreakpoint"), "debug.breakpoint.enable"
		}
		if menu.Item(toggle).Clicked() {
			c.After(func() {
				a.performed(action, surfaceContextMenu)
				a.setBreakpointEnabled(p, path, line, disabled)
			})
		}
		if menu.Item(i18n.Shared(lang, "git.jumpToSource")).Clicked() {
			c.After(func() {
				if spec.ark(p) {
					a.goToRBreakpoint(p, spec, surfaceContextMenu)
					return
				}
				a.performed("debug.breakpoint.jumpToSource", surfaceContextMenu)
				a.openFileAtPosition(p, path, int(max(line-1, 0)), 0)
			})
		}
		menu.Separator()
		if menu.Item(i18n.Shared(lang, "debugger.removeBreakpoint")).Clicked() {
			c.After(func() {
				a.performed("debug.breakpoint.remove", surfaceContextMenu)
				a.removeBreakpoint(p, path, line)
			})
		}
		if menu.Item(i18n.Shared(lang, "native.removeAll")).Clicked() {
			c.After(func() {
				a.performed("debug.breakpoint.removeAll", surfaceContextMenu)
				a.removeAllBreakpoints(p)
			})
		}
		// Append the optional action so a lost binding cannot move a destructive
		// command under the pointer.
		if slot != nil {
			*slot = a.rBoundLineMenu(c, menu, p, spec, prior)
		}
	})
}

// removeAllBreakpoints drops every stored line breakpoint and tells the active adapter, file by
// file, that those files have none left.
func (a *App) removeAllBreakpoints(p *project) {
	paths := make([]string, 0, len(p.debug.breakpoints))
	for path := range p.debug.breakpoints {
		paths = append(paths, path)
	}
	for _, path := range paths {
		delete(p.debug.breakpoints, path)
		if p.debug.activeSession() != nil {
			a.sendDebugBreakpoints(p, path)
		}
	}
}
