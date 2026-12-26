package rcode

import "strings"

// R also accepts quoted function names. Reject explicit attempts to enter
// another browser, even inside an immediately invoked closure. An ordinary
// reference or a method such as logger$debug is not a debugger command.
func nestedPauseCallee(token, rawEnd, rest string, member, inClosure bool) bool {
	switch token {
	case "`", "'", "\"":
		rawEnd = token
	}
	if rawEnd != "" {
		var ok bool
		token, _, ok = strings.Cut(rest, rawEnd)
		if !ok {
			return false
		}
	}
	switch token {
	case "browser", "debug", "debugonce":
		return !member
	case "if", "for", "while", "repeat", "{":
		// Unquoted control structures are handled by the block scanner.
		return rawEnd != "" && !inClosure
	}
	return false
}

// PausedExpression prepares a single DAP evaluation for Ark. In a paused
// environment R's control primitives can enter the browser recursively,
// leaving evaluate and even subsequent Continue requests unanswered.
// A standalone block executes its statements in the same environment.
// Keep them together in one request, preserving comments and newlines.
// Refuse other exposed blocks instead of rewriting their scope or value.
func PausedExpression(source string) (string, bool) {
	var scanner Scanner
	offset, begin, end := 0, -1, -1
	var seen, body, unsafe, functionBody, nestedPause, member bool
	var closureDepth int
	visit := func(at int, token string) {
		if unsafe {
			return
		}
		if end >= 0 || nestedPause && token == "(" {
			unsafe = true
			return
		}
		// Parentheses can group a callee, as in (base::browser)().
		if token != ")" {
			nestedPause = nestedPauseCallee(token, scanner.rawEnd, source[offset+at+len(token):], member, closureDepth > 0)
		}
		member = token == "$" || token == "@"
		if closureDepth > 0 {
			// An R function body is evaluated in its own call frame.
			if token == "}" && len(scanner.stack) < closureDepth {
				closureDepth = 0
			}
			return
		}
		if token == "{" {
			switch {
			case functionBody:
				closureDepth = len(scanner.stack)
			case !seen:
				begin = offset + at + 1
			default:
				unsafe = true
			}
		} else if token == "}" && begin >= 0 {
			end = offset + at
		} else {
			switch token {
			case "if", "for", "while", "repeat":
				unsafe = true
			}
			if begin >= 0 {
				body = true
			}
		}
		// A closing header sets pending only for a function or a control
		// header. The control keywords above already caused rejection.
		functionBody = token == ")" && scanner.pending
		seen = true
	}
	for line := range strings.SplitSeq(source, "\n") {
		scanner.walk(line, false, nil, visit)
		if unsafe {
			return "", false
		}
		if scanner.StatementStart() {
			nestedPause = false
		}
		offset += len(line) + 1
	}
	if begin < 0 {
		return source, true
	}
	if end < begin || scanner.Invalid() || scanner.Incomplete() {
		return "", false
	}
	if !body {
		return "NULL", true
	}
	inner := strings.Trim(source[begin:end], " \t\r\n\f")
	// Stripping a block must never turn R source into an Ark command.
	if strings.HasPrefix(inner, "/") {
		return "", false
	}
	return inner, true
}
