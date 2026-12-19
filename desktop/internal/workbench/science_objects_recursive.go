package workbench

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/vivaui/viva/ui"
)

const scienceObjectMaxDepth = 16

// A recursive page is separate from the ordinary tree. In particular, two
// hits with the same position under different parents must not be merged.
type scienceObjectDescendants struct {
	rows         []scienceObjectHit
	visible      []int
	filter       scienceObjectFilter
	list         ui.ListState
	scanned      int
	depthLimited bool
	invalid      bool
}

type scienceObjectHit struct {
	row        scienceObjectRow
	ancestors  string
	expression string
}

func (row scienceObjectRow) canSearchDescendants() bool {
	if row.item == nil || row.found || row.item.Binding != "" || row.item.ChildCount < 1 || len(row.path) >= scienceObjectMaxDepth {
		return false
	}
	// Vectors remain searchable on their own page. Descending through
	// list and data frame storage avoids scanning every cell of a column.
	return row.item.SearchDescendants
}

// Prefer the selected branch itself, even if it is still collapsed. A
// selected leaf belongs to its nearest enclosing list. Never silently move
// to another root when the selection is protected or filtered out.
func (v *scienceObjectCatalog) descendantParent() (scienceObjectRow, bool) {
	if v.selected == 0 && !v.expanded {
		return scienceObjectRow{}, false
	}
	builtin := v.filter.builtin.or(v.builtinDefault())
	root := -1
	for i := range v.rows {
		row := &v.rows[i]
		if len(row.path) == 0 {
			root = i
		}
		if v.selected == 0 {
			if row.count == 0 || !row.canSearchDescendants() {
				continue
			}
		} else if row.key != v.selected {
			continue
		}
		if root < 0 || !v.filter.hidden.allows(strings.HasPrefix(row.root, ".")) || !builtin.allows(v.rows[root].item.Builtin) {
			continue
		}
		// Sibling labels need not be unique. Search only this root and
		// walk back to the actual ancestor by position.
		for j := i; j >= root; j-- {
			parent := &v.rows[j]
			if parent.canSearchDescendants() && parent.contains(*row) {
				return *parent, true
			}
		}
		break
	}
	return scienceObjectRow{}, false
}

func (v *scienceObjectCatalog) setRecursive(enabled bool) {
	if enabled != v.recursive {
		v.dropFound()
		v.resetObjectFind()
		v.recursive = enabled
	}
}

func (v *scienceObjectCatalog) acceptDescendants(req datasession.Request, parent scienceObjectRow, found *datasession.ObjectFind) {
	// Never expose a partial page after an invalid path. Retrying must
	// require a fresh query, not a repaint loop against an older service.
	page := &scienceObjectDescendants{invalid: true}
	v.descendants = page
	if found == nil || !found.Recursive || found.ChildCount != parent.item.ChildCount ||
		found.Scanned < 0 || found.Scanned > scienceObjectFindLimit || found.Matched < req.Offset || found.Matched > found.Scanned ||
		found.Truncated && found.Scanned != scienceObjectFindLimit || !found.Truncated && found.Scanned < found.ChildCount ||
		len(found.Paths) != len(found.Matches) || len(found.Matches) != min(scienceObjectPage, found.Matched-req.Offset) ||
		found.More != (req.Offset+len(found.Matches) < found.Matched) {
		return
	}
	rows := make([]scienceObjectHit, len(found.Matches))
	for i := range found.Matches {
		item, trace := &found.Matches[i], found.Paths[i]
		path := trace.Path
		if len(path) <= len(parent.path) || len(path) > scienceObjectMaxDepth || !slices.Equal(path[:len(parent.path)], parent.path) ||
			len(trace.Ancestors) != len(path)-len(parent.path)-1 || item.Name == "" || item.Binding != "" ||
			path[len(parent.path)] > found.ChildCount || path[len(path)-1] != item.Position ||
			i > 0 && slices.Compare(found.Paths[i-1].Path, path) >= 0 {
			return
		}
		remaining := found.Scanned
		for _, index := range path[len(parent.path):] {
			if index <= 0 || index > remaining {
				return
			}
			remaining -= index
		}
		for _, label := range trace.Ancestors {
			if label == "" || !utf8.ValidString(label) || utf8.RuneCountInString(label) > 80 {
				return
			}
		}
		code := scienceObjectReference(parent.environment, parent.root, path)
		if code == "" {
			return
		}
		row := v.newRow(parent.root, slices.Clone(path), item)
		rows[i] = scienceObjectHit{row: row, ancestors: strings.Join(trace.Ancestors, " › "), expression: code}
	}
	page.rows, page.invalid = rows, false
	page.scanned, page.depthLimited = found.Scanned, found.DepthLimited
	v.findMatched, v.findOffset, v.findCount = found.Matched, req.Offset, len(rows)
	v.findTotal, v.findMore, v.findTruncated = found.ChildCount, found.More, found.Truncated
}

func (page *scienceObjectDescendants) filterRows(filter scienceObjectFilter) {
	if page.visible != nil && page.filter == filter {
		return
	}
	page.filter, page.list = filter, ui.ListState{}
	page.visible = make([]int, 0, len(page.rows))
	for i, hit := range page.rows {
		if filter.matches(hit.row.item, "") {
			page.visible = append(page.visible, i)
		}
	}
}
