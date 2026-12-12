package bridge

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestToolsAndValidationAgree(t *testing.T) {
	valid := map[string]string{
		"session_status": "{}", "r_objects": "{}", "sas_libraries": "{}", "r_packages": "{}",
		"r_execute": `{"code":"x <- 1\nprint(x)"}`, "sas_execute": `{"code":"proc print; run;"}`,
		"r_table":   `{"name":"二 月","offset":0,"columnOffset":1,"columnLimit":100,"limit":250,"sortColumn":2,"descending":true,"query":"猫","show":true}`,
		"sas_table": `{"name":"WORK.PETS","limit":500,"columnLimit":100,"sortColumn":0,"show":false}`,
		"r_help":    `{"query":"stats::lm"}`, "r_plot": `{"index":1}`, "r_widget": `{"name":"my widget"}`,
		"sas_columns": `{"name":"WORK.CARS"}`, "session_log": `{"lines":1000}`,
	}
	for _, tool := range Tools() {
		args, ok := valid[tool.Name]
		if !ok || tool.Description == "" || tool.InputSchema["additionalProperties"] != false || tool.InputSchema["type"] != "object" ||
			Validate(Call{tool.Name, json.RawMessage(args)}) != nil {
			t.Fatalf("inconsistent definition for %q", tool.Name)
		}
		delete(valid, tool.Name)
	}
	if len(valid) != 0 {
		t.Fatalf("%d tools missing", len(valid))
	}
	for _, name := range []string{"r_plot", "session_log"} {
		if Validate(Call{name, json.RawMessage(`{}`)}) != nil {
			t.Errorf("%s should accept defaults", name)
		}
	}
}

func TestInvalidArgumentsNeverReachApproval(t *testing.T) {
	for _, tc := range []struct{ name, args string }{
		{"other", "{}"}, {"session_status", "null"}, {"r_objects", `{"root":"/tmp"}`}, {"r_packages", "{}{}"},
		{"r_table", `{"name":"df","limit":3.5}`}, {"r_table", `{"name":"df","limit":251,"columnLimit":100}`},
		{"sas_table", `{"name":"T","offset":-1}`}, {"sas_table", `{"name":"T","show":1}`},
		{"r_table", `{"name":"df","Descending":true}`}, {"r_table", `{"name":"df","show":null}`},
		{"r_table", `{"name":"df","sortColumn":2147483648}`}, {"sas_columns", `{"name":" "}`},
		{"r_execute", `{"code":"allowed","code":"other"}`}, {"r_execute", `{"code":"\u0000"}`},
		{"r_execute", `{"code":"` + strings.Repeat("界", 22000) + `"}`}, {"sas_execute", `{}`},
		{"r_plot", `{"index":0}`}, {"session_log", `{"lines":1001}`}, {"r_help", `{"query":[]}`},
		{"r_widget", `{"name":"item","path":"/tmp/widget.html"}`},
	} {
		if err := Validate(Call{tc.name, json.RawMessage(tc.args)}); err != ErrInvalid {
			t.Errorf("accepted invalid %s arguments %.65s", tc.name, tc.args)
		}
	}
}

func TestTableQueryMatchesRuntimeLimits(t *testing.T) {
	for _, tool := range Tools() {
		if tool.Name != "sas_table" && tool.Name != "r_table" {
			continue
		}
		query := tool.InputSchema["properties"].(map[string]any)["query"].(map[string]any)
		if tool.Name == "sas_table" {
			if query["maxLength"] != 512 || query["pattern"] == nil || !strings.Contains(query["description"].(string), "UTF-16") {
				t.Error("SAS schema does not advertise the runtime query restrictions")
			}
		} else if query["maxLength"] != 4096 || query["pattern"] != nil {
			t.Error("R schema unexpectedly inherited the SAS restrictions")
		}
	}
	for _, tc := range []struct {
		name, query string
		want        error
	}{
		{"sas_table", "", nil},
		{"sas_table", strings.Repeat("猫", 512), nil},
		{"sas_table", strings.Repeat("🐈", 256), nil},
		{"sas_table", strings.Repeat("x", 513), ErrInvalid},
		{"sas_table", strings.Repeat("🐈", 256) + "x", ErrInvalid},
		{"sas_table", "line\nbreak", ErrInvalid},
		{"sas_table", "cat\tname", ErrInvalid},
		{"sas_table", "a\u0085", ErrInvalid},
		{"r_table", strings.Repeat("🐈", 1024), nil},
		{"r_table", strings.Repeat("🐈", 1024) + "x", ErrInvalid},
	} {
		raw, err := json.Marshal(map[string]string{"name": "WORK.T", "query": tc.query})
		if err != nil {
			t.Fatal(err)
		}
		if err := Validate(Call{tc.name, raw}); err != tc.want {
			t.Errorf("%s query (%d bytes) got %v, want %v", tc.name, len(tc.query), err, tc.want)
		}
	}
}
