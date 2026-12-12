package bridge

import (
	"encoding/json"
	"math"
	"slices"
	"strings"
	"unicode"
)

// An operator selects one exact set of operands. Both the MCP schema and
// the wire validator use this list. Extra operands must never be ignored.
var filterForms = []struct {
	ops, operands []string
	allowEmpty    bool
}{
	{[]string{"missing", "present"}, nil, false},
	{[]string{"eq", "ne"}, []string{"value"}, true},
	{[]string{"contains", "not_contains", "starts", "ends", "gt", "ge", "lt", "le"}, []string{"value"}, false},
	{[]string{"between"}, []string{"value", "upper"}, false},
	{[]string{"in", "not_in"}, []string{"values"}, true},
}

const maxFilterValues = 100

func tableRuleSchema(name string) map[string]any {
	props := map[string]any{
		"column": map[string]any{"type": "integer", "minimum": 1, "maximum": math.MaxInt32, "description": "One-based index in the full table."},
	}
	rule := map[string]any{"type": "object", "additionalProperties": false, "properties": props}
	if name == "sortKeys" {
		props["descending"] = map[string]any{"type": "boolean", "default": false}
		rule["required"] = []string{"column"}
		return rule
	}
	rule["required"] = []string{"column", "op"}
	var ops []string
	var forms []any
	for _, form := range filterForms {
		ops = append(ops, form.ops...)
		properties := map[string]any{"op": map[string]any{"enum": slices.Clone(form.ops)}}
		shape := map[string]any{"properties": properties, "maxProperties": 2 + len(form.operands)}
		if len(form.operands) > 0 {
			shape["required"] = slices.Clone(form.operands)
		}
		if !form.allowEmpty && slices.Contains(form.operands, "value") {
			properties["value"] = map[string]any{"minLength": 1}
		}
		forms = append(forms, shape)
	}
	rule["oneOf"] = forms
	props["op"] = map[string]any{"type": "string", "enum": ops, "description": "missing/present take no operand. in/not_in take values. between includes both value and upper. Other comparisons take value."}
	text := func(min int) map[string]any {
		return map[string]any{"type": "string", "minLength": min, "maxLength": sasQuery.max, "pattern": `^[^\x00-\x1f\x7f-\x9f]*$`,
			"description": "Literal, at most 512 UTF-16 code units. No control or bidirectional formatting characters."}
	}
	props["value"], props["upper"] = text(0), text(1)
	props["values"] = map[string]any{"type": "array", "minItems": 1, "maxItems": maxFilterValues, "uniqueItems": true, "items": text(0)}
	return rule
}

// Read tokens rather than decoding directly into structs. The latter accept
// duplicate keys and case-insensitive field names, including in nested rules.
func (a argument) tableRules(dec *json.Decoder, secondary *[]int64) bool {
	n := 0
	for dec.More() {
		n++
		if n > a.max {
			return false
		}
		column, ok := tableRule(dec, a.name == "sortKeys")
		if !ok {
			return false
		}
		if a.name == "sortKeys" {
			if slices.Contains(*secondary, column) {
				return false
			}
			*secondary = append(*secondary, column)
		}
	}
	end, err := dec.Token()
	return err == nil && end == json.Delim(']') && n >= a.min
}

func tableRule(dec *json.Decoder, sort bool) (int64, bool) {
	if open, err := dec.Token(); err != nil || open != json.Delim('{') {
		return 0, false
	}
	fields := make(map[string]json.Token, 4)
	for dec.More() {
		key, err := dec.Token()
		name, ok := key.(string)
		if err != nil || !ok || fields[name] != nil || len(fields) >= 4 {
			return 0, false
		}
		value, err := dec.Token()
		if err != nil || value == nil {
			return 0, false
		}
		switch name {
		case "column":
		case "descending":
			if _, ok := value.(bool); !ok || !sort {
				return 0, false
			}
		case "op", "value", "upper":
			s, ok := value.(string)
			if sort || !ok || !validFilterText(s) {
				return 0, false
			}
		case "values":
			if sort || value != json.Delim('[') || !filterValues(dec) {
				return 0, false
			}
		default:
			return 0, false
		}
		fields[name] = value
	}
	end, err := dec.Token()
	if err != nil || end != json.Delim('}') {
		return 0, false
	}
	number, ok := fields["column"].(json.Number)
	if !ok {
		return 0, false
	}
	column, err := number.Int64()
	if err != nil || column < 1 || column > math.MaxInt32 {
		return 0, false
	}
	if sort {
		return column, true
	}
	op, _ := fields["op"].(string)
	for _, form := range filterForms {
		if len(fields) != 2+len(form.operands) || !slices.Contains(form.ops, op) {
			continue
		}
		for _, name := range form.operands {
			if fields[name] == nil || !form.allowEmpty && fields[name] == "" {
				return 0, false
			}
		}
		return column, true
	}
	return 0, false
}

// Both sessions count UTF-16 code units in filter operands, including R.
// The separate free-text R query retains its larger UTF-8 byte limit.
func validFilterText(value string) bool {
	return sasQuery.validString(value) && strings.IndexFunc(value, func(r rune) bool { return unicode.Is(unicode.Bidi_Control, r) }) < 0
}

func filterValues(dec *json.Decoder) bool {
	seen := make(map[string]bool)
	for dec.More() {
		item, err := dec.Token()
		value, ok := item.(string)
		if err != nil || !ok || len(seen) >= maxFilterValues || seen[value] || !validFilterText(value) {
			return false
		}
		seen[value] = true
	}
	end, err := dec.Token()
	return err == nil && end == json.Delim(']') && len(seen) > 0
}
