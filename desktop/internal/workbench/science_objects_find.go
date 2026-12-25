package workbench

import (
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"unicode"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/ui"
)

// scienceObjectFindLimit is the R session's objectFind name cap. This tree
// does not walk names. A position past the cap is not shown, even when a
// reply includes one after the session says the scan stopped.
const scienceObjectFindLimit = 100000

// Find replies stay on the desktop. The interpreter never sees the token.
var scienceObjectFindToken atomic.Uint64

// One search covers the loaded tree plus the direct children of one
// expanded list. The hit page never replaces that list's regular child page.
type scienceObjectFind struct {
	findToken       uint64
	findPageToken   uint64 // Accepted page under the pointer, independent of a pending read.
	findKey         int
	findQuery       string
	findAnswered    bool
	findStopped     uint64 // Stopped request, used to reject stale retries.
	findRetryOffset int
	findTruncated   bool
	findMore        bool
	findTotal       int // Full list size, including items beyond the scan cap.
	findMatched     int // Hits in the part of the list R actually searched.
	findOffset      int // Number of hits preceding this page.
	findCount       int // Includes hits already present on the regular child page.
	findPositions   map[int]bool
	findReveal      bool
	descendants     *scienceObjectDescendants
}

func scienceObjectFindQuery(raw string) (string, bool) {
	if raw == "" || len(raw) > 256 || !utf8.ValidString(raw) || strings.IndexFunc(raw, unicode.IsControl) >= 0 {
		return "", false
	}
	return raw, true
}

// namesPastPage is an expanded branch whose loaded child page is not the
// whole list. Active and lazy bindings are not searched: objectFind would
// refuse them, and this path must not force them.
func (row scienceObjectRow) namesPastPage() bool {
	if row.found || row.item == nil || row.item.Binding != "" || row.count <= 0 || row.item.ChildCount <= 0 {
		return false
	}
	return row.offset > 0 || row.offset+row.count < row.item.ChildCount
}

func (v *scienceObjectCatalog) noteFindQuery(raw string) {
	if v.findKey == 0 {
		return
	}
	if raw == v.findQuery {
		if parent, ok := v.objectFindParent(); ok && parent.key == v.findKey {
			return
		}
	}
	v.dropFound()
	v.resetObjectFind()
}

func (v *scienceObjectCatalog) resetObjectFind() {
	v.scienceObjectFind = scienceObjectFind{}
	v.dirty = true
}

func (v *scienceObjectCatalog) dropFound() {
	// Temporary results can be expanded like any other list. Remove the
	// whole subtree so an orphan cannot be copied or inspected as a sibling.
	v.rows = slices.DeleteFunc(v.rows, func(row scienceObjectRow) bool {
		if row.found {
			if v.selected == row.key {
				v.selected = v.findKey
			}
			if v.pending == row.key {
				v.pending = 0
			}
		}
		return row.found
	})
	v.dirty = true
}

func (parent scienceObjectRow) contains(row scienceObjectRow) bool {
	return parent.root == row.root && parent.environment == row.environment &&
		parent.ancestorOf(row.path, row.members)
}

func (v *scienceObjectCatalog) objectFindParent() (scienceObjectRow, bool) {
	if v.recursive {
		return v.descendantParent()
	}
	var selected, nearest, fallback scienceObjectRow
	if v.selected != 0 {
		for _, row := range v.rows {
			if row.key == v.selected {
				selected = row
				break
			}
		}
	}
	// A visible child can have multiple paged ancestors. Search the deepest
	// one containing the selection, including the selected list itself.
	visible := false
	builtin := v.filter.builtin.or(v.builtinDefault())
	for _, row := range v.rows {
		if len(row.path) == 0 {
			visible = v.filter.hidden.allows(strings.HasPrefix(row.root, ".")) && builtin.allows(row.item.Builtin)
		}
		if !visible || !row.namesPastPage() {
			continue
		}
		if selected.key != 0 && row.contains(selected) {
			nearest = row
		}
		if fallback.key == 0 || row.key == v.findKey {
			fallback = row
		}
	}
	if nearest.key != 0 {
		return nearest, true
	}
	return fallback, fallback.key != 0
}

func (parent scienceObjectRow) findRequest(query string, offset int) datasession.Request {
	req := parent.request("objectFind")
	req.ObjectPath = slices.Clone(parent.path)
	req.ObjectMembers = slices.Clone(parent.members)
	req.Query, req.Offset, req.Limit = query, offset, scienceObjectPage
	req.Silent = true
	req.FindToken = scienceObjectFindToken.Add(1)
	return req
}

