package workbench

import (
	"slices"
	"strings"

	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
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
	snapshot                   []datasession.Object
	query                      ui.Field
	applied                    string
	onlyTables, dirty          bool
	indices                    []int // Visible rows within the loaded branches.
	matches                    int
	savedFirst, savedSelection int
	tree                       ui.TreeState
	focus                      gfx.ID
	rows                       []scienceObjectRow
	nextKey, selected, pending int
}

type scienceObjectRow struct {
	item          *datasession.Object
	root          string
	path          []int
	key           int
	offset, count int
}

func (r scienceObjectRow) request(op string) datasession.Request {
	return datasession.Request{Op: op, Name: r.root, ObjectPath: r.path, ObjectKey: r.key}
}

func (v *scienceObjectCatalog) newRow(root string, path []int, item *datasession.Object) scienceObjectRow {
	v.nextKey++
	return scienceObjectRow{key: v.nextKey, root: root, path: path, item: item}
}

func (v *scienceObjectCatalog) sync(items []datasession.Object, tables bool) {
	if len(items) != len(v.snapshot) || len(items) > 0 && &items[0] != &v.snapshot[0] {
		v.snapshot = items
		v.collapseAll()
	}
	needle := strings.ToLower(strings.TrimSpace(v.query.Text()))
	changed := needle != v.applied || tables != v.onlyTables
	if !changed && !v.dirty {
		return
	}
	filtered := needle != "" || tables
	if changed && filtered && v.applied == "" && !v.onlyTables {
		v.savedSelection = v.selected
		if first, last := v.tree.Visible(); first >= 0 && first <= last && first < len(v.rows) {
			v.savedFirst = v.rows[first].key
		}
	}
	v.applied, v.onlyTables, v.dirty = needle, tables, false
	v.matches, v.indices = 0, v.indices[:0]
	// Walk the flat tree backwards. Every match retains its chain of
	// ancestors without copying rows or changing their absolute R paths.
	depth := 0
	for i := len(v.rows) - 1; i >= 0; i-- {
		row := &v.rows[i]
		item := row.item
		match := (!tables || item.Table) && (needle == "" ||
			strings.Contains(strings.ToLower(item.Name), needle) ||
			strings.Contains(strings.ToLower(item.Type), needle) ||
			strings.Contains(strings.ToLower(item.Summary), needle))
		if match {
			v.matches++
		}
		if match || len(row.path) < depth {
			v.indices = append(v.indices, i)
			depth = len(row.path)
		}
	}
	slices.Reverse(v.indices)
	if changed {
		first := 0
		if !filtered {
			v.selected = v.savedSelection
			if v.savedFirst != 0 {
				first = max(0, slices.IndexFunc(v.rows, func(row scienceObjectRow) bool { return row.key == v.savedFirst }))
			}
			v.savedSelection, v.savedFirst = 0, 0
		}
		v.tree.ScrollTo(first, ui.ListStart)
	}
}

func (v *scienceObjectCatalog) visible(i int) scienceObjectRow {
	return v.rows[v.indices[i]]
}

func (v *scienceObjectCatalog) collapseAll() {
	v.selected, v.pending = 0, 0
	v.savedFirst, v.savedSelection, v.dirty = 0, 0, true
	v.rows = make([]scienceObjectRow, 0, len(v.snapshot))
	for i := range v.snapshot {
		item := &v.snapshot[i]
		v.rows = append(v.rows, v.newRow(item.Name, nil, item))
	}
	v.tree.ScrollTo(0, ui.ListStart)
}

func (v *scienceObjectCatalog) collapse(i int) {
	v.dirty = true
	end := i + 1
	for end < len(v.rows) && len(v.rows[end].path) > len(v.rows[i].path) {
		end++
	}
	v.rows = slices.Delete(v.rows, i+1, end)
	v.rows[i].count, v.rows[i].offset = 0, 0
}

func (v *scienceObjectCatalog) receive(req datasession.Request, r datasession.Response, err error) {
	if err != nil || r.Objects != nil || req.Op == "execute" || req.Op == "objects" {
		v.snapshot, v.rows, v.indices = nil, nil, nil
		v.pending, v.selected = 0, 0
		v.savedFirst, v.savedSelection, v.dirty = 0, 0, true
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
	if parent.root != req.Name || !slices.Equal(parent.path, req.ObjectPath) {
		return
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
		if row.root == parent.root && len(row.path) < len(parent.path) && slices.Equal(row.path, parent.path[:len(row.path)]) {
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
		path := append(slices.Clip(parent.path), req.Offset+j+1)
		children[j] = v.newRow(parent.root, path, &r.Children[j])
	}
	v.rows = slices.Insert(v.rows, i+1, children...)
}
