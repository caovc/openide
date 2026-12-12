package workbench

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
	"github.com/caovc/openide/integrations/bridge"
)

const agentTableQuery = `{"name":"pets","query":"mInT","offset":1,"limit":2,"columnLimit":1,"sortColumn":2,
	"sortKeys":[{"column":3,"descending":true},{"column":1,"descending":true}],
	"filters":[{"column":2,"op":"in","values":["A","B"]},{"column":3,"op":"between","value":"2","upper":"4"}]}`

const agentTableFixture = `pets <- data.frame(id=1:9, group=c("A","A","A","B","B","C","A","B",NA), score=c(2,3,3,4,1,3,7,2,3), tag=c("Mint","mint","MINT","Mint","mint","mint","mint","other","mint"))`

func TestScienceAgentTableReview(t *testing.T) {
	values := make([]string, 100)
	for i := 1; i < len(values); i++ {
		values[i] = strconv.Itoa(i) + strings.Repeat("界", 500)
	}
	r := datasession.Request{
		Name: "WORK.PETS", Query: "cat", Offset: 3, ColumnOffset: 2, SortColumn: 4, Descending: true,
		SortKeys: []datasession.SortKey{{Column: 1}, {Column: 2, Descending: true}},
		Filters: []datasession.Filter{
			{Column: 6, Op: "in", Values: values}, {Column: 4, Op: "between", Value: "1", Upper: "9"}, {Column: 2, Op: "eq", Value: ""}, {Column: 3, Op: "missing"},
		},
	}
	details, err := prepareScienceAgentTable(&r, true)
	if err != nil || r.Op != "table" || r.Silent || r.ColumnLimit != 30 || r.Limit != 100 {
		t.Fatalf("table defaults: %v", err)
	}
	if !strings.Contains(details, `"value": ""`) || !strings.Contains(details, `"descending": false`) ||
		!strings.Contains(details, values[99]) || strings.Index(details, `"name"`) > strings.Index(details, `"filters"`) {
		t.Fatal("review lost empty cells, ascending keys, table identity or the end of a long list")
	}
	var reviewed struct {
		datasession.Request
		Show bool
	}
	if err := json.Unmarshal([]byte(details), &reviewed); err != nil {
		t.Fatal(err)
	}
	reviewed.Op, reviewed.Silent = "table", !reviewed.Show
	if !reflect.DeepEqual(reviewed.Request, r) {
		t.Fatal("displayed filters differ from the interpreter request")
	}
	if err := bridge.Validate(bridge.Call{Name: "sas_table", Arguments: json.RawMessage(details)}); err != nil {
		t.Fatalf("review is not a valid table request: %v", err)
	}
}

func TestScienceAgentPageScope(t *testing.T) {
	req := datasession.Request{Op: "table", Name: "df", Offset: 2, ColumnOffset: 1, Limit: 1, ColumnLimit: 1}
	total := 50
	page := datasession.Table{Name: "df", Offset: 2, ColumnOffset: 1, Total: 4, TotalColumns: 3, SourceTotal: &total,
		Rows: [][]*string{{nil}}, Columns: []datasession.Column{{Name: "age"}}, RowNames: []string{"row3"}}
	if !validScienceAgentPage(req, &page) || validScienceAgentPage(req, nil) {
		t.Fatal("authorized page was not recognized")
	}
	if result := scienceAgentPageResult(&page); result.SourceTotal != nil || result.Total != 4 || page.SourceTotal == nil {
		t.Fatal("page projection shared source totals or modified the viewer")
	}
	for _, change := range []func(*datasession.Table){
		func(p *datasession.Table) { p.Name = "other" },
		func(p *datasession.Table) { p.Stale = true },
		func(p *datasession.Table) { p.PreviewID = "1" },
		func(p *datasession.Table) { p.RejectedColumns = []int{2} },
		func(p *datasession.Table) { p.Offset = 0 },
		func(p *datasession.Table) { p.ColumnOffset = 0 },
		func(p *datasession.Table) { p.Rows = append(p.Rows, []*string{nil}); p.RowNames = nil },
		func(p *datasession.Table) { p.Columns = append(p.Columns, datasession.Column{}) },
		func(p *datasession.Table) { p.RowNames = []string{"extra", "row3"} },
		func(p *datasession.Table) {
			p.CellDetails = []datasession.CellDetail{{Column: 2, Row: 1, Text: "unrequested"}}
		},
	} {
		bad := page
		change(&bad)
		if validScienceAgentPage(req, &bad) {
			t.Fatalf("unapproved page accepted: %+v", bad)
		}
	}
	req.Offset = 8
	page.Offset, page.Rows, page.RowNames = page.Total, nil, nil
	if !validScienceAgentPage(req, &page) {
		t.Fatal("empty trailing page should clamp to total")
	}
}