// sync invalidates a changed query or branch before rendering. Redraws
// cannot repeat an unanswered request or advance the hit page.
func (v *scienceObjectCatalog) objectFindRequest(busy bool) (datasession.Request, bool) {
	if v == nil || busy || v.pending != 0 || v.findToken != 0 || v.findAnswered {
		return datasession.Request{}, false
	}
	query, ok := scienceObjectFindQuery(strings.TrimSpace(v.query.Text()))
	if !ok {
		return datasession.Request{}, false
	}
	parent, ok := v.objectFindParent()
	if !ok {
		return datasession.Request{}, false
	}
	req := parent.findRequest(query, 0)
	req.Recursive = v.recursive
	v.scienceObjectFind = scienceObjectFind{findToken: req.FindToken, findKey: parent.key, findQuery: query}
	return req, true
}

func (v *scienceObjectCatalog) findParent() (scienceObjectRow, bool) {
	if v == nil || v.findKey == 0 {
		return scienceObjectRow{}, false
	}
	if v.recursive {
		parent, ok := v.descendantParent()
		return parent, ok && parent.key == v.findKey
	}
	for _, row := range v.rows {
		if row.key == v.findKey && row.namesPastPage() {
			return row, true
		}
	}
	return scienceObjectRow{}, false
}

// Offsets count matches, not child positions. A negative offset means no
// such page. Truncation limits the scanned source positions, but every
// reported match within that prefix is still available for paging.
func (v *scienceObjectCatalog) objectFindOffsets() (previous, next int) {
	previous, next = -1, -1
	limit := min(v.findMatched, scienceObjectFindLimit)
	if !v.findAnswered || v.findQuery == "" || v.findOffset < 0 || v.findOffset >= limit {
		return
	}
	if v.findOffset > 0 {
		previous = max(0, v.findOffset-scienceObjectPage)
	}
	if v.findMore && v.findCount > 0 && v.findOffset+v.findCount < limit {
		next = v.findOffset + v.findCount
	}
	return
}

func (v *scienceObjectCatalog) objectFindPage(busy bool, offset int) (datasession.Request, bool) {
	if v == nil || busy || v.pending != 0 || v.findToken != 0 || offset < 0 || strings.TrimSpace(v.query.Text()) != v.findQuery {
		return datasession.Request{}, false
	}
	if previous, next := v.objectFindOffsets(); offset != previous && offset != next {
		return datasession.Request{}, false
	}
	parent, ok := v.objectFindParent()
	if !ok || parent.key != v.findKey {
		return datasession.Request{}, false
	}
	req := parent.findRequest(v.findQuery, offset)
	req.Recursive = v.recursive
	v.findToken, v.findStopped = req.FindToken, 0
	return req, true
}

func (v *scienceObjectCatalog) finishFindInterrupt(req *datasession.Request) {
	if req.Op == "objectFind" && req.TakeInterrupt() == v.findInterrupt {
		v.findInterrupt = nil
	}
}

// Keep the last accepted page while a retry is pending. A new query,
// branch or session must never restart an earlier scan.
func (v *scienceObjectCatalog) retryObjectFind(stopped uint64, busy bool) (datasession.Request, bool) {
	if stopped == 0 || v.findStopped != stopped || busy || v.pending != 0 || v.findToken != 0 ||
		strings.TrimSpace(v.query.Text()) != v.findQuery {
		return datasession.Request{}, false
	}
	parent, ok := v.objectFindParent()
	if !ok || parent.key != v.findKey {
		return datasession.Request{}, false
	}
	req := parent.findRequest(v.findQuery, v.findRetryOffset)
	req.Recursive = v.recursive
	v.findToken, v.findStopped = req.FindToken, 0
	return req, true
}

