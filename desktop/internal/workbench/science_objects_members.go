package workbench

import (
	"slices"
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
)

// Positional paths keep blank and duplicate list names addressable. A stored
// slot or environment field also needs its exact key at that index. Plain paths
// use nil, keeping existing R replies and large list pages unchanged.
func scienceMemberAt(keys []string, step int) string {
	if len(keys) <= step {
		return ""
	}
	return keys[step]
}

func validScienceMember(key string) bool {
	return len(key) > 1 && len(key) <= 10001 && (key[0] == '@' || key[0] == '$' && key[1] != '.') && validScienceObjectRoot(key[1:])
}

func (r scienceObjectRow) matchesPath(req datasession.Request) bool {
	return r.environment == req.Environment && r.root == req.Name &&
		slices.Equal(r.path, req.ObjectPath) && slices.Equal(r.members, req.ObjectMembers)
}

func (r scienceObjectRow) validChild(key string) bool {
	if r.item == nil {
		return false
	}
	switch r.item.Kind {
	case "s4":
		return validScienceMember(key) && key[0] == '@'
	case "environment", "r6":
		return validScienceMember(key) && key[0] == '$'
	default:
		return key == ""
	}
}

func (r scienceObjectRow) ancestorOf(path []int, keys []string) bool {
	if len(path) < len(r.path) || !slices.Equal(path[:len(r.path)], r.path) {
		return false
	}
	for step := range r.path {
		if scienceMemberAt(r.members, step) != scienceMemberAt(keys, step) {
			return false
		}
	}
	return true
}

func (v *scienceObjectCatalog) childRow(parent scienceObjectRow, pos int, item *datasession.Object) scienceObjectRow {
	row := v.newRow(parent.root, append(slices.Clip(parent.path), pos), item)
	if len(parent.members) > 0 || item.Member != "" {
		row.members = make([]string, len(row.path))
		copy(row.members, parent.members)
		row.members[len(parent.path)] = item.Member
	}
	return row
}

func (r scienceObjectRow) reference() string {
	if len(r.members) == 0 {
		return scienceObjectReference(r.environment, r.root, r.path)
	}
	if len(r.members) != len(r.path) {
		return ""
	}
	root := scienceObjectReference(r.environment, r.root, nil)
	if root == "" {
		return ""
	}
	// Wrap the full path so far. A name with quotes, controls or R source
	// is always a string literal, never an expression or a display label.
	var code strings.Builder
	for i := len(r.members) - 1; i >= 0; i-- {
		key := r.members[i]
		if key == "" {
			continue
		}
		if !validScienceMember(key) {
			return ""
		}
		if key[0] == '$' {
			code.WriteString("base::get(")
			code.WriteString(scienceObjectQuoted(key[1:]))
			code.WriteString(", envir = ")
		} else {
			code.WriteString("methods::slot(")
		}
	}
	code.WriteString(root)
	for step, key := range r.members {
		if r.path[step] < 1 {
			return ""
		}
		if key == "" {
			code.WriteString(scienceObjectPath("", r.path[step:step+1]))
			continue
		}
		if key[0] == '$' {
			code.WriteString(", inherits = FALSE)")
			continue
		}
		code.WriteString(", ")
		code.WriteString(scienceObjectQuoted(key[1:]))
		code.WriteByte(')')
	}
	return code.String()
}