func TestScienceAgentTableLegacyBridge(t *testing.T) {
	for _, name := range []string{"r_table", "sas_table"} {
		tool := scienceAgentTool{tool: name, request: datasession.Request{Op: "table", Name: "df", Filters: []datasession.Filter{{Column: 1, Op: "present"}}, Limit: 10, ColumnLimit: 1}}
		page := &datasession.Table{Name: "df", Total: 1, TotalColumns: 1, Rows: [][]*string{{new("outside")}}, Columns: []datasession.Column{{Name: "group"}}}
		for _, reply := range []datasession.Response{{OK: true, Table: page}, {Error: "outside"}} {
			result := tool.result(reply).(map[string]any)
			if len(result) != 1 || result["ok"] != false {
				t.Fatalf("legacy or failed read leaked data: %+v", result)
			}
		}
		page.QueryVersion = 1
		if !validScienceAgentPage(tool.request, page) || scienceAgentPageResult(page).QueryVersion != 0 {
			t.Fatalf("%s did not accept and project a supported page", name)
		}
	}
}

func TestScienceAgentTableAuthorization(t *testing.T) {
	h, target := scienceAgentWindow(t)
	p := h.app.project
	for _, tc := range []struct {
		name     string
		provider *integrations.Provider
	}{{"r_table", &integrations.R}, {"sas_table", &integrations.SAS}} {
		raw := strings.Replace(agentTableQuery, "pets", "WORK.PETS", 1)
		tool, err := parseScienceAgentTool(bridge.Call{Name: tc.name, Arguments: json.RawMessage(raw)})
		if err != nil || tool.provider != tc.provider || tool.request.Op != "table" || !tool.request.Silent || tool.request.Query != "mInT" ||
			len(tool.request.SortKeys) != 2 || tool.request.SortKeys[1].Column != 1 || !tool.request.SortKeys[1].Descending ||
			len(tool.request.Filters) != 2 || !reflect.DeepEqual(tool.request.Filters[0].Values, []string{"A", "B"}) || tool.request.Filters[1].Upper != "4" {
			t.Fatalf("%s dropped a condition: %v %+v", tc.name, err, tool.request)
		}
		if tc.provider == &integrations.SAS {
			continue
		} // A Windows-only runtime is not required for parsing.
		result := invokeScienceTool(t.Context(), target, tc.name, raw)
		prompt := scienceToolPrompt(h)
		if !prompt.mono || !strings.HasSuffix(prompt.text, tool.details) || !strings.Contains(prompt.text, h.shared("desktop.scienceAgent.tableScope")) || h.focusedName() != "Deny" {
			t.Fatal("the consent dialog omitted part of the table request or allowed it by default")
		}
		h.clickNamed("Deny")
		if answer := awaitValueWithin(t, h, 8*time.Second, result, "table denial"); !errors.Is(answer.err, bridge.ErrDenied) || p.science.client != nil || p.scienceTableOpen() {
			t.Fatal("denial opened a table or started an interpreter")
		}
	}
	// Even when display was requested, fallback data must not reach the editor.
	req := datasession.Request{Op: "table", AgentCall: "test", Name: "pets", Limit: 10, ColumnLimit: 2}
	reply := datasession.Response{OK: true, Table: &datasession.Table{Name: "pets", RejectedColumns: []int{2}}}
	h.app.receiveScience(p, req, reply, nil)
	if p.scienceTableOpen() || p.science.tables.recent != nil {
		t.Fatal("unfiltered fallback reached the editor")
	}
}

func TestScienceAgentTableRTransport(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 runs an actual local R session")
	}
	h, target := scienceAgentWindow(t)
	p := h.app.project
	code, err := json.Marshal(map[string]string{"code": agentTableFixture})
	if err != nil {
		t.Fatal(err)
	}
	allowScienceTool(t, h, target, "r_execute", string(code))
	for _, show := range []bool{false, true} {
		args := strings.TrimSuffix(agentTableQuery, "}") + `,"show":` + strconv.FormatBool(show) + "}"
		raw := allowScienceTool(t, h, target, "r_table", args)
		var result struct {
			OK, Shown bool
			Table     *datasession.Table
		}
		if err := json.Unmarshal(raw, &result); err != nil {
			t.Fatal(err)
		}
		page := result.Table
		// The full order is 3, 2, 1, 4. Search, sorting and filtering use
		// columns outside the one-column page. Only IDs 2 and 1 are shared.
		if !result.OK || result.Shown != show || page == nil || page.Total != 4 || page.SourceTotal != nil ||
			len(page.Rows) != 2 || len(page.Columns) != 1 || page.Rows[0][0] == nil || page.Rows[1][0] == nil ||
			*page.Rows[0][0] != "2" || *page.Rows[1][0] != "1" || p.scienceTableOpen() != show {
			t.Fatalf("wrong filtered page or visibility: %s", raw)
		}
	}
	tab := p.science.tables.recent
	if tab == nil || tab.request.AgentCall != "" || len(tab.request.Filters) != 2 || len(tab.request.SortKeys) != 2 ||
		tab.request.Query != "mInT" || tab.page.SourceTotal == nil || *tab.page.SourceTotal != 9 {
		t.Fatal("editor lost the approved rules or the agent projection changed the viewer")
	}
	bad := strings.Replace(agentTableQuery, `"column":2`, `"column":99`, 1)
	raw := allowScienceTool(t, h, target, "r_table", bad)
	var rejected struct {
		OK    bool
		Table *datasession.Table
	}
	if err := json.Unmarshal(raw, &rejected); err != nil || rejected.OK || rejected.Table != nil {
		t.Fatalf("invalid filter produced a fallback page: %s", raw)
	}
}
