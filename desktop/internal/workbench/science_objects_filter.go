package workbench

import (
	"slices"
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
)

type scienceObjectGroup uint16

const (
	objectTables scienceObjectGroup = 1 << iota
	objectVectors
	objectLists
	objectFunctions
	objectEnvironments
	objectModels
	objectPlots
	objectDeferred
	objectOther
)

// Kind may describe a base class, while Type is the exact class shown in
// the tree. Inspecting a promise or active binding here must never force it.
func objectGroup(item *datasession.Object) scienceObjectGroup {
	switch {
	case item.Binding != "":
		return objectDeferred
	case item.Table:
		return objectTables
	case item.Widget:
		return objectPlots
	}
	kind := item.Kind
	if kind == "" {
		kind = item.Type
	}
	switch kind {
	case "numeric", "double", "integer", "logical", "complex", "character", "raw",
		"factor", "ordered", "Date", "POSIXct", "POSIXlt", "POSIXt", "difftime", "hms",
		"array", "ts", "mts", "xts", "zoo", "integer64", "labelled", "haven_labelled", "haven_labelled_spss":
		return objectVectors
	case "list", "pairlist":
		return objectLists
	case "function", "closure", "builtin", "special":
		return objectFunctions
	case "environment", "r6", "R6", "R6ClassGenerator":
		return objectEnvironments
	case "lm", "glm", "mlm", "nls", "htest":
		return objectModels
	case "ggplot", "ggplot2::ggplot", "recordedplot":
		return objectPlots
	}
	return objectOther
}

type objectVisibility uint8

const (
	objectDefault objectVisibility = iota
	objectShow
	objectOnly
	objectHide
)

func (mode objectVisibility) or(fallback objectVisibility) objectVisibility {
	if mode == objectDefault {
		return fallback
	}
	return mode
}

func (mode objectVisibility) allows(flag bool) bool {
	if flag {
		return mode != objectHide
	}
	return mode != objectOnly
}

type scienceObjectFilter struct {
	groups          scienceObjectGroup
	class           string
	hidden, builtin objectVisibility
}

func (v *scienceObjectCatalog) filtering() bool {
	return v.applied != "" || v.appliedFilter != (scienceObjectFilter{})
}

func (v *scienceObjectCatalog) resetEnvironmentFilter() {
	v.filter = scienceObjectFilter{}
	v.filterOpen, v.dirty = false, true
}

func (v *scienceObjectCatalog) objectFilter(tables bool) scienceObjectFilter {
	f := v.filter
	if tables {
		f.groups, f.class = objectTables, ""
	}
	return f
}

func (v *scienceObjectCatalog) setTablesOnly(tables *bool, enabled bool) {
	*tables = enabled
	v.filter.groups, v.filter.class = 0, ""
}

func (v *scienceObjectCatalog) toggleGroup(tables *bool, group scienceObjectGroup) {
	next := v.objectFilter(*tables).groups ^ group
	v.setTablesOnly(tables, next == objectTables)
	if !*tables {
		v.filter.groups = next
	}
}

func (v *scienceObjectCatalog) builtinDefault() objectVisibility {
	if v.environment == "" {
		return objectHide
	}
	return objectShow
}

func (v *scienceObjectCatalog) showBuiltinRoots() bool {
	return v.environment == "" && (v.filter.builtin == objectShow || v.filter.builtin == objectOnly)
}

// The global snapshot keeps system bindings at its end. Add or remove
// their branches without rebuilding user rows or changing their keys.
func (v *scienceObjectCatalog) syncBuiltinRows() {
	show := v.showBuiltinRoots()
	if v.environment != "" || show == v.builtinRows {
		return
	}
	v.builtinRows, v.dirty = show, true
	if show {
		for i := range v.snapshot {
			if item := &v.snapshot[i]; item.Builtin {
				v.rows = append(v.rows, v.newRow(item.Name, nil, item))
			}
		}
		return
	}
	drop := false
	v.rows = slices.DeleteFunc(v.rows, func(row scienceObjectRow) bool {
		if len(row.path) == 0 {
			drop = row.item.Builtin
		}
		if drop && row.key == v.pending {
			v.pending = 0
		}
		return drop
	})
}

func (f scienceObjectFilter) matches(item *datasession.Object, needle string) bool {
	if f.groups != 0 && objectGroup(item)&f.groups == 0 ||
		f.class != "" && (item.Binding != "" || item.Type != f.class) {
		return false
	}
	return needle == "" || strings.Contains(strings.ToLower(item.Name), needle) ||
		item.Member != "" && item.Member != item.Name && strings.Contains(strings.ToLower(item.Member), needle) ||
		strings.Contains(strings.ToLower(item.Type), needle) ||
		strings.Contains(strings.ToLower(item.Summary), needle)
}

// Visibility refers to a binding in the selected environment. A list
// field named ".x" is not a hidden binding. Search and type filters match
// each loaded value, retaining the path to it without counting ancestors.
func (v *scienceObjectCatalog) filterRows() {
	f := v.appliedFilter
	f.builtin = f.builtin.or(v.builtinDefault())
	parent, _ := v.findParent()
	for end := len(v.rows); end > 0; {
		start := end - 1
		for start > 0 && len(v.rows[start].path) != 0 {
			start--
		}
		root := v.rows[start].item
		if f.hidden.allows(strings.HasPrefix(root.Name, ".")) && f.builtin.allows(root.Builtin) {
			depth := 0
			for i := end - 1; i >= start; i-- {
				row := &v.rows[i]
				match := f.matches(row.item, v.applied)
				if parent.directChild(*row) {
					pos := row.path[len(parent.path)]
					switch {
					case row.found || v.findPositions[pos] && strings.HasSuffix(row.item.Name, "…"):
						// R searches the full name but both children and
						// objectFind display a shortened label.
						match = f.matches(row.item, "")
					case (v.findTruncated || v.findMore || v.findOffset > 0) && !v.findPositions[pos]:
						// Keep the regular page intact for Esc, but do not repeat
						// its matches above every later page of search hits.
						match = false
					}
				}
				if match {
					v.matches++
				}
				if match || len(row.path) < depth {
					v.indices = append(v.indices, i)
					depth = len(row.path)
				}
			}
		}
		end = start
	}
	slices.Reverse(v.indices)
}

// Build exact-class choices on first opening the submenu, independently
// of the other filters. A narrower search must not remove menu choices.
func (v *scienceObjectCatalog) objectClasses() []string {
	if v.classes == nil {
		seen := make(map[string]bool)
		v.classes = []string{}
		for i := range v.rows {
			item := v.rows[i].item
			if name := item.Type; item.Binding == "" && name != "" && !seen[name] {
				seen[name] = true
				v.classes = append(v.classes, name)
			}
		}
		slices.Sort(v.classes)
	}
	return v.classes
}
