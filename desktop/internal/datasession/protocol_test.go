package datasession

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestColumnValuesProtocol(t *testing.T) {
	req := Request{Op: "columnValues", ValueToken: 47, ValueColumn: 33, ValueSearch: "甲", PreviewID: "9",
		Filters: []Filter{{Column: 3, Op: "in", Values: []string{"", "x,y"}}, {Column: 4, Op: "between", Value: "1", Upper: "2"}}}
	data, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	var wire map[string]any
	if err := json.Unmarshal(data, &wire); err != nil || len(wire) != 6 || wire["valueColumn"] != float64(33) || wire["valueSearch"] != "甲" {
		t.Fatalf("lookup leaked private state or lost its column: %s (%v)", data, err)
	}
	var got Request
	if err := json.Unmarshal(data, &got); err != nil || len(got.Filters) != 2 || got.Filters[1].Upper != "2" || !slices.Equal(got.Filters[0].Values, req.Filters[0].Values) {
		t.Fatalf("filter values failed to round-trip: %s (%v)", data, err)
	}
	var reply Response
	if err := json.Unmarshal([]byte(`{"values":["","甲"],"moreValues":true}`), &reply); err != nil || !reply.MoreValues || !slices.Equal(reply.Values, []string{"", "甲"}) || reply.Table != nil {
		t.Fatalf("value list overwrote a page or lost the empty string: %+v (%v)", reply, err)
	}
}

func TestSessionRoutingStaysInHost(t *testing.T) {
	data, err := json.Marshal(Request{ID: 8, Op: "execute", HTML: true, FlowStep: "step", AgentCall: "token", Silent: true, Complete: true})
	if err != nil {
		t.Fatal(err)
	}
	var wire map[string]any
	if err = json.Unmarshal(data, &wire); err != nil || len(wire) != 3 || wire["html"] != true || wire["op"] != "execute" || wire["id"] != float64(8) {
		t.Fatalf("internal routing state reached a session: %s (%v)", data, err)
	}
}

func TestSessionSASCatalog(t *testing.T) {
	const message = `{"libraries":[{"name":"WORK","engine":"V9","path":"C:/SAS"}],"schema":[{"name":"Height","type":"numeric","format":"5.1","length":8,"label":"Height (in)"}]}`
	var r Response
	if err := json.Unmarshal([]byte(message), &r); err != nil {
		t.Fatal(err)
	}
	if len(r.Libraries) != 1 || r.Libraries[0].Engine != "V9" || len(r.Schema) != 1 || r.Schema[0].Label != "Height (in)" || r.Schema[0].Length != 8 || r.Schema[0].Format != "5.1" {
		t.Fatalf("lost SAS metadata: %+v", r)
	}
}

func TestColumnGuardsProtocol(t *testing.T) {
	req := Request{Op: "table", Name: "x", Refresh: true, SortColumn: 42,
		ColumnGuards: []ColumnGuard{{Column: 42, Name: "日期", Type: "numeric", Format: "DATE9."}}}
	data, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	var wire struct {
		Guards []ColumnGuard `json:"columnGuards"`
	}
	if err := json.Unmarshal(data, &wire); err != nil || !slices.Equal(wire.Guards, req.ColumnGuards) {
		t.Fatalf("refresh lost its original field identity: %s (%v)", data, err)
	}
	var reply Response
	const raw = `{"table":{"columns":[{"name":"V1","type":"integer","ambiguous":true}],"rejectedColumns":[42]}}`
	if err := json.Unmarshal([]byte(raw), &reply); err != nil || reply.Table == nil ||
		!slices.Equal(reply.Table.RejectedColumns, []int{42}) ||
		len(reply.Table.Columns) != 1 || !reply.Table.Columns[0].Ambiguous {
		t.Fatalf("refresh result did not preserve column warnings: %+v (%v)", reply.Table, err)
	}
}

func TestObjectChildPageProtocol(t *testing.T) {
	const name = "数据\n[['x']]"
	data, err := json.Marshal(Request{Op: "children", Name: name, ObjectPath: []int{2, 3}, ObjectKey: 42, Offset: 50, Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	var wire map[string]any
	if err := json.Unmarshal(data, &wire); err != nil || len(wire) != 6 || wire["name"] != name || wire["op"] != "children" {
		t.Fatalf("invalid child request: %s (%v)", data, err)
	}
	var req Request
	if err := json.Unmarshal(data, &req); err != nil || len(req.ObjectPath) != 2 || req.ObjectPath[0] != 2 || req.ObjectPath[1] != 3 || req.ObjectKey != 0 {
		t.Fatalf("lost positional identity: %s (%v)", data, err)
	}
	var response Response
	if err := json.Unmarshal([]byte(`{"children":[{"name":"x","type":"list","childCount":2},{"name":"x","type":"integer","summary":"42"}]}`), &response); err != nil || len(response.Children) != 2 || response.Children[0].ChildCount != 2 || response.Objects != nil {
		t.Fatalf("child page overwrote the root catalog: %+v (%v)", response, err)
	}
}
