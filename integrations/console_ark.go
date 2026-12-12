package integrations

import (
	"slices"
	"strings"
)

// AppendArk accepts only plain R identifiers, calls and parameter names.
// Reconstruct a local edit instead of interpreting a server snippet. The
// console has no facility for commands, tab stops or other document edits.
func (edits *ConsoleSuggestions) AppendArk(code string, caret int, label, insert string, function bool) bool {
	if len(edits.Items) >= consoleMaxSuggestions || edits.Start < 0 || edits.Start > caret ||
		caret > edits.End || edits.End > len(code) || !validConsoleName(label) || len(insert) > consoleMaxName+8 {
		return false
	}
	name := strings.TrimSuffix(label, " =")
	prefix := code[edits.Start:caret]
	if !validConsoleName(name) || rConsoleName(name) != name || len(name) < len(prefix) ||
		!strings.EqualFold(name[:len(prefix)], prefix) {
		return false
	}
	after := strings.TrimLeft(code[edits.End:], " \t")
	item := ConsoleSuggestion{Kind: ConsoleExport, Label: name, Insert: name, Source: "Ark"}
	switch insert {
	case name + " = ", name + " =":
		item.Kind, item.Label = ConsoleArgument, name+" ="
		if !strings.HasPrefix(after, "=") {
			item.Insert += " = "
		}
	case name + "()", name + "($0)", name + "(${0})":
		function = true
	case name, "":
	default:
		return false
	}
	if function && item.Kind != ConsoleArgument {
		item.Kind, item.Label = ConsoleFunction, name+"()"
		if !strings.HasPrefix(after, "(") {
			item.InsideCall = true
			item.Insert += "()"
		}
	}
	if item.Insert == code[edits.Start:edits.End] || slices.ContainsFunc(edits.Items, func(existing ConsoleSuggestion) bool {
		return existing.Insert == item.Insert || strings.TrimSuffix(existing.Label, "()") == item.Label ||
			existing.Label == item.Label || existing.Label == name
	}) {
		return false
	}
	edits.Items = append(edits.Items, item)
	return true
}
