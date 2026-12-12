// Package bridge connects an ACP-launched MCP server to a single trusted
// OpenIDE workspace. The desktop must authorize every call before acting on it.
package bridge

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math"
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// Call has no caller-controlled workspace, runtime, port or file path.
type Call struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

// Only these messages may cross the bridge on failure. Handler errors can
// contain sensitive data, paths and runtime diagnostics.
var (
	ErrInvalid     = errors.New("invalid OpenIDE tool name or arguments")
	ErrDenied      = errors.New("tool request declined in OpenIDE")
	ErrUnavailable = errors.New("OpenIDE workspace unavailable or ambiguous, reopen the chat in the trusted workspace")
	ErrBusy        = errors.New("another OpenIDE tool request is pending")
	ErrFailed      = errors.New("tool failed, check the session in OpenIDE")
	ErrTooLarge    = errors.New("tool result too large, request less data")
	ErrTimeout     = errors.New("OpenIDE tool request timed out")
)

type argument struct {
	name, kind, description string
	min, max                int
	required                bool
}

type definition struct {
	name, description string
	args              []argument
}

var (
	nameArg  = argument{"name", "string", "Exact session object or data set name (up to 512 UTF-8 bytes).", 1, 512, true}
	codeArg  = argument{"code", "string", "Source to execute in the active session (up to 64 KiB of UTF-8).", 1, 64 << 10, true}
	rQuery   = argument{"query", "string", "Case-insensitive literal across all columns (up to 4096 UTF-8 bytes).", 0, 4096, false}
	sasQuery = argument{"query", "string", "Case-insensitive literal across all columns (up to 512 UTF-16 code units, no control characters).", 0, 512, false}
)

func tableArgs(query argument) []argument {
	return []argument{
		nameArg,
		{"offset", "integer", "Zero-based row offset.", 0, math.MaxInt32, false},
		{"limit", "integer", "Maximum rows in this page.", 1, 500, false},
		{"columnOffset", "integer", "Zero-based column offset.", 0, math.MaxInt32, false},
		{"columnLimit", "integer", "Maximum columns in this page.", 1, 100, false},
		query,
		{"sortColumn", "integer", "One-based absolute column index, or zero for no sorting.", 0, math.MaxInt32, false},
		{"descending", "boolean", "Reverse the primary sort. Requires a nonzero sortColumn when true.", 0, 0, false},
		{"sortKeys", "array", "Secondary sorts in priority order. Requires sortColumn. Use a different absolute column for each key.", 1, 3, false},
		{"filters", "array", "All filters and the global query must match. Use absolute column numbers, including columns outside the page.", 1, 8, false},
		{"show", "boolean", "Open this table in the IDE viewer.", 0, 0, false},
	}
}

var definitions = []definition{
	{"session_status", "Inspect the IDE's current R or SAS session.", nil},
	{"r_objects", "List objects in the R session.", nil},
	{"sas_libraries", "List SAS libraries and data sets.", nil},
	{"r_execute", "Run R code in the IDE. Code may change data and files.", []argument{codeArg}},
	{"sas_execute", "Run SAS code in the IDE. Code may change data and files.", []argument{codeArg}},
	{"r_table", "Read a page of an R data frame. Request at most 25,000 cells.", tableArgs(rQuery)},
	{"sas_table", "Read a page of a SAS data set named LIBRARY.MEMBER.", tableArgs(sasQuery)},
	{"r_help", "Look up an R help topic.", []argument{{"query", "string", "R help topic (up to 4096 UTF-8 bytes).", 1, 4096, true}}},
	{"r_packages", "List installed R packages.", nil},
	{"r_plot", "Show an R plot in the IDE and return its metadata.", []argument{{"index", "integer", "One-based plot index. Omit for the current plot.", 1, math.MaxInt32, false}}},
	{"r_widget", "Open an existing R htmlwidget object in the IDE.", []argument{nameArg}},
	{"sas_columns", "Describe the columns of a SAS data set named LIBRARY.MEMBER.", []argument{nameArg}},
	{"session_log", "Read recent IDE session log lines.", []argument{{"lines", "integer", "Maximum lines, default 100.", 1, 1000, false}}},
}

