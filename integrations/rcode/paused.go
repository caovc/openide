package rcode

import (
	"strconv"
	"strings"
)

// Numeric escapes can spell an ASCII function name in R. Only decode
// enough bytes to test the longest name below. Other escapes (including
// a literal backslash or quote) cannot occur in any of these names.
func pausedQuotedName(text string) string {
	if !strings.Contains(text, "\\") {
		return text
	}
	var name [len("debugonce")]byte
	n := 0
	for text != "" && n < len(name) {
		c := text[0]
		text = text[1:]
		if c == '\\' {
			base, limit, digits := 8, 3, "01234567"
			braced := false
			if text != "" && strings.IndexByte("xuU", text[0]) >= 0 {
				kind := text[0]
				text = text[1:]
				base, limit, digits = 16, 2, "0123456789abcdefABCDEF"
				if kind != 'x' {
					limit = 4
					if kind == 'U' {
						limit = 8
					}
					text, braced = strings.CutPrefix(text, "{")
				}
			}
			i := 0
			for i < limit && i < len(text) && strings.IndexByte(digits, text[i]) >= 0 {
				i++
			}
			value, err := strconv.ParseUint(text[:i], base, 7)
			if err != nil {
				return ""
			}
			c, text = byte(value), text[i:]
			if braced {
				var closed bool
				text, closed = strings.CutPrefix(text, "}")
				if !closed {
					return ""
				}
			}
		}
		name[n] = c
		n++
	}
	if text != "" {
		return ""
	}
	return string(name[:n])
}

// R also accepts quoted function names. Reject explicit attempts to enter
// another browser, even inside an immediately invoked closure. An ordinary
// reference or a method such as logger$debug is not a debugger command.
func nestedPauseCallee(token, rawEnd, rest string, member, inClosure bool) bool {
	if member {
		return false
	}
	raw := rawEnd != ""
	if token == "`" || token == "'" || token == "\"" {
		rawEnd = token
	}
	if rawEnd != "" {
		var ok bool
		token, _, ok = strings.Cut(rest, rawEnd)
		if !ok {
			return false
		}
		if !raw {
			token = pausedQuotedName(token)
		}
	}
	switch token {
	case "browser", "debug", "debugonce":
		return true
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
	var afterValue bool
	var grouped []bool
	var closureDepth int
	visit := func(at int, token string) {
		if unsafe {
			return
		}
		if end >= 0 || nestedPause && token == "(" {
			unsafe = true
			return
		}
		// Only a grouping can preserve a callee, as in (base::browser)().
		// After label("if") or (function() "if"), a call applies to the
		// result or the function, never to the final string inside.
		switch token {
		case "(":
			grouped = append(grouped, !afterValue)
		case "function", "\\":
			if n := len(grouped); n > 0 {
				grouped[n-1] = false
			}
		}
		if token == ")" {
			// A parameter or condition ends at its header. Parentheses
			// following function(debug) start the body of that function.
			if n := len(grouped); n > 0 {
				nestedPause = nestedPause && grouped[n-1] && !scanner.pending
				grouped = grouped[:n-1]
			}
		} else {
			nestedPause = nestedPauseCallee(token, scanner.rawEnd, source[offset+at+len(token):], member, closureDepth > 0)
		}
		afterValue = !scanner.pending && token != "(" && token != "[" && token != "{" && token != "," && token != ";"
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
			afterValue = false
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
