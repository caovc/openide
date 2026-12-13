package workbench

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
)

// amountRefreshTab is a loaded named page. id, group and 净 额 are columns
// 1, 2 and 3. The saved sort is id, the active filter is 净 额, and group is
// paused. Nothing here contacts a session.
func amountRefreshTab(t *testing.T) (*scienceTableTab, datasession.Request) {
	t.Helper()
	source := 4
	id, group, amount := "4", "A", "10"
	page := &datasession.Table{
		Name: "x", Total: 2, SourceTotal: &source, TotalColumns: 3,
		Columns: []datasession.Column{
			{Name: "id", Type: "integer"},
			{Name: "group", Type: "character"},
			{Name: "净 额", Type: "numeric", Storage: "double"},
		},
		Rows: [][]*string{{&id, &group, &amount}},
	}
	req := datasession.Request{
		Op: "table", Name: "x", Query: "A",
		SortColumn: 1, Descending: true,
		SortKeys: []datasession.SortKey{{Column: 2, Descending: true}},
		Filters:  []datasession.Filter{{Column: 3, Op: "ge", Value: "10"}},
		FilterDraft: []datasession.Filter{
			{Column: 2, Op: "eq", Value: "B", Paused: true},
			{Column: 3, Op: "ge", Value: "10"},
		},
	}
	tab := &scienceTableTab{}
	tab.receivePage(page, req)
	tab.grid.accept(tab.page, tab.request, i18n.English)
	return tab, req
}

