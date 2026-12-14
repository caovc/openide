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
)

// scienceObjectFindLimit is the R session's objectFind name cap. This tree
// does not walk names. A position past the cap is not shown, even when a
// reply includes one after the session says the scan stopped.
const scienceObjectFindLimit = 100000

// Find replies stay on the desktop. The interpreter never sees the token.
var scienceObjectFindToken atomic.Uint64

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
	// findQuery stays empty until a request is recorded. Rebuilding the tree
	// before that request must not look like the user changed the text.
	if raw == v.findQuery || v.findQuery == "" && v.findToken == 0 && !v.findAnswered && !v.findTruncated &&
		!v.findMore && v.findOffset == 0 && v.findCount == 0 &&
		len(v.foundItems) == 0 && !slices.ContainsFunc(v.rows, func(row scienceObjectRow) bool { return row.found }) {
		return
	}
	v.dropFound()
	v.resetObjectFind()
}

func (v *scienceObjectCatalog) resetObjectFind() {
	v.findToken = 0
	v.findKey = 0
	v.findQuery = ""
	v.findAnswered = false
	v.findTruncated = false
	v.findMore = false
	v.findTotal = 0
	v.findOffset = 0
	v.findCount = 0
	v.foundItems = nil
}

func (v *scienceObjectCatalog) dropFound() {
	before := len(v.rows)
	v.rows = slices.DeleteFunc(v.rows, func(row scienceObjectRow) bool { return row.found })
	v.foundItems = nil
	if len(v.rows) != before {
		v.dirty = true
	}
}

func (v *scienceObjectCatalog) objectFindParent() (scienceObjectRow, bool) {
	var first scienceObjectRow
	found := false
	for i := range v.rows {
		row := v.rows[i]
		if !row.namesPastPage() {
			continue
		}
		if v.branchContainsSelection(row) {
			return row, true
		}
		if !found {
			first, found = row, true
		}
	}
	return first, found
}

func (v *scienceObjectCatalog) branchContainsSelection(row scienceObjectRow) bool {
	if v.selected == 0 {
		return false
	}
	for i := range v.rows {
		other := v.rows[i]
		if other.key != v.selected {
			continue
		}
		if other.key == row.key {
			return true
		}
		if other.root != row.root || other.environment != row.environment || len(other.path) < len(row.path) {
			return false
		}
		return slices.Equal(other.path[:len(row.path)], row.path)
	}
	return false
}

// objectFindPlan is the one objectFind a new query would send. It does not
// mutate. Limit is one page of matches, not a scan of the loaded children.
// The offset stays at the first page. Another page is objectFindNext.
func (v *scienceObjectCatalog) objectFindPlan(busy bool) (datasession.Request, bool) {
	if v == nil || busy || v.pending != 0 {
		return datasession.Request{}, false
	}
	raw, ok := scienceObjectFindQuery(strings.TrimSpace(v.query.Text()))
	if !ok {
		return datasession.Request{}, false
	}
	parent, ok := v.objectFindParent()
	if !ok {
		return datasession.Request{}, false
	}
	if v.findQuery == raw && v.findKey == parent.key && (v.findToken != 0 || v.findAnswered) {
		return datasession.Request{}, false
	}
	req := parent.request("objectFind")
	req.ObjectPath = slices.Clone(parent.path)
	req.Query = raw
	req.Limit = scienceObjectPage
	req.Silent = true
	return req, true
}

func (v *scienceObjectCatalog) objectFindRequest(busy bool) (datasession.Request, bool) {
	req, ok := v.objectFindPlan(busy)
	if !ok {
		return datasession.Request{}, false
	}
	v.findToken = scienceObjectFindToken.Add(1)
	v.findKey = req.ObjectKey
	v.findQuery = req.Query
	v.findAnswered = false
	v.findTruncated = false
	v.findMore = false
	v.findTotal = 0
	v.findOffset = 0
	v.findCount = 0
	req.FindToken = v.findToken
	return req, true
}

// The session pages the hit list. The next offset is how many matches the
// previous reply already returned, which is the offset it accepts for the
// following page. An empty page does not advance.
func objectFindNextOffset(offset, returned int) (int, bool) {
	if offset < 0 || returned < 1 {
		return 0, false
	}
	next := offset + returned
	if next <= offset {
		return 0, false
	}
	return next, true
}

func (v *scienceObjectCatalog) findParent() (scienceObjectRow, bool) {
	if v == nil || v.findKey == 0 {
		return scienceObjectRow{}, false
	}
	for i := range v.rows {
		row := v.rows[i]
		if row.key == v.findKey && row.namesPastPage() {
			return row, true
		}
	}
	return scienceObjectRow{}, false
}