func (v *scienceObjectCatalog) acceptObjectFind(req datasession.Request, reply datasession.Response) bool {
	if req.Op != "objectFind" || req.FindToken == 0 || req.FindToken != v.findToken || req.Recursive != v.recursive ||
		req.Offset < 0 || req.Offset >= scienceObjectFindLimit ||
		req.ObjectKey == 0 || req.ObjectKey != v.findKey || req.Query != v.findQuery {
		return false
	}
	if reply.Interrupted {
		// A partial result must neither replace the old page nor auto-submit
		// itself on the very next paint. Only an explicit retry restarts it.
		parent, ok := v.findParent()
		if !ok || !parent.matchesPath(req) || strings.TrimSpace(v.query.Text()) != req.Query {
			v.dropFound()
			v.resetObjectFind()
			return false
		}
		v.findToken, v.findAnswered = 0, true
		v.findStopped, v.findRetryOffset = req.FindToken, req.Offset
		return true
	}
	v.dropFound()
	v.scienceObjectFind = scienceObjectFind{findKey: req.ObjectKey, findQuery: req.Query, findAnswered: true, findPageToken: req.FindToken}
	index := slices.IndexFunc(v.rows, func(row scienceObjectRow) bool { return row.key == req.ObjectKey })
	if index < 0 || strings.TrimSpace(v.query.Text()) != req.Query {
		v.resetObjectFind()
		return false
	}
	parent := v.rows[index]
	if !parent.matchesPath(req) ||
		!req.Recursive && !parent.namesPastPage() {
		v.resetObjectFind()
		return false
	}
	found := reply.ObjectFind
	if req.Recursive {
		if selected, ok := v.descendantParent(); !ok || selected.key != parent.key {
			v.resetObjectFind()
			return false
		}
		if !reply.OK {
			found = nil
		}
		v.acceptDescendants(req, parent, found)
		return true
	}
	if !reply.OK || found == nil || found.Recursive || len(found.Matches) > scienceObjectPage || found.ChildCount < 0 ||
		found.Matched < 0 || found.Matched > found.ChildCount || req.Offset > found.Matched {
		return true
	}
	v.findTotal, v.findMatched = found.ChildCount, min(found.Matched, scienceObjectFindLimit)
	v.findOffset, v.findMore = req.Offset, found.More
	v.findTruncated = found.Truncated || found.ChildCount > scienceObjectFindLimit
	v.findPositions = make(map[int]bool, len(found.Matches))
	// Source indices are absolute and one-based. Weave temporary hits
	// around the ordinary page, keeping expanded children and their keys.
	var before, after []scienceObjectRow
	for i := range found.Matches {
		match := &found.Matches[i]
		pos := match.Position
		if match.Name == "" || !parent.validChild(match.Member) || pos < 1 || pos > min(found.ChildCount, scienceObjectFindLimit) || v.findPositions[pos] ||
			v.findOffset >= v.findMatched {
			continue
		}
		v.findPositions[pos] = true
		if pos > parent.offset && pos <= parent.offset+parent.count {
			continue
		}
		row := v.childRow(parent, pos, match)
		row.found = true
		if pos <= parent.offset {
			before = append(before, row)
		} else {
			after = append(after, row)
		}
	}
	end := index + 1
	for end < len(v.rows) && len(v.rows[end].path) > len(parent.path) {
		end++
	}
	v.rows = slices.Insert(v.rows, end, after...)
	v.rows = slices.Insert(v.rows, index+1, before...)
	v.findCount = len(v.findPositions)
	v.findReveal = v.findCount > 0
	return true
}

// Only direct children of the searched list participate in hit paging.
// Matching descendants and hits in other loaded branches stay searchable.
func (parent scienceObjectRow) directChild(row scienceObjectRow) bool {
	return parent.key != 0 && len(row.path) == len(parent.path)+1 && parent.contains(row)
}

func (v *scienceObjectCatalog) revealObjectFind() {
	v.findReveal = false
	parent, ok := v.findParent()
	if !ok {
		return
	}
	for i, index := range v.indices {
		row := v.rows[index]
		if parent.directChild(row) && v.findPositions[row.path[len(parent.path)]] {
			// Keep consecutive ancestors in view for context. On deep
			// branches reserve room for the first match.
			top := i
			for top > 0 && i-top < 2 && v.visible(top-1).contains(row) {
				top--
			}
			v.tree.ScrollTo(top, ui.ListStart)
			return
		}
	}
}

func (a *App) receiveScienceObjectFind(p *project, req datasession.Request, reply datasession.Response) {
	if p == nil || p != a.project || p.science.active() != &integrations.R {
		return
	}
	v := &p.science.panels.objects
	if !v.acceptObjectFind(req, reply) {
		return
	}
	if reply.OK || reply.Interrupted || reply.Error == "" {
		return
	}
	a.operationFailed("science_object_find", errors.New(reply.Error))
	a.notifyError(reply.Error)
}
