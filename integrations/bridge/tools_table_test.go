package bridge

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
)

func TestTableRulesAndSchemas(t *testing.T) {
	const multi = `{"name":"WORK.PETS","query":"cat","sortColumn":3,"sortKeys":[{"column":2,"descending":true},{"column":1},{"column":4,"descending":false}],"filters":[{"column":1,"op":"in","values":["","NA","猫"]},{"column":2,"op":"between","value":"1","upper":"3"},{"column":2,"op":"present"}]}`
	for _, tool := range Tools() {
		if tool.Name != "r_table" && tool.Name != "sas_table" {
			continue
		}
		props := tool.InputSchema["properties"].(map[string]any)
		for name, max := range map[string]int{"sortKeys": 3, "filters": 8} {
			field, ok := props[name].(map[string]any)
			if !ok || field["type"] != "array" || field["maxItems"] != max || field["items"].(map[string]any)["additionalProperties"] != false {
				t.Fatalf("%s missing closed schema for %s", tool.Name, name)
			}
		}
		check := func(args string, want error) {
			t.Helper()
			if err := Validate(Call{tool.Name, json.RawMessage(args)}); err != want {
				t.Errorf("%s %.170s: got %v, want %v", tool.Name, args, err, want)
			}
		}
		check(multi, nil)
		check(`{"name":"WORK.PETS","sortKeys":[{"column":2}],"sortColumn":1}`, nil)
		check(`{"name":"WORK.PETS","sortColumn":0,"descending":false}`, nil)
		for _, args := range []string{
			`"descending":true`, `"sortKeys":[{"column":1}]`, `"sortColumn":0,"sortKeys":[{"column":2}]`,
			`"sortColumn":1,"sortKeys":[{"column":1}]`, `"sortKeys":[{"column":1}],"sortColumn":1`,
			`"sortColumn":1,"sortKeys":[{"column":2},{"column":2}]`,
			`"sortColumn":1,"sortKeys":[{"column":2},{"column":3},{"column":4},{"column":5}]`,
			`"filters":null`, `"filters":{}`, `"filters":[]`, `"sortColumn":1,"sortKeys":[]`,
			`"sortColumn":1,"sortKeys":[{"column":2,"descending":1}]`,
			`"sortColumn":1,"sortKeys":[{"column":2,"op":"present"}]`,
			`"sortColumn":1,"sortKeys":[{"column":2,"column":3}]`,
			`"sortColumn":1,"sortKeys":[{"column":2,"descending":true,"descending":false}]`,
			`"filters":[{"column":1,"op":"missing"}],"filters":[]`,
		} {
			check(`{"name":"WORK.PETS",`+args+`}`, ErrInvalid)
		}
	}
}

func TestFilterShapeLimitsAndOperands(t *testing.T) {
	check := func(filter string, want error) {
		t.Helper()
		for _, name := range []string{"r_table", "sas_table"} {
			raw := `{"name":"WORK.PETS","filters":[` + filter + `]}`
			if err := Validate(Call{name, json.RawMessage(raw)}); err != want {
				t.Errorf("%s %.180s: got %v, want %v", name, filter, err, want)
			}
		}
	}
	for _, op := range []string{"contains", "not_contains", "starts", "ends", "eq", "ne", "lt", "le", "gt", "ge"} {
		check(`{"column":2,"op":"`+op+`","value":"猫"}`, nil)
		check(`{"column":2,"op":"`+op+`"}`, ErrInvalid)
	}
	check(`{"column":2,"op":"eq","value":""}`, nil)
	check(`{"column":2,"op":"ne","value":""}`, nil)
	const missing = `{"column":1,"op":"missing"}`
	check(strings.Repeat(missing+",", 7)+missing, nil)
	check(strings.Repeat(missing+",", 8)+missing, ErrInvalid)
	values := make([]string, 101)
	for i := range values {
		values[i] = strconv.Itoa(i)
	}
	for _, n := range []int{100, 101} {
		raw, _ := json.Marshal(values[:n])
		want := ErrInvalid
		if n == 100 {
			want = nil
		}
		check(`{"column":1,"op":"not_in","values":`+string(raw)+`}`, want)
	}
	max := strings.Repeat("🐈", 256)
	check(`{"column":1,"op":"eq","value":"`+max+`"}`, nil)
	for _, invalid := range []string{
		`null`, `[]`, `1`, `{}`, `{"op":"present"}`, `{"column":"1","op":"missing"}`,
		`{"column":0,"op":"present"}`, `{"column":2147483648,"op":"present"}`, `{"column":1.5,"op":"present"}`,
		`{"column":1,"op":"present","value":""}`, `{"column":1,"op":"present","descending":true}`,
		`{"column":1,"op":"eq","value":"x","value":"y"}`, `{"column":1,"op":"eq","Value":"x"}`,
		`{"column":1,"op":"eq","op":"present"}`, `{"column":1,"op":"eq","value":null}`,
		`{"column":1,"op":"gt","value":2}`, `{"column":1,"op":"contains","value":""}`,
		`{"column":1,"op":"missing","code":"x"}`, `{"column":1,"op":"unknown"}`,
		`{"column":1,"op":"between","value":"1"}`, `{"column":1,"op":"between","value":"1","upper":""}`,
		`{"column":1,"op":"between","value":"1","upper":"\u202e"}`,
		`{"column":1,"op":"between","value":"1","upper":"` + max + `x"}`,
		`{"column":1,"op":"in","values":[]}`, `{"column":1,"op":"in","values":[null]}`,
		`{"column":1,"op":"in","values":["a","a"]}`, `{"column":1,"op":"in","values":["x"],"value":"x"}`,
		`{"column":1,"op":"in","values":["x"],"values":["y"]}`, `{"column":1,"op":"not_in","values":"x"}`,
		`{"column":1,"op":"in","values":["\t"]}`, `{"column":1,"op":"in","values":["\u2066"]}`,
		`{"column":1,"op":"in","values":["` + max + `x"]}`, `{"column":1,"op":"eq","value":"\u0000"}`,
		`{"column":1,"op":"eq","value":"\u202d"}`, `{"column":1,"op":"eq","value":"` + max + `x"}`,
	} {
		check(invalid, ErrInvalid)
	}
}
