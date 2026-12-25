package integrations

import (
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/caovc/openide/integrations/rcode"
)

// ConsoleArkCandidate is one completion item already returned by the language
// server. AppendArkCandidate keeps that text; it does not invent names.
type ConsoleArkCandidate struct {
	Label, Insert, Detail, Documentation string
	Function, Package, Column            bool
}

// ConsoleArkRange is the identifier the console replaces. It stays on the
// name after ":::", "::", "$", "@" or "[[", where the local snapshot has no items.
// The characters themselves are not a completion list.
func ConsoleArkRange(code string, caret int) (start, end int, ok bool) {
	if len(code) > consoleMaxDraft || caret < 0 || caret > len(code) ||
		(caret < len(code) && !utf8.RuneStart(code[caret])) {
		return 0, 0, false
	}
	start, end = caret, caret
	for start > 0 {
		r, n := utf8.DecodeLastRuneInString(code[:start])
		if !rConsoleRune(r) {
			break
		}
		start -= n
	}
	for end < len(code) {
		r, n := utf8.DecodeRuneInString(code[end:])
		if !rConsoleRune(r) {
			break
		}
		end += n
	}
	return start, end, true
}

// AppendArk accepts a plain identifier, call or parameter name. Prefer
// AppendArkCandidate when the server also sent notes or a qualified name.
func (edits *ConsoleSuggestions) AppendArk(code string, caret int, label, insert string, function bool) bool {
	return edits.AppendArkCandidate(code, caret, ConsoleArkCandidate{Label: label, Insert: insert, Function: function})
}

// AppendArkCandidate keeps an Ark insertion that is an ordinary identifier, a
// package name, pkg::name, pkg:::name, a quoted name, "name = ", or a member
// name after "$", "@" or "[[". It does not consult the global snapshot, so a
// debug-frame local or a current-namespace binding survives in those forms.
// A second statement is rejected. Detail and Documentation are copied from the
// item and are not inferred.
func (edits *ConsoleSuggestions) AppendArkCandidate(code string, caret int, in ConsoleArkCandidate) bool {
	return edits.ArkAppender(code, caret)(in)
}

// ArkAppender returns a collector for one completion response. Determine the
// operator once per draft, even when Ark returns thousands of candidates.
func (edits *ConsoleSuggestions) ArkAppender(code string, caret int) func(ConsoleArkCandidate) bool {
	start := edits.Start
	op := consoleArkAccess(code, start)
	return func(in ConsoleArkCandidate) bool {
		if edits.Start != start {
			return false
		}
		return edits.appendArk(code, caret, op, in)
	}
}

func (edits *ConsoleSuggestions) appendArk(code string, caret int, op string, in ConsoleArkCandidate) bool {
	if len(edits.Items) >= consoleMaxSuggestions || edits.Start < 0 || edits.Start > caret ||
		caret > edits.End || edits.End > len(code) {
		return false
	}
	// Keep real function calls after $ and computed indices such as
	// x[[which(...)]] on their ordinary completion paths.
	if op == "@" || op == "$" && !in.Function ||
		op == "[[" && !in.Function && (in.Column || in.Insert != "" && in.Insert != in.Label) {
		return edits.appendArkMember(code, caret, in, op)
	}
	if edits.appendPlainArk(code, caret, in) {
		return true
	}
	return edits.appendRelaxedArk(code, caret, in)
}

// Ark returns member names as labels. Its quoted insertions can leave
// literal backslashes untouched, changing the name R reads (for example a
// backslash followed by t becomes a tab). Check the returned spelling and
// quote the original label once, using R syntax for the actual operator.
func (edits *ConsoleSuggestions) appendArkMember(code string, caret int, in ConsoleArkCandidate, op string) bool {
	name := in.Label
	if !validConsoleName(name) || !hasFoldPrefix(name, code[edits.Start:caret]) {
		return false
	}
	kind := ConsoleColumn
	var text, arkQuoted string
	switch op {
	case "[[":
		// Ark can return both "key" (a literal field) and `key` (a
		// variable to evaluate as an index) at the same position.
		if in.Column || !strings.HasPrefix(in.Insert, "`") {
			text = strconv.Quote(name)
			arkQuoted = "\"" + name + "\""
			break
		}
		kind = ConsoleExport
		fallthrough
	case "@", "$":
		if op == "@" {
			kind = ConsoleSlot
		}
		text = rConsoleName(name)
		arkQuoted = "`" + strings.ReplaceAll(name, "`", "\\`") + "`"
	default:
		return false
	}
	if in.Insert != "" && in.Insert != name && in.Insert != text && in.Insert != arkQuoted {
		return false
	}
	from, to := edits.Start, edits.End
	if from > 0 {
		switch quote := code[from-1]; quote {
		case '`', '"', '\'':
			from--
			if to < len(code) && code[to] == quote {
				to++
			}
		}
	}
	item := ConsoleSuggestion{Kind: kind, Source: "Ark", Label: text, Insert: text}
	item.noteArk(in)
	// A variable and a quoted field may have the same source label but
	// evaluate to different subscripts. Deduplicate the inserted spelling.
	return edits.keepArk(code, from, to, text, item)
}