// objectFindNextReady is a reply that still has another page of matches
// inside the scan. A truncated reply does not, even when more is set.
func (v *scienceObjectCatalog) objectFindNextReady() bool {
	if v == nil || !v.findAnswered || !v.findMore || v.findTruncated || v.findQuery == "" {
		return false
	}
	if _, ok := objectFindNextOffset(v.findOffset, v.findCount); !ok {
		return false
	}
	_, ok := v.findParent()
	return ok
}

// objectFindNext is the one objectFind the next-page control sends. It uses
// the same query and the next hit offset. It does not read past a truncated
// scan, and a reply without more never reaches here.
func (v *scienceObjectCatalog) objectFindNext(busy bool) (datasession.Request, bool) {
	if v == nil || busy || v.pending != 0 || v.findToken != 0 || !v.objectFindNextReady() {
		return datasession.Request{}, false
	}
	raw, ok := scienceObjectFindQuery(strings.TrimSpace(v.query.Text()))
	if !ok || raw != v.findQuery {
		return datasession.Request{}, false
	}
	parent, ok := v.findParent()
	if !ok {
		return datasession.Request{}, false
	}
	next, ok := objectFindNextOffset(v.findOffset, v.findCount)
	if !ok {
		return datasession.Request{}, false
	}
	req := parent.request("objectFind")
	req.ObjectPath = slices.Clone(parent.path)
	req.Query = v.findQuery
	req.Limit = scienceObjectPage
	req.Offset = next
	req.Silent = true
	v.findToken = scienceObjectFindToken.Add(1)
	req.FindToken = v.findToken
	return req, true
}

func (v *scienceObjectCatalog) acceptObjectFind(req datasession.Request, reply datasession.Response) bool {
	if req.Op != "objectFind" || req.FindToken == 0 || req.FindToken != v.findToken ||
		req.ObjectKey == 0 || req.ObjectKey != v.findKey || req.Query != v.findQuery {
		return false
	}
	v.findToken = 0
	v.findAnswered = true
	v.findMore = false
	v.findCount = 0
	v.dropFound()
	if !reply.OK || reply.ObjectFind == nil {
		v.findTruncated = false
		v.findTotal = 0
		v.findOffset = 0
		v.dirty = true
		return true
	}
	found := reply.ObjectFind
	v.findTruncated = found.Truncated
	v.findTotal = found.ChildCount
	parentIndex := slices.IndexFunc(v.rows, func(row scienceObjectRow) bool { return row.key == req.ObjectKey && !row.found })
	if parentIndex < 0 {
		v.findTruncated = false
		v.findTotal = 0
		v.findOffset = 0
		v.dirty = true
		return true
	}
	parent := v.rows[parentIndex]
	if parent.root != req.Name || parent.environment != req.Environment || !slices.Equal(parent.path, req.ObjectPath) {
		v.findTruncated = false
		v.findTotal = 0
		v.findOffset = 0
		v.dirty = true
		return true
	}
	// Page from the reply, including matches that are already on screen.
	// Truncation stops the scan, so more does not ask for a following page.
	v.findOffset = req.Offset
	if !found.Truncated {
		if _, ok := objectFindNextOffset(req.Offset, len(found.Matches)); ok && found.More {
			v.findMore = true
			v.findCount = len(found.Matches)
		}
	}
	loaded := map[int]bool{}
	end := parentIndex + 1
	for end < len(v.rows) && len(v.rows[end].path) > len(parent.path) {
		if child := v.rows[end]; !child.found && len(child.path) == len(parent.path)+1 {
			loaded[child.path[len(child.path)-1]] = true
		}
		end++
	}
	items := make([]datasession.Object, 0, len(found.Matches))
	for _, match := range found.Matches {
		// The session already stopped at its cap. Do not keep a later name.
		if match.Name == "" || match.Position < 1 || match.Position > scienceObjectFindLimit || loaded[match.Position] {
			continue
		}
		items = append(items, match)
	}
	if len(items) == 0 {
		v.dirty = true
		return true
	}
	v.foundItems = items
	extra := make([]scienceObjectRow, len(items))
	for i := range items {
		path := append(slices.Clip(parent.path), items[i].Position)
		extra[i] = v.newRow(parent.root, path, &v.foundItems[i])
		extra[i].found = true
		extra[i].environment = parent.environment
	}
	v.rows = slices.Insert(v.rows, end, extra...)
	v.dirty = true
	return true
}

func (a *App) receiveScienceObjectFind(p *project, req datasession.Request, reply datasession.Response) {
	if p == nil || p != a.project || p.science.active() != &integrations.R {
		return
	}
	v := &p.science.panels.objects
	if !v.acceptObjectFind(req, reply) {
		return
	}
	if reply.OK || reply.Error == "" {
		return
	}
	a.operationFailed("science_object_find", errors.New(reply.Error))
	a.notifyError(reply.Error)
}
