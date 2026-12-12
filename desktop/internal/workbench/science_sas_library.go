package workbench

import (
	"strings"

	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// A SAS session keeps metadata for one expanded table at a time. Key the
// selection by its full path so identical names in different libraries stay
// distinct, even after a refresh reorders the server response.
type sasLibraryPath struct {
	library, table, field string
}

type sasLibraryRow struct {
	path             sasLibraryPath
	name             string
	key, depth, size int
	branch, expanded bool
	library          *datasession.Library
	table            *datasession.Object
	field            *datasession.Column
}

type sasLibraryView struct {
	tree            ui.TreeState
	focused         gfx.ID
	rows            []sasLibraryRow
	index           int
	selected        sasLibraryPath
	query, applied  string
	expanded        map[string]bool
	foldedMatches   map[string]bool
	closed, dirty   bool
	expandedTable   string
	server, dataset string
	libraries       []datasession.Library
	objects         []datasession.Object
	fields          []datasession.Column
}

func sameSASListing[T any](a, b []T) bool {
	return len(a) == len(b) && (len(a) == 0 || &a[0] == &b[0])
}

// Each response replaces immutable slices. Group once per change, keeping the
// server's WORK-first order and stable tree keys while a filter hides siblings.
func (v *sasLibraryView) rebuild(s *scienceState, server string) {
	needle := strings.ToLower(strings.TrimSpace(v.query))
	if !v.dirty && needle == v.applied && v.server == server && s.schemaName == v.dataset &&
		sameSASListing(s.libraries, v.libraries) && sameSASListing(s.objects, v.objects) && sameSASListing(s.schema, v.fields) {
		return
	}
	if needle != v.applied {
		v.closed, v.foldedMatches = false, nil
		v.tree.ScrollTo(0, ui.ListStart)
	}
	if v.expanded == nil {
		v.expanded = map[string]bool{"WORK": true}
	}
	// An explicit refresh can invalidate the current table's metadata
	// without changing its name. Leave a pending request for another table alone.
	if v.expandedTable == v.dataset && s.schemaName != v.dataset {
		v.expandedTable = ""
	}
	v.applied, v.server, v.dirty = needle, server, false
	v.libraries, v.objects, v.dataset, v.fields = s.libraries, s.objects, s.schemaName, s.schema
	clear(v.rows)
	v.rows = v.rows[:0]
	v.index = -1

	type group struct {
		lib    datasession.Library
		match  bool
		tables []int
	}
	groups := make([]group, 0, len(v.libraries))
	byName := make(map[string]int, len(v.libraries))
	add := func(lib datasession.Library) int {
		name := strings.ToUpper(lib.Name)
		if i, ok := byName[name]; ok {
			return i
		}
		i := len(groups)
		byName[name] = i
		match := needle == "" || strings.Contains(strings.ToLower(lib.Name), needle)
		groups = append(groups, group{lib: lib, match: match})
		return i
	}
	for _, lib := range v.libraries {
		add(lib)
	}
	for i, obj := range v.objects {
		lib, member, ok := strings.Cut(obj.Name, ".")
		if !obj.Table || !ok || lib == "" || member == "" {
			continue
		}
		groupIndex := add(datasession.Library{Name: lib})
		g := &groups[groupIndex]
		if g.match || strings.Contains(strings.ToLower(obj.Name), needle) || strings.Contains(strings.ToLower(obj.Summary), needle) {
			g.tables = append(g.tables, i)
		}
	}
	if len(groups) == 0 {
		return
	}
	v.rows = append(v.rows, sasLibraryRow{name: server, branch: true, expanded: !v.closed})
	for i := range groups {
		g := &groups[i]
		if !g.match && len(g.tables) == 0 {
			continue
		}
		v.rows[0].size++
		if v.closed {
			continue
		}
		path := sasLibraryPath{library: g.lib.Name}
		open := v.expanded[path.library]
		if needle != "" {
			open = !v.foldedMatches[path.library]
		}
		v.rows = append(v.rows, sasLibraryRow{
			path: path, name: path.library, key: i + 1, depth: 1, size: len(g.tables),
			library: &g.lib, branch: len(g.tables) != 0, expanded: open,
		})
		if !open {
			continue
		}
		for _, j := range g.tables {
			obj := &v.objects[j]
			path.table = obj.Name
			_, name, _ := strings.Cut(obj.Name, ".")
			show := obj.Name == v.expandedTable && v.dataset == obj.Name
			v.rows = append(v.rows, sasLibraryRow{
				path: path, name: name, key: 1 + len(groups) + j, depth: 2,
				table: obj, branch: true, expanded: show,
			})
			if show {
				for k := range v.fields {
					field := &v.fields[k]
					child := path
					child.field = field.Name
					v.rows = append(v.rows, sasLibraryRow{
						path: child, name: child.field, key: 1 + len(groups) + len(v.objects) + k,
						depth: 3, table: obj, field: field,
					})
				}
			}
		}
	}
	if v.rows[0].size == 0 {
		v.rows = v.rows[:0]
	}
	for i := range v.rows {
		if v.rows[i].path == v.selected {
			v.index = i
			break
		}
	}
}

func (v *sasLibraryView) choose(i int) {
	v.index, v.selected = i, v.rows[i].path
}

// Expanding is the only navigation gesture that may need a schema request.
// A single click leaves the session free to open the data on a double click.
func (v *sasLibraryView) toggle(row sasLibraryRow, busy bool) bool {
	if !row.branch {
		return false
	}
	v.dirty = true
	switch row.depth {
	case 0:
		v.closed = row.expanded
	case 1:
		if v.applied == "" {
			v.expanded[row.path.library] = !row.expanded
		} else {
			if v.foldedMatches == nil {
				v.foldedMatches = make(map[string]bool)
			}
			v.foldedMatches[row.path.library] = row.expanded
		}
	case 2:
		switch {
		case row.expanded:
			v.expandedTable = ""
		case row.path.table == v.dataset:
			v.expandedTable = row.path.table
		case !busy:
			v.expandedTable = row.path.table
			return true
		}
	}
	return false
}
