package workbench

import (
	"slices"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

// References can be reused, even for the same expression in the same
// frame. An asynchronous page plan or reduction belongs to a single
// result root, including when the user refreshes the watch in place.
func (v *debugVariables) currentResult(node *debugVarNode) bool {
	owner := node.resultOf
	if owner == nil {
		return true
	}
	for node.parent != nil {
		node = node.parent
	}
	return node == v.evaluation || node == owner.tree && !owner.earlier
}

func (v *debugVariables) hideWatchRoot(root *debugVarNode) {
	v.watchRoots = slices.DeleteFunc(v.watchRoots, func(item *debugVarNode) bool { return item == root })
	if v.selected != nil && v.selected.resultOf == root.resultOf {
		v.selected = nil
	}
}

func (v *debugVariables) clearWatchTree(entry *debugWatchEntry) {
	if entry.tree == nil {
		return
	}
	v.cancelResultReads(entry)
	v.hideWatchRoot(entry.tree)
	entry.tree = nil
	v.version++
}

// Generated watches use their human-readable label. Do not introduce
// the generated lookup code into the tree or the button's name.
func (entry *debugWatchEntry) watchTreeName() string {
	if entry.label != "" {
		return debugExpressionPreview(entry.label)
	}
	return debugExpressionPreview(entry.expression)
}

func (entry *debugWatchEntry) watchTreeTitle(lang i18n.Language) string {
	return i18n.SharedFormat(lang, "desktop.science.debug.watchResult", map[string]string{"expression": entry.watchTreeName()})
}

func (entry *debugWatchEntry) watchTreeAction(lang i18n.Language, collapse bool) string {
	if collapse {
		return i18n.SharedFormat(lang, "desktop.science.debug.collapseWatch", map[string]string{"expression": entry.watchTreeName()})
	}
	return i18n.SharedFormat(lang, "desktop.science.debug.expandWatch", map[string]string{"expression": entry.watchTreeName()})
}

// Keep the short, independently scrollable watch list. The normal
// variable tree handles keyboard navigation and paging for all opened
// results, including nested lists and data frames.
func (a *App) debugWatchTreeToggle(c ui.C, p *project, index int) {
	d := &p.debug
	entry := d.watch.entries[index]
	showing := entry.tree.expanded && !d.vars.json && !d.vars.registersView
	icon := icons.ChevronRight
	if showing {
		icon = icons.ChevronDown
	}
	disabled := !p.trust.allowed() || !d.currentRFrame() || d.busyRLocals()
	if a.runToolButton(c, entry.watchTreeAction(a.language(), showing), icon, a.colors.Subtle, disabled) {
		c.After(a.toggleDebugWatchTree(p, index, showing))
	}
}

func (a *App) toggleDebugWatchTree(p *project, index int, collapse bool) func() {
	d, v := &p.debug, &p.debug.vars
	entry := d.watch.entries[index]
	root := entry.tree
	trust := p.trust.revision
	return a.debugWatchAction(p, index, func() {
		if root == nil || entry.tree != root || entry.pending != "" || entry.earlier ||
			!p.trust.allowed() || p.trust.revision != trust || !d.currentRFrame() || d.busyRLocals() ||
			collapse != (root.expanded && !v.json && !v.registersView) {
			return
		}
		if collapse {
			a.performed("debug.watch.collapse", surfaceButton)
			a.collapseDebugNode(p, root)
			return
		}
		a.performed("debug.watch.expand", surfaceButton)
		v.filter = nil
		v.json, v.registersView = false, false
		v.hideWatchRoot(root)
		v.watchRoots = slices.Insert(v.watchRoots, 0, root)
		if !root.expanded {
			a.expandDebugNode(p, root)
		}
		v.tree.ScrollTo(0, ui.ListStart)
	})
}