// Tool describes an MCP tool without adding the MCP SDK to the desktop.
type Tool struct {
	Name, Description string
	InputSchema       map[string]any
}

// Tools builds the advertised schemas from the same rules used at both ends.
func Tools() []Tool {
	tools := make([]Tool, 0, len(definitions))
	for _, d := range definitions {
		properties := map[string]any{}
		schema := map[string]any{"type": "object", "additionalProperties": false, "properties": properties}
		var required []string
		for _, a := range d.args {
			p := map[string]any{"type": a.kind, "description": a.description}
			switch a.kind {
			case "string":
				p["minLength"], p["maxLength"] = a.min, a.max
				if a == sasQuery {
					p["pattern"] = `^[^\x00-\x1f\x7f-\x9f]*$`
				}
			case "integer":
				p["minimum"], p["maximum"] = a.min, a.max
			case "array":
				p["minItems"], p["maxItems"], p["items"] = a.min, a.max, tableRuleSchema(a.name)
			}
			properties[a.name] = p
			if a.required {
				required = append(required, a.name)
			}
		}
		if len(required) > 0 {
			schema["required"] = required
		}
		tools = append(tools, Tool{d.name, d.description, schema})
	}
	return tools
}

// Validate rejects unknown, duplicate or mistyped arguments before prompting.
func Validate(call Call) error {
	for _, d := range definitions {
		if d.name == call.Name && len(call.Arguments) <= maxRequest && utf8.Valid(call.Arguments) {
			return d.validate(call.Arguments)
		}
	}
	return ErrInvalid
}

func (a argument) validString(s string) bool {
	if a != sasQuery {
		return len(s) <= a.max && !strings.ContainsRune(s, 0) && (!a.required || strings.TrimSpace(s) != "")
	}
	// Match SAS Session.cs String.Length and Char.IsControl before approval.
	units := 0
	for _, r := range s {
		units += utf16.RuneLen(r)
		if units > a.max || unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func (d definition) validate(raw json.RawMessage) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if first, err := dec.Token(); err != nil || first != json.Delim('{') {
		return ErrInvalid
	}
	remaining := make(map[string]argument, len(d.args))
	for _, a := range d.args {
		remaining[a.name] = a
	}
	limit, columns := int64(100), int64(30)
	var primary int64
	var descending bool
	var secondary []int64
	for dec.More() {
		key, err := dec.Token()
		name, ok := key.(string)
		if !ok || err != nil {
			return ErrInvalid
		}
		a, ok := remaining[name]
		if !ok {
			return ErrInvalid
		}
		delete(remaining, name)
		token, err := dec.Token()
		if err != nil {
			return ErrInvalid
		}
		switch a.kind {
		case "string":
			s, ok := token.(string)
			if !ok || !a.validString(s) {
				return ErrInvalid
			}
		case "integer":
			number, ok := token.(json.Number)
			if !ok {
				return ErrInvalid
			}
			n, err := number.Int64()
			if err != nil || n < int64(a.min) || n > int64(a.max) {
				return ErrInvalid
			}
			switch name {
			case "limit":
				limit = n
			case "columnLimit":
				columns = n
			case "sortColumn":
				primary = n
			}
		case "boolean":
			flag, ok := token.(bool)
			if !ok {
				return ErrInvalid
			}
			if name == "descending" {
				descending = flag
			}
		case "array":
			if token != json.Delim('[') || !a.tableRules(dec, &secondary) {
				return ErrInvalid
			}
		default:
			return ErrInvalid
		}
	}
	if last, err := dec.Token(); err != nil || last != json.Delim('}') {
		return ErrInvalid
	}
	if _, err := dec.Token(); err != io.EOF {
		return ErrInvalid
	}
	for _, a := range remaining {
		if a.required {
			return ErrInvalid
		}
	}
	if primary == 0 && (descending || len(secondary) > 0) || slices.Contains(secondary, primary) {
		return ErrInvalid
	}
	if d.name == "r_table" && limit*columns > 25000 {
		return ErrInvalid
	}
	return nil
}
