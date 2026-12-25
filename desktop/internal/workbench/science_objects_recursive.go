package workbench

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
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

// A result is identified by its positions in this session's snapshot.
// Neither a shortened label nor a duplicate name identifies an object.
type scienceDescendantTarget struct {
	page              *scienceObjectDescendants
	hit               scienceObjectHit
	client            *datasession.Client
	generation, trust uint64
}

func (p *project) descendantTarget(page *scienceObjectDescendants, hit scienceObjectHit) scienceDescendantTarget {
	return scienceDescendantTarget{page: page, hit: hit, client: p.science.client, generation: p.science.rGeneration, trust: p.trust.revision}
}

func (t scienceDescendantTarget) current(p *project) bool {
	s, v := &p.science, &p.science.panels.objects
	page, row := t.page, t.hit.row
	if s.active() != &integrations.R || t.generation != s.rGeneration || t.client != s.client || t.trust != p.trust.revision ||
		page == nil || page.invalid || page != v.descendants || !v.recursive || v.findToken != 0 || !v.findAnswered ||
		strings.TrimSpace(v.query.Text()) != v.findQuery || page.filter != v.objectFilter(s.panels.tablesOnly) ||
		row.item == nil || row.item.Binding != "" || row.environment != v.environment {
		return false
	}
	// A replacement object list can arrive before the next paint rebuilds
	// the tree. A path in the old list could now name a different table.
	items := v.items(s)
	if len(items) == 0 || len(items) != len(v.snapshot) || &items[0] != &v.snapshot[0] {
		return false
	}
	parent, ok := v.findParent()
	if !ok || parent.item.ChildCount != v.findTotal || !parent.contains(row) || len(row.path) <= len(parent.path) ||
		row.reference() != t.hit.expression {
		return false
	}
	for _, i := range page.visible {
		visible := page.rows[i].row
		if visible.key == row.key && visible.item == row.item && slices.Equal(visible.path, row.path) && slices.Equal(visible.members, row.members) {
			return true
		}
	}
	return false
}

func (t scienceDescendantTarget) canRead(p *project) bool {
	if p.standalone || p.remote != nil || !p.trust.allowed() || p.science.busy || t.client == nil {
		return false
	}
	ctx := t.client.ArtifactContext()
	return ctx != nil && ctx.Err() == nil
}

func (t scienceDescendantTarget) request(p *project, op string) (datasession.Request, bool) {
	if !t.canRead(p) || !t.current(p) || op != "inspect" && (op != "table" || !t.hit.row.item.Table) {
		return datasession.Request{}, false
	}
	req := t.hit.row.request(op)
	req.ObjectPath = slices.Clone(req.ObjectPath)
	req.ObjectMembers = slices.Clone(req.ObjectMembers)
	return req, true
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
		if len(path) <= len(parent.path) || len(path) > scienceObjectMaxDepth || !parent.ancestorOf(path, trace.Members) ||
			len(trace.Members) != 0 && len(trace.Members) != len(path) ||
			!parent.validChild(scienceMemberAt(trace.Members, len(parent.path))) ||
			scienceMemberAt(trace.Members, len(path)-1) != item.Member ||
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
		row := v.newRow(parent.root, slices.Clone(path), item)
		row.members = slices.Clone(trace.Members)
		code := row.reference()
		if code == "" {
			return
		}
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
