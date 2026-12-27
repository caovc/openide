package workbench

import (
	"slices"
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// Expanded branches retain one page each. Replacing a page drops all its
// descendants, including any outstanding request's original row identity.
const (
	scienceObjectPage   = 50
	scienceOpenBranches = 32
)

type scienceObjectCatalog struct {
	catalogStatus    string
	workspaceBlocked bool
	scienceEnvironment
	scienceObjectFind
	// Kept outside the query so editing or collapsing it can stop the old scan.
	findInterrupt              *datasession.Interrupt
	recursive                  bool
	snapshot                   []datasession.Object
	query                      ui.Field
	applied                    string
	filter, appliedFilter      scienceObjectFilter
	filterOpen, builtinRows    bool
	classes                    []string
	dirty, expanded            bool
	indices                    []int // Visible rows within the loaded branches.
	matches                    int
	savedFirst, savedSelection int
	savedInset                 float32
	tree                       ui.TreeState
	focus                      gfx.ID
	rows                       []scienceObjectRow
	nextKey, selected, pending int
}

type scienceObjectRow struct {
	environment   string
	item          *datasession.Object
	root          string
	path          []int
	members       []string
	key           int
	offset, count int
	found         bool // Temporary search hit or a descendant expanded beneath it.
}

func (r scienceObjectRow) request(op string) datasession.Request {
	return datasession.Request{Op: op, Environment: r.environment, Name: r.root, ObjectPath: r.path, ObjectMembers: r.members, ObjectKey: r.key}
}

func (v *scienceObjectCatalog) newRow(root string, path []int, item *datasession.Object) scienceObjectRow {
	v.nextKey++
	return scienceObjectRow{environment: v.environment, key: v.nextKey, root: root, path: path, item: item}
}

func (v *scienceObjectCatalog) sync(items []datasession.Object, tables bool) {
	if len(items) != len(v.snapshot) || len(items) > 0 && &items[0] != &v.snapshot[0] {
		v.snapshot = items
		v.collapseAll()
	}
	raw := strings.TrimSpace(v.query.Text())
	needle := strings.ToLower(raw)
	filter := v.objectFilter(tables)
	v.noteFindQuery(raw)
	changed := needle != v.applied || filter != v.appliedFilter
	if !changed && !v.dirty {
		return
	}
	if changed && !v.filtering() {
		v.savedSelection, v.savedInset = v.selected, 0
		// Visible includes overscan. Saving its first row would creep up
		// the tree each time a search is cleared.
		if scroll := v.tree.Scroll; scroll != nil && v.tree.RowHeight > 0 {
			first := int(scroll.Offset / v.tree.RowHeight)
			if first >= 0 && first < len(v.indices) && v.indices[first] < len(v.rows) {
				v.savedFirst = v.visible(first).key
				v.savedInset = scroll.Offset - float32(first)*v.tree.RowHeight
			}
		}
	}
	v.syncBuiltinRows()
	if v.dirty {
		v.classes = nil
	}
	v.applied, v.appliedFilter, v.dirty = needle, filter, false
	v.matches, v.indices = 0, v.indices[:0]
	v.filterRows()
	v.expanded = v.hasBranches()
	if changed && !v.filtering() {
		v.selected = v.savedSelection
		first := slices.IndexFunc(v.indices, func(i int) bool { return v.rows[i].key == v.savedFirst })
		if first >= 0 && v.tree.Scroll != nil {
			v.tree.Scroll.ScrollTo(float32(first)*v.tree.RowHeight + v.savedInset)
		} else {
			v.tree.ScrollTo(0, ui.ListStart)
		}
		v.savedSelection, v.savedFirst, v.savedInset = 0, 0, 0
	} else if changed && len(v.indices) > 0 {
		v.tree.ScrollTo(0, ui.ListStart)
	}
	if v.findReveal {
		v.revealObjectFind()
	}
}

func (v *scienceObjectCatalog) visible(i int) scienceObjectRow {
	return v.rows[v.indices[i]]
}

func (v *scienceObjectCatalog) collapseAll() {
	v.recursive = false
	v.selected, v.pending = 0, 0
	v.savedFirst, v.savedSelection, v.dirty = 0, 0, true
	v.indices = v.indices[:0]
	v.builtinRows = v.environment != "" || v.showBuiltinRoots()
	v.rows = make([]scienceObjectRow, 0, len(v.snapshot))
	for i := range v.snapshot {
		item := &v.snapshot[i]
		if item.Builtin && !v.builtinRows {
			continue
		}
		v.rows = append(v.rows, v.newRow(item.Name, nil, item))
	}
	v.resetObjectFind()
	v.tree.ScrollTo(0, ui.ListStart)
}

func (v *scienceObjectCatalog) collapse(i int) {
	v.dirty = true
	end := i + 1
	for end < len(v.rows) && len(v.rows[end].path) > len(v.rows[i].path) {
		end++
	}
	// Replacing a child page also invalidates an in-flight search of that
	// page. A late answer must never reopen a collapsed branch.
	for _, row := range v.rows[i:end] {
		if row.key == v.findKey {
			v.resetObjectFind()
		}
		if row.key == v.pending {
			v.pending = 0
		}
		if row.key == v.selected {
			v.selected = v.rows[i].key
		}
		if row.key == v.savedSelection {
			v.savedSelection = v.rows[i].key
		}
		if row.key == v.savedFirst {
			v.savedFirst, v.savedInset = v.rows[i].key, 0
		}
	}
	v.rows = slices.Delete(v.rows, i+1, end)
	v.rows[i].count, v.rows[i].offset = 0, 0
}

func (v *scienceObjectCatalog) receive(req datasession.Request, r datasession.Response, err error) {
	if err != nil || req.Op == "start" {
		v.workspaceBlocked = false
	}
	if r.WorkspaceBlocked {
		v.workspaceBlocked = true
	}
	if err != nil {
		v.catalogStatus = ""
		v.resetEnvironment()
	}
	if err == nil && r.Environments != nil {
		v.environments = r.Environments
		if v.environment != "" && !slices.Contains(v.environments, v.environment) {
			v.switchEnvironment("", nil)
		}
	}
	if err == nil && r.Objects != nil {
		v.catalogStatus = r.CatalogStatus
		if r.Workspace != nil && r.Workspace.CatalogOmitted {
			v.catalogStatus = "omitted"
		}
		v.builtins, v.combined, v.combinedSource = r.BuiltinObjects, nil, nil
	}
	if err == nil && (req.Op == "environment" || req.Op == "resolveObject") {
		v.acceptEnvironment(req, r)
		return
	}
	if err != nil || v.environment == "" && (r.Objects != nil || req.Op == "execute" || req.Op == "objects" || req.Op == "clearObjects" || req.Op == "removeObjects") {
		v.invalidateRows()
		return
	}
	if req.Op != "children" || req.ObjectKey == 0 || req.ObjectKey != v.pending {
		return
	}
	v.pending = 0
	if !r.OK || len(r.Children) > scienceObjectPage {
		return
	}
	i := slices.IndexFunc(v.rows, func(row scienceObjectRow) bool { return row.key == req.ObjectKey })
	if i < 0 {
		return
	}
	parent := v.rows[i]
	if !parent.matchesPath(req) {
		return
	}
	for j := range r.Children {
		if !parent.validChild(r.Children[j].Member) {
			return
		}
	}
	v.collapse(i)
	if len(r.Children) == 0 {
		return
	}
	// At the memory bound evict the oldest visible branch outside the
	// current path. The interpreter's maximum path depth is smaller.
	open, oldest := 0, -1
	for j, row := range v.rows {
		if row.count == 0 {
			continue
		}
		open++
		if row.root == parent.root && len(row.path) < len(parent.path) && row.ancestorOf(parent.path, parent.members) {
			continue
		}
		if oldest < 0 || row.key < v.rows[oldest].key {
			oldest = j
		}
	}
	if open >= scienceOpenBranches && oldest >= 0 {
		v.collapse(oldest)
		i = slices.IndexFunc(v.rows, func(row scienceObjectRow) bool { return row.key == parent.key })
	}
	v.rows[i].offset, v.rows[i].count = req.Offset, len(r.Children)
	children := make([]scienceObjectRow, len(r.Children))
	for j := range r.Children {
		children[j] = v.childRow(parent, req.Offset+j+1, &r.Children[j])
		children[j].found = parent.found
	}
	v.rows = slices.Insert(v.rows, i+1, children...)
}
