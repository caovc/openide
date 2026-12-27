package workbench

import (
	"strings"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// The buttons the Project tool window's header shows after its name: one brings the file the
// editor shows into view in the tree, one reads the tree's folders from disk again, two
// open and close every folder, and the last opens the view options, where compact folders are
// turned on and off. Locating and Expand All need listings the kernel reads away
// from the window thread, so they go on, a step at a time, as those listings arrive.

// The header buttons of the Project tool window, in the order they are shown; treeActions.At
// of one is its identity.
const (
	treeActionLocate = iota
	treeActionRefresh
	treeActionExpand
	treeActionCollapse
	treeActionOptions
)

// treeExpandAllLimit is the most folders one Expand All opens. Each folder it opens is one more
// listing and more rows on every frame, so in a project with more folders it opens the ones
// nearest the root and says the rest stayed closed.
const treeExpandAllLimit = 512

// Allow one extra batch to find populated siblings after empty probes release slots.
const treeExpandAllReadLimit = treeExpandAllLimit + treeListingBatch

const (
	treeExpansionLimitedEvent = "app.workspace.tree_expansion_limited"
	treeExpansionLimitedLevel = core.LevelWarn
	treeExpansionLimitField   = "limit"
	treeExpansionReadsField   = "reads"
)

func treeExpansionLimitedFields(limit string, reads int) map[string]any {
	return map[string]any{treeExpansionLimitField: limit, treeExpansionReadsField: reads}
}

// Keep the title and the shell's hide button visible at the minimum dock
// width. Only measure the space left after the hide button and padding.
func (a *App) projectTreeHeader(c ui.C, p *project, title string) {
	ui.Container(c.Part("project-tree-header")).Row().Grow(1).Basis(0).MinWidth(0).Height(toolTitleHeight).
		Items(ui.Center).Gap(shellHeaderGap).Children(func() {
		ui.Text(c, title).Weight(gfx.WeightBold).Color(a.colors.Text).Ellipsis().MinWidth(0).Grow(1).Basis(0)
		a.projectTreeActions(c, p)
	})
}

func (a *App) projectTreeActions(c ui.C, p *project) {
	t := &p.tree
	language := a.language()
	ready := t.root != nil && t.root.listed && t.failed == ""
	_, located := activeTreePath(p)
	actions := [...]struct {
		key, label, action string
		icon               gfx.Icon
		enabled            bool
		run                func(*project)
	}{
		{"locate", i18n.Shared(language, "native.revealActiveFileInProjectTree"), "workspace.tree.revealActiveFile", icons.Locate, ready && located, a.revealActiveFile},
		{"refresh", i18n.Shared(language, "ui.refresh"), "workspace.tree.refresh", icons.RefreshCw, t.failed != "" || ready && !t.refreshing, a.refreshProjectTree},
		{"expand", i18n.Shared(language, "outline.expandAll"), "workspace.tree.expandAll", icons.ChevronsUpDown, ready && !t.expandingAll, a.expandProjectTree},
		{"collapse", i18n.Shared(language, "files.collapseAll"), "workspace.tree.collapseAll", icons.ChevronsDownUp, ready, a.collapseProjectTree},
	}
	// Reserve a readable title, the gap and the always-present options menu.
	// Expand and collapse travel together.
	const gap = 2
	const reserve = 54 + shellHeaderGap + shellHideSize
	shown := 0
	for _, n := range [...]int{4, 2, 1} {
		if c.AtLeast(ui.Width(reserve + float32(n)*(shellHideSize+gap))) {
			shown = n
			break
		}
	}
	ui.Row(c).Shrink(0).Items(ui.Center).Gap(gap).Children(func() {
		for _, item := range actions[:shown] {
			if _, hit := a.toolIconButton(c.Part(item.key), item.label, item.icon, false, !item.enabled); hit {
				c.After(func() {
					a.performed(item.action, surfaceButton)
					item.run(p)
				})
			}
		}
		// Popup positions are reused across layout changes. Dismiss the menu
		// before a held click or Enter could choose a different command.
		if t.optionsOpen && t.optionsShown != shown {
			t.optionsOpen = false
		}
		options, hit := a.toolIconButton(c.Part("options"), i18n.Shared(language, "desktop.files.viewOptions"), icons.Ellipsis, t.optionsOpen, false)
		if hit {
			t.optionsOpen = !t.optionsOpen
			t.optionsShown = shown
		}
		ui.Menu(c, options, &t.optionsOpen, func(menu *ui.MenuItems) {
			if shown < len(actions) {
				for _, item := range actions[shown:] {
					if menu.Item(item.label).Icon(item.icon).Disabled(!item.enabled).Clicked() {
						c.After(func() {
							a.performed(item.action, surfaceMenu)
							item.run(p)
						})
					}
				}
				menu.Separator()
			}
			compact := a.compactFolders()
			if menu.Item(i18n.Shared(language, "desktop.files.compactFolders")).Checked(compact).Clicked() {
				c.After(func() {
					a.performed("workspace.tree.compactFolders", surfaceMenu)
					a.setCompactFolders(!compact)
				})
			}
		})
	})
}

// activeTreePath is the path in the tree, relative to the root with "/" separators, of the
// file the editor shows, and false when it shows none or a file outside the project.
func activeTreePath(p *project) (string, bool) {
	doc := p.selectedDocument(p.docs.group)
	if doc == nil {
		return "", false
	}
	return projectRelative(p.root, doc.path)
}

// continueTreeActions goes on with the header buttons' work after a listing arrived: the walk
// to the file being located, Expand All, and the end of a refresh. A root that could not be
// listed ends them all.
func (a *App) continueTreeActions(p *project) {
	t := &p.tree
	if t.failed != "" {
		t.reveal, t.revealAsked = "", nil
		t.expandingAll, t.expandSeen = false, nil
	}
	a.stepTreeReveal(p)
	a.stepTreeExpandAll(p)
	if t.refreshing && !t.reading && len(t.pending) == 0 {
		t.refreshing = false
	}
}

// revealActiveFile starts bringing the file the editor shows into view: the folders above it
// open, listed first where they have not been, and then its row is selected and scrolled to.
func (a *App) revealActiveFile(p *project) {
	rel, ok := activeTreePath(p)
	if !ok {
		return
	}
	p.tree.reveal, p.tree.revealAsked = rel, nil
	a.stepTreeReveal(p)
}

// stepTreeReveal opens the folders on the way to the file being located as far as they are
// listed, and asks for the listing of the first one that is not, to go on when it arrives. A
// folder that was closed is listed again as it opens, as a click on its arrow lists it, for
// files made while nothing watched it. It gives up on a file the tree does not show: one the
// kernel hides, one that is gone, or one in a folder that could not be listed.
func (a *App) stepTreeReveal(p *project) {
	t := &p.tree
	if t.reveal == "" || t.root == nil {
		return
	}
	n, rest := t.root, t.reveal
	for {
		if !n.expanded || !n.listed {
			if n.expanded && n.loading {
				// Its listing is on the way; the walk goes on when it arrives.
				return
			}
			if n == t.revealAsked {
				// The listing asked for came back and the folder did not open with it.
				a.giveUpTreeReveal(p, "folder_unavailable")
				return
			}
			n.expanded, t.revealAsked = true, n
			t.markRowsDirty(n)
			a.listTree(p, n.path)
			return
		}
		var name string
		name, rest, _ = strings.Cut(rest, "/")
		child := t.find(childTreePath(n.path, name))
		if child == nil {
			if n.loading {
				// A fresher listing of the folder is on the way, and it may have the file.
				return
			}
			a.giveUpTreeReveal(p, "path_not_listed")
			return
		}
		if rest == "" {
			t.reveal, t.revealAsked = "", nil
			t.selected, t.show = child, child
			return
		}
		if !child.dir {
			a.giveUpTreeReveal(p, "path_not_listed")
			return
		}
		n = child
	}
}

// childTreePath is the path in the tree of the entry name in the folder at parent.
func childTreePath(parent, name string) string {
	if parent == "" {
		return name
	}
	return parent + "/" + name
}

// giveUpTreeReveal ends locating a file the tree cannot show, for reason.
func (a *App) giveUpTreeReveal(p *project, reason string) {
	a.operationRejected("project_tree_reveal", reason)
	p.tree.reveal, p.tree.revealAsked = "", nil
}

// refreshProjectTree reads the folders the tree shows from disk again, for changes the watches
// missed, keeping what is open and selected. A root that could not be listed is asked for
// again.
func (a *App) refreshProjectTree(p *project) {
	t := &p.tree
	if t.failed != "" {
		a.retryProjectTree(p)
		return
	}
	t.refreshing = true
	a.resyncTreeListings(p)
	// With nothing to read, the refresh is already over.
	a.continueTreeActions(p)
}

// retryProjectTree asks again for the listing of a root that could not be listed, with a fresh
// watch on it.
func (a *App) retryProjectTree(p *project) {
	t := &p.tree
	if slot := t.watches[""]; slot != nil {
		slot.close()
		delete(t.watches, "")
	}
	t.failed, t.root.listed, t.root.expanded = "", false, true
	t.markRowsDirty(nil)
	a.listTree(p, "")
}

// expandProjectTree starts opening every folder of the tree, the ones nearest the root first,
// as their listings arrive.
func (a *App) expandProjectTree(p *project) {
	t := &p.tree
	t.expandingAll, t.expandSeen = true, make(map[int]bool)
	t.expandReadsLeft = treeExpandAllReadLimit
	a.stepTreeExpandAll(p)
}

// stepTreeExpandAll opens the folders of the tree that are closed, nearest the root first, and
// asks for their listings, to open the folders in them when those arrive. It ends when there is
// nothing left to open, or once treeExpandAllLimit folders were opened. A folder it opened that
// closed again, because its listing failed or the user closed it, stays closed.
func (a *App) stepTreeExpandAll(p *project) {
	t := &p.tree
	if !t.expandingAll || t.root == nil {
		return
	}
	var ask []string
	limited := false
	for queue := []*treeNode{t.root}; len(queue) > 0; queue = queue[1:] {
		n := queue[0]
		if !n.dir || n.empty {
			continue
		}
		if !n.expanded {
			if t.expandSeen[n.id] {
				continue
			}
			if t.expandReadsLeft == 0 || len(t.expandSeen) >= treeExpandAllLimit {
				limited = true
				break
			}
			t.expandReadsLeft--
			t.expandSeen[n.id] = true
			n.expanded = true
			t.markRowsDirty(nil)
			ask = append(ask, n.path)
		}
		if n.listed {
			queue = append(queue, n.children...)
		}
	}
	if len(ask) != 0 {
		a.listTree(p, ask...)
	}
	// Outstanding listings may discover empty folders and release expansion slots.
	if t.reading || len(t.pending) != 0 {
		return
	}
	t.expandingAll, t.expandSeen = false, nil
	if limited {
		reason := "folder_limit"
		if t.expandReadsLeft == 0 {
			reason = "read_limit"
		}
		a.emit(treeExpansionLimitedLevel, treeExpansionLimitedEvent,
			treeExpansionLimitedFields(reason, treeExpandAllReadLimit-t.expandReadsLeft))
		a.notify(i18n.Shared(a.language(), "desktop.project.expandAllIncomplete"))
	}
}

// collapseProjectTree closes every folder under the root, ending Expand All and locating a
// file. A selected row the collapse hides gives the selection to the row it is now hidden
// under; the focus stays on the button that asked for the collapse.
func (a *App) collapseProjectTree(p *project) {
	t := &p.tree
	if t.root == nil {
		return
	}
	t.expandingAll, t.expandSeen = false, nil
	t.reveal, t.revealAsked = "", nil
	var collapse func(*treeNode)
	collapse = func(n *treeNode) {
		for _, child := range n.children {
			if child.dir {
				child.expanded = false
				collapse(child)
			}
		}
	}
	collapse(t.root)
	t.markRowsDirty(nil)
	if a.refreshTreeRows(p, nil) {
		t.show = t.selected
	}
	a.pruneTreeWatches(p)
}
