package workbench

import (
	"slices"
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/editor/rope"
	"github.com/caovc/openide/integrations"
	"github.com/caovc/openide/integrations/rcode"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// Opening a menu pins both the editor selection and the source jump.
// Returning to the paused line needs no selection.
type scienceDebugMenuSelection struct {
	code      scienceDebugSelection
	local     *debugVarNode
	watchable bool
	source    *debugRSourceReturn
}

const debugRHoverScanLimit = 128 << 10

func debugRSelectionWatchLabel(name string) string {
	quoted := strconv.Quote(name)
	return quoted[1 : len(quoted)-1]
}

// Both revealing a variable and adding a watch need a single loaded
// binding on the execution line. Resolve it when opening the menu and
// once more on activation, never executing the selected source.
func (a *App) scienceDebugSelectionLocal(p *project, code scienceDebugSelection) *debugVarNode {
	if code.doc == nil || code.end > debugRHoverScanLimit || !a.canEvaluateScienceSelection(p, code) {
		return nil
	}
	line, start, last, end, ok := code.doc.view.SelectionUTF16()
	if !ok || line != last || !a.debugHoverAt(p, code.doc, line) {
		return nil
	}
	name, lo, hi := scienceDebugHoverName(code.doc.view.TextSnapshot(), line, start)
	if name == "" || lo != start || hi != end {
		return nil
	}
	return p.debug.debugHoverBinding(name)
}

// An existing watch for the selection still allows revealing its local.
func (d *debugState) canWatchRSelection(code scienceDebugSelection, local *debugVarNode) bool {
	if local == nil {
		return false
	}
	selected, label := code.doc.view.SelectedText(), debugRSelectionWatchLabel(local.name)
	for _, entry := range d.watch.entries {
		if entry.label == label || entry.expression == selected {
			return false
		}
	}
	return true
}

func (a *App) revealScienceDebugSelection(p *project, shown scienceDebugMenuSelection) {
	if shown.local == nil || a.scienceDebugSelectionLocal(p, shown.code) != shown.local {
		return
	}
	d, v := &p.debug, &p.debug.vars
	for scope, local := range d.localBindings {
		if local != shown.local || scope.registers {
			continue
		}
		a.performed("debug.selection.revealLocal", surfaceContextMenu)
		p.scienceLayout.expanded = ""
		d.section = debugSectionThreads
		a.openToolWindow(itemDebug)
		// The local lookup required a complete cached scope. Unfold only
		// that scope, leaving the variable's own children untouched.
		v.filter = nil
		v.json, v.registersView = false, false
		scope.expanded = true
		v.selected = local
		v.version++
		v.tree.ScrollTo(slices.Index(v.flatten(), local), ui.ListCenter)
		return
	}
}

func (a *App) watchScienceDebugSelection(p *project, shown scienceDebugMenuSelection) {
	if shown.local == nil || a.scienceDebugSelectionLocal(p, shown.code) != shown.local ||
		!p.debug.canWatchRSelection(shown.code, shown.local) {
		return
	}
	a.performed("debug.selection.addWatch", surfaceContextMenu)
	p.scienceLayout.expanded = ""
	p.debug.section = debugSectionThreads
	a.openToolWindow(itemDebug)
	// Ignore evaluateName, which can contain an arbitrary expression.
	// The generated lookup is local to each frame and skips active bindings.
	name := shown.local.name
	a.addDebugWatchExpression(p, debugRLocalWatch(a.language(), name), debugRSelectionWatchLabel(name))
}

// Identify a direct reference on one execution line. The scanner needs
// the prefix for multiline strings and operators. Fall back to regular
// editor help instead of scanning an arbitrary file on the window thread.
func scienceDebugHoverName(text rope.Rope, line, column int) (name string, start, end int) {
	if line < 0 || column < 0 || line >= text.LineCount() {
		return "", 0, 0
	}
	from, to := text.LineSpan(line)
	if to > debugRHoverScanLimit || to-from > 4096 {
		return "", 0, 0
	}
	row := text.Line(line)
	if column >= len(row) || strings.ContainsAny(row, ";{}~") {
		return "", 0, 0
	}
	offset := utf16ByteOffsets(row, []int{column})[0]
	atoms := scienceHelpEditorAtoms(row)
	index, ok := scienceHelpEditorPick(atoms, offset)
	if !ok {
		return "", 0, 0
	}
	atom := atoms[index]
	if offset >= atom.to || atom.kind != scienceHelpEditorName && atom.kind != scienceHelpEditorQuote ||
		!debugLocalName(atom.text) || strings.HasPrefix(atom.text, "..") {
		return "", 0, 0
	}
	// R only resolves a binding named TRUE (or another reserved word)
	// when the reference uses backticks.
	if atom.kind == scienceHelpEditorName && scienceRReservedWord(atom.text) {
		return "", 0, 0
	}
	if atom.kind == scienceHelpEditorQuote && (strings.Contains(atom.text, "\\") ||
		row[atom.from:atom.to] != "`"+atom.text+"`") {
		return "", 0, 0
	}
	// A local name can also spell a package, function, named argument,
	// or field. Do not claim a value when the syntax is ambiguous.
	after := strings.TrimSpace(row[atom.to:])
	if strings.HasPrefix(after, "::") || strings.HasPrefix(after, "(") ||
		strings.HasPrefix(after, "=") && !strings.HasPrefix(after, "==") {
		return "", 0, 0
	}
	for _, before := range atoms[:index] {
		switch before.text {
		case "function", "quote", "bquote", "substitute", "expression":
			return "", 0, 0
		}
	}
	prefix, _ := text.Substring(0, from+atom.from)
	var scanner rcode.Scanner
	var previous string
	for part := range strings.SplitSeq(prefix, "\n") {
		scanner.Scan(part)
		if comment := scanner.Comment(); comment >= 0 {
			part = part[:comment]
		}
		if word := strings.TrimSpace(part); word != "" {
			previous = word
		}
	}
	if scanner.InLiteral() || scanner.Invalid() || scanner.Comment() >= 0 ||
		strings.HasSuffix(previous, "$") || strings.HasSuffix(previous, "@") || strings.HasSuffix(previous, "::") {
		return "", 0, 0
	}
	return atom.text, utf16Length(row[:atom.from]), utf16Length(row[:atom.to])
}

// A hover never asks Ark to evaluate a name. Doing so could force a
// promise, call an active binding, or resolve a name in a parent frame.
func (d *debugState) debugHoverBinding(name string) *debugVarNode {
	var found *debugVarNode
	for _, scope := range d.vars.scopes {
		if !scope.locals {
			continue
		}
		c := scope.container
		if c == nil || c.ref != scope.ref || c.loading || !c.complete || c.failure != "" || c.omittedDuplicate || len(c.nodes) > 4096 {
			return nil
		}
	}
	for _, binding := range d.localBindings {
		if binding.name != name {
			continue
		}
		typ, ok := debugLocalType(binding.typeName)
		if found != nil || !ok || typ == "" || binding.value == "" {
			return nil
		}
		found = binding
	}
	return found
}

func (a *App) debugHoverAt(p *project, doc *document, line int) bool {
	d := &p.debug
	if a.project != p || a.closingProject || !p.trust.allowed() || p.trust.asking ||
		!d.hasLocalFrame() || a.selectedEditorDocument() != doc || scienceSource(p, doc) != &integrations.R ||
		doc.scratch || doc.large || doc.dirty() || doc.saving || doc.conflicted || doc.conflictMissing ||
		doc.checking || doc.checkFailed || doc.checkPending || doc.editorComposing() {
		return false
	}
	session, frame := d.activeSession(), d.frames[d.vars.frame]
	_, local := debugScriptRelative(p.root, doc.path)
	return local && frame.SourceReference == nil && line >= 0 && debugExecutionLine(d, doc.path) == line &&
		!session.sourcePathEdited(p, doc.path) && session.ambiguousSource(doc.path) == ""
}

func (a *App) showScienceDebugHover(p *project, doc *document, line, column int, anchor gfx.Rect, pointer bool) bool {
	if !a.debugHoverAt(p, doc, line) {
		return false
	}
	name, start, end := scienceDebugHoverName(doc.view.TextSnapshot(), line, column)
	if name == "" {
		return false
	}
	d := &p.debug
	binding := d.debugHoverBinding(name)
	if binding == nil {
		return false
	}
	current := a.debugViewActionGuard(p)
	trust, revision := p.trust.revision, doc.view.Revision()
	version, frame := d.vars.version, d.vars.frame
	frameID := d.frames[frame].ID
	title := a.debugFrameLabel(d.activeSession(), frame, debugExpressionPreview(d.frames[frame].Name))
	contents := title + "\n" + debugExpressionPreview(name) + " = " + debugExpressionPreview(binding.value)
	// Keep the preview local to the popup. Never send runtime values
	// to a documentation provider or interpret them as links.
	page := &hoverPage{source: hoverMarkdown(contents, false), debugCurrent: func() bool {
		return current() && p.trust.revision == trust && a.debugHoverAt(p, doc, line) && doc.view.Revision() == revision &&
			d.vars.version == version && d.vars.frame == frame && d.frames[frame].ID == frameID
	}}
	page.doc.Parse(page.source)
	a.prepareHoverPage(page)
	a.cancelSemanticKind(pluginSemanticHover)
	a.stopSemanticHoverHide()
	a.semantics.project, a.semantics.documentID = p, doc.id
	a.semantics.hover = hoverState{
		open: true, contents: contents, anchor: anchor, page: page,
		documentID: doc.id, line: line, start: start, end: end, fromPointer: pointer,
	}
	return true
}