func (edits *ConsoleSuggestions) appendPlainArk(code string, caret int, in ConsoleArkCandidate) bool {
	label, insert := in.Label, in.Insert
	if !validConsoleName(label) || len(insert) > consoleMaxName+8 {
		return false
	}
	name := strings.TrimSuffix(label, " =")
	prefix := code[edits.Start:caret]
	function := in.Function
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
	item.noteArk(in)
	item.contextArk(in)
	return edits.keepArk(code, edits.Start, edits.End, name, item)
}

func (edits *ConsoleSuggestions) appendRelaxedArk(code string, caret int, in ConsoleArkCandidate) bool {
	text := in.Insert
	if text == "" {
		text = in.Label
	}
	if text == "" || len(text) > consoleMaxName*2+16 || !utf8.ValidString(text) ||
		strings.IndexFunc(text, unicode.IsControl) >= 0 || consoleArkAnotherStatement(text) {
		return false
	}
	call := false
	switch {
	case strings.HasSuffix(text, "($0)"):
		text, call = strings.TrimSuffix(text, "($0)"), true
	case strings.HasSuffix(text, "(${0})"):
		text, call = strings.TrimSuffix(text, "(${0})"), true
	case strings.HasSuffix(text, "()"):
		text, call = strings.TrimSuffix(text, "()"), true
	}
	if strings.ContainsAny(text, "()") {
		return false
	}
	prefix := code[edits.Start:caret]
	from, to := edits.Start, edits.End
	item := ConsoleSuggestion{Source: "Ark"}
	if body, ok := consoleArkQuoted(text); ok && quotedBodyOK(body) {
		if from > 0 && code[from-1] == text[0] {
			from--
		}
		if to < len(code) && code[to] == text[0] {
			to++
		}
		typed := code[edits.Start:caret]
		if !hasFoldPrefix(body, typed) && !hasFoldPrefix(text, code[from:caret]) {
			return false
		}
		item.Kind, item.Label, item.Insert = ConsoleExport, text, text
	} else if strings.Contains(text, "::") {
		span, end, ok := edits.qualifiedSpan(code, caret, text)
		if !ok {
			return false
		}
		from, to = span, end
		item.Kind, item.Label, item.Insert = ConsoleExport, text, text
		if call {
			item.Kind, item.Label = ConsoleFunction, text+"()"
			after := strings.TrimLeft(code[edits.End:], " \t")
			if strings.HasPrefix(after, "(") {
				item.Insert = text
			} else {
				item.Insert, item.InsideCall = text+"()", true
			}
		}
	} else if strings.HasSuffix(text, " = ") || strings.HasSuffix(text, " =") {
		name := strings.TrimSuffix(text, " = ")
		name = strings.TrimSuffix(name, " =")
		if !consoleArkIdent(name) {
			return false
		}
		body := name
		if quoted, ok := consoleArkQuoted(name); ok {
			body = quoted
		}
		if !hasFoldPrefix(body, prefix) && !hasFoldPrefix(name, prefix) {
			return false
		}
		item.Kind, item.Label, item.Insert = ConsoleArgument, name+" =", name
		if !strings.HasPrefix(strings.TrimLeft(code[edits.End:], " \t"), "=") {
			item.Insert += " = "
		}
		text = name
	} else if consoleArkIdent(text) {
		if !hasFoldPrefix(text, prefix) {
			return false
		}
		item.Kind, item.Label, item.Insert = ConsoleExport, text, text
		if in.Function {
			item.Kind, item.Label = ConsoleFunction, text+"()"
			after := strings.TrimLeft(code[edits.End:], " \t")
			if strings.HasPrefix(after, "(") {
				item.Insert = text
			} else {
				item.Insert, item.InsideCall = text+"()", true
			}
		}
	} else {
		return false
	}
	item.noteArk(in)
	item.contextArk(in)
	return edits.keepArk(code, from, to, text, item)
}

func (edits *ConsoleSuggestions) qualifiedSpan(code string, caret int, text string) (from, to int, ok bool) {
	pkg, name, sep, ok := splitQualified(text)
	if !ok {
		return 0, 0, false
	}
	from, to = edits.Start, edits.End
	if caret < from || caret > to || to > len(code) {
		return 0, 0, false
	}
	head := pkg + sep
	body := name
	if quoted, quotedOK := consoleArkQuoted(name); quotedOK {
		body = quoted
	}
	// A qualifier already on the line belongs to this insertion. An empty
	// name after ":::" still matches, so the replacement does not repeat it.
	if from >= len(head) && strings.EqualFold(code[from-len(head):from], head) && hasFoldPrefix(body, code[from:caret]) {
		return from - len(head), to, true
	}
	if hasFoldPrefix(text, code[from:caret]) {
		return from, to, true
	}
	return 0, 0, false
}

func (item *ConsoleSuggestion) noteArk(in ConsoleArkCandidate) {
	item.Detail = consoleArkNote(in.Detail)
	item.Documentation = consoleArkNote(in.Documentation)
}