func TestScienceTableRemappedColumnsFollowLoadedPage(t *testing.T) {
	t.Run("follow", func(t *testing.T) {
		tab, sent := amountRefreshTab(t)
		const raw = `{"ok":true,"table":{"name":"x","total":2,"sourceTotal":4,"totalColumns":3,"columns":[{"name":"净 额","type":"numeric","storage":"double"}],"rows":[["10"]],"remappedColumns":[{"column":1,"to":2,"name":"id"},{"column":2,"to":3,"name":"group"},{"column":3,"to":1,"name":"净 额"}]}}`
		var reply datasession.Response
		if err := json.Unmarshal([]byte(raw), &reply); err != nil || reply.Table == nil || len(reply.Table.RemappedColumns) != 3 {
			t.Fatalf("loaded page dropped remapped columns: %+v (%v)", reply.Table, err)
		}
		page := reply.Table
		refresh := sent
		refresh.Refresh = true
		tab.receivePage(page, refresh)
		if tab.page != page {
			t.Fatal("following a remap replaced the loaded page")
		}
		tab.grid.accept(tab.page, tab.request, i18n.English)
		g := &tab.grid
		if sent.SortColumn != 1 || sent.Filters[0].Column != 3 || sent.FilterDraft[0].Column != 2 || sent.SortKeys[0].Column != 2 {
			t.Fatal("following a loaded remap rewrote the request that was already sent")
		}
		if g.request.Query != "A" || !g.request.Descending || g.request.SortColumn != 2 ||
			len(g.request.SortKeys) != 1 || g.request.SortKeys[0].Column != 3 || !g.request.SortKeys[0].Descending ||
			len(g.request.Filters) != 1 || g.request.Filters[0].Column != 1 || g.request.Filters[0].Op != "ge" || g.request.Filters[0].Value != "10" ||
			len(g.request.FilterDraft) != 2 || g.request.FilterDraft[0].Column != 3 || !g.request.FilterDraft[0].Paused || g.request.FilterDraft[0].Value != "B" ||
			g.request.FilterDraft[1].Column != 1 || g.rejected != "" || len(g.request.ColumnGuards) != 0 || g.request.Refresh {
			t.Fatalf("saved rules did not follow the loaded ordinals: %+v rejected %q", g.request, g.rejected)
		}
		if g.page.Total != 2 || g.page.SourceTotal == nil || *g.page.SourceTotal != 4 || len(g.page.Rows) != 1 || g.page.Rows[0][0] == nil || *g.page.Rows[0][0] != "10" {
			t.Fatalf("loaded cell changed: total %d source %v rows %v", g.page.Total, g.page.SourceTotal, g.page.Rows)
		}
		if !strings.Contains(g.summary.order, "2  id") || strings.Contains(g.summary.order, "2  group") {
			t.Fatalf("off-screen sort used the column now at the old ordinal: %q", g.summary.order)
		}
		before := g.page
		again := g.refreshRequest()
		if g.page != before || len(g.page.Rows) != 1 || g.page.Rows[0][0] == nil || *g.page.Rows[0][0] != "10" {
			t.Fatal("reading the next refresh request changed the loaded page")
		}
		if !again.Refresh || again.Query != "A" || again.SortColumn != 2 || len(again.Filters) != 1 || again.Filters[0].Column != 1 || len(again.SortKeys) != 1 || again.SortKeys[0].Column != 3 {
			t.Fatalf("next refresh did not keep the followed ordinals: %+v", again)
		}
		guards := map[int]datasession.ColumnGuard{}
		for _, guard := range again.ColumnGuards {
			guards[guard.Column] = guard
		}
		if len(guards) != 3 {
			t.Fatalf("guards %v", again.ColumnGuards)
		}
		id := guards[2]
		if id.Name != "id" || id.Type != "integer" || id.Paused {
			t.Fatalf("off-screen id lost its identity: %+v", id)
		}
		amount := guards[1]
		if amount.Name != "净 额" || amount.Type != "numeric" || amount.Storage != "double" || amount.Paused {
			t.Fatalf("visible amount lost its identity: %+v", amount)
		}
		group := guards[3]
		if group.Name != "group" || group.Type != "character" || group.Paused {
			t.Fatalf("group sort was guarded as a paused column: %+v", group)
		}
	})

	t.Run("rejected", func(t *testing.T) {
		tab, sent := amountRefreshTab(t)
		source := 4
		next := &datasession.Table{
			Name: "x", Total: 4, SourceTotal: &source, TotalColumns: 3,
			Columns: []datasession.Column{
				{Name: "净 额", Type: "numeric", Storage: "double"},
				{Name: "id", Type: "integer"},
				{Name: "group", Type: "character"},
			},
			RejectedColumns: []int{1},
			RemappedColumns: []datasession.RemappedColumn{
				{Column: 1, To: 2, Name: "id"},
				{Column: 3, To: 1, Name: "净 额"},
			},
		}
		refresh := sent
		refresh.Refresh = true
		tab.receivePage(next, refresh)
		tab.grid.accept(tab.page, tab.request, i18n.English)
		g := &tab.grid
		if g.request.Query != "A" || g.request.SortColumn != 0 || len(g.request.Filters) != 0 || len(g.request.SortKeys) != 0 || len(g.request.FilterDraft) != 0 || !strings.Contains(g.rejected, "#1") {
			t.Fatalf("rejected columns still followed a remap: %+v rejected %q", g.request, g.rejected)
		}
		if g.page != next {
			t.Fatal("rejected refresh replaced the loaded page")
		}
	})

	t.Run("no list", func(t *testing.T) {
		tab, sent := amountRefreshTab(t)
		source := 4
		next := &datasession.Table{
			Name: "x", Total: 2, SourceTotal: &source, TotalColumns: 3,
			Columns: []datasession.Column{
				{Name: "净 额", Type: "numeric", Storage: "double"},
				{Name: "id", Type: "integer"},
				{Name: "group", Type: "character"},
			},
		}
		refresh := sent
		refresh.Refresh = true
		tab.receivePage(next, refresh)
		tab.grid.accept(tab.page, tab.request, i18n.English)
		g := &tab.grid
		if g.request.SortColumn != 1 || len(g.request.Filters) != 1 || g.request.Filters[0].Column != 3 || g.request.Query != "A" || g.rejected != "" {
			t.Fatalf("column order was treated as a remap: %+v", g.request)
		}
	})

	t.Run("wrong name", func(t *testing.T) {
		tab, sent := amountRefreshTab(t)
		source := 4
		next := &datasession.Table{
			Name: "x", Total: 2, SourceTotal: &source, TotalColumns: 3,
			Columns:         []datasession.Column{{Name: "净 额", Type: "numeric", Storage: "double"}},
			RemappedColumns: []datasession.RemappedColumn{{Column: 3, To: 1, Name: "id"}},
		}
		refresh := sent
		refresh.Refresh = true
		tab.receivePage(next, refresh)
		tab.grid.accept(tab.page, tab.request, i18n.English)
		g := &tab.grid
		if g.request.SortColumn != 1 || len(g.request.Filters) != 1 || g.request.Filters[0].Column != 3 {
			t.Fatalf("a loaded name mismatch still moved rules: %+v", g.request)
		}
	})
}