func (item *ConsoleSuggestion) contextArk(in ConsoleArkCandidate) {
	if item.Kind != ConsoleExport {
		return
	}
	switch {
	case in.Column:
		item.Kind = ConsoleColumn
	case in.Package:
		item.Kind = ConsolePackageName
	}
}

func (edits *ConsoleSuggestions) keepArk(code string, from, to int, name string, item ConsoleSuggestion) bool {
	if item.Insert == "" || from < 0 || to < from || to > len(code) {
		return false
	}
	if item.Insert == code[from:to] || slices.ContainsFunc(edits.Items, func(existing ConsoleSuggestion) bool {
		return existing.Insert == item.Insert || strings.TrimSuffix(existing.Label, "()") == item.Label ||
			existing.Label == item.Label || existing.Label == name
	}) {
		return false
	}
	if from != edits.Start || to != edits.End {
		item.ReplaceSpan = true
		item.ReplaceFrom, item.ReplaceTo = from, to
	}
	edits.Items = append(edits.Items, item)
	return true
}

func consoleArkNote(s string) string {
	if s == "" || !utf8.ValidString(s) || strings.ContainsRune(s, 0) {
		return ""
	}
	const max = 4096
	if len(s) <= max {
		return s
	}
	s = s[:max]
	for s != "" && !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s
}

func consoleArkAnotherStatement(text string) bool {
	var quote rune
	for _, r := range text {
		if quote != 0 {
			if r == quote {
				quote = 0
			}
			continue
		}
		switch r {
		case '"', '\'', '`':
			quote = r
		case ';':
			return true
		}
	}
	return false
}

// Ark can mark an S4 slot as a variable. Use the actual access
// operator so unrelated globals with the same name never supply a preview.
func consoleArkAccess(code string, start int) string {
	op, _, _ := consoleArkOperator(code, start)
	return op
}

// ConsoleArkCompletionDocument closes a gap in Ark's parser when blank or
// comment lines separate a member from $ or @. Only the temporary completion
// document changes. The original draft owns the replacement range. Leave [[
// alone because computed subscripts need the full expression.
func ConsoleArkCompletionDocument(code string, caret int) (string, int) {
	start, _, ok := ConsoleArkRange(code, caret)
	if !ok {
		return code, caret
	}
	op, end, member := consoleArkOperator(code, start)
	if (op != "$" && op != "@") || strings.Count(code[end:member], "\n") < 2 {
		return code, caret
	}
	return code[:end] + code[member:], caret - (member - end)
}

func consoleArkOperator(code string, start int) (op string, end, member int) {
	if start <= 0 || start > len(code) || len(code) > consoleMaxDraft {
		return "", 0, 0
	}
	// Ignore a quote that starts the name we replace, but keep quoted
	// owners intact. In particular a # in a backtick name is not a comment.
	if last := code[start-1]; last == '"' || last == '\'' || last == '`' {
		start--
	}
	var scanner rcode.Scanner
	left := ""
	offset := 0
	for line := range strings.SplitSeq(code[:start], "\n") {
		next := offset + len(line) + 1
		scanner.Scan(line)
		if i := scanner.Comment(); i >= 0 {
			line = line[:i]
		}
		if part := strings.TrimRight(line, " \t\r\f"); part != "" {
			left, end = part, offset+len(part)
		}
		offset = next
	}
	if scanner.InLiteral() || scanner.Comment() >= 0 {
		return "", 0, 0
	}
	if strings.HasSuffix(left, "[[") {
		return "[[", end, start
	}
	if len(left) > 0 && (left[len(left)-1] == '@' || left[len(left)-1] == '$') {
		return left[len(left)-1:], end, start
	}
	return "", 0, 0
}

func splitQualified(s string) (pkg, name, sep string, ok bool) {
	sep = "::"
	if strings.Contains(s, ":::") {
		sep = ":::"
	}
	if strings.Count(s, sep) != 1 {
		return "", "", "", false
	}
	pkg, name, ok = strings.Cut(s, sep)
	if !ok || strings.Contains(pkg, ":") || strings.Contains(name, ":") || !consoleArkIdent(pkg) || !consoleArkIdent(name) {
		return "", "", "", false
	}
	return pkg, name, sep, true
}

func consoleArkIdent(s string) bool {
	if body, ok := consoleArkQuoted(s); ok {
		return quotedBodyOK(body)
	}
	return validConsoleName(s) && rConsoleName(s) == s
}

func consoleArkQuoted(s string) (string, bool) {
	if len(s) < 2 {
		return "", false
	}
	q := s[0]
	if (q != '"' && q != '\'' && q != '`') || s[len(s)-1] != q {
		return "", false
	}
	body := s[1 : len(s)-1]
	if strings.ContainsRune(body, rune(q)) {
		return "", false
	}
	return body, true
}

func quotedBodyOK(body string) bool {
	return body != "" && utf8.ValidString(body) && strings.IndexFunc(body, unicode.IsControl) < 0
}

func hasFoldPrefix(text, prefix string) bool {
	return len(text) >= len(prefix) && strings.EqualFold(text[:len(prefix)], prefix)
}
