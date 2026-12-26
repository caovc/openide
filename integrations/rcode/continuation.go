// Package rcode finds lexical boundaries in R source without running it.
package rcode

import "strings"

// Scanner consumes physical lines of one expression. Its zero value is ready
// for use. Keep it between lines while Incomplete is true and reset it after
// a syntax error. Only R can diagnose arbitrary invalid syntax.
type Scanner struct {
	stack                    []byte // expected closing delimiters, with 'h' for a control header
	quote                    byte
	rawEnd                   string
	comment                  int // one-based so that the zero value has no comment
	header, pending, invalid bool
}

// TopLevel reports whether a line or separator is outside all nested
// expressions and strings. A pending operator alone does not affect this.
func (s *Scanner) TopLevel() bool {
	return len(s.stack) == 0 && !s.InLiteral()
}

// InLiteral reports that the next line starts inside a quoted name or
// string. Changing indentation there would change the value itself.
func (s *Scanner) InLiteral() bool { return s.quote != 0 || s.rawEnd != "" }

// StatementStart reports whether a new line can start a stand-alone
// statement, including inside a braced block. Inside an argument list
// the same text may have a different meaning (for example, x = 1).
func (s *Scanner) StatementStart() bool {
	return !s.InLiteral() && !s.pending && !s.invalid &&
		(len(s.stack) == 0 || s.stack[len(s.stack)-1] == '}')
}

// Comment returns the byte offset of the last scanned line's comment, or -1.
func (s *Scanner) Comment() int { return s.comment - 1 }

// Invalid reports obvious structural errors such as mismatched delimiters.
// It stays true until the caller resets the scanner.
func (s *Scanner) Invalid() bool { return s.invalid }

// Incomplete reports whether the expression needs another line. A structural
// error should be sent for a diagnostic instead of trapping the user in a loop.
func (s *Scanner) Incomplete() bool {
	return !s.invalid && (!s.TopLevel() || s.pending)
}

// Scan consumes one line without its newline and returns the byte offsets
// of top-level semicolons on this line. It never retains the input buffer.
func (s *Scanner) Scan(line string) []int {
	return s.scan(line, true, nil)
}

func (s *Scanner) scan(line string, collect bool, guard *OperatorGuard) []int {
	return s.walk(line, collect, guard, nil)
}

// walk can report tokens outside comments and literals to a caller
// interested in structure. A quoted token is represented by its opener.
func (s *Scanner) walk(line string, collect bool, guard *OperatorGuard, token func(int, string)) []int {
	s.comment = 0
	literal := 0 // an open quote continued from the line above
	var separators []int
	for i := 0; i < len(line); {
		if s.rawEnd != "" {
			at := strings.Index(line[i:], s.rawEnd)
			if at < 0 {
				break
			}
			i += at + len(s.rawEnd)
			guard.exclude(literal, i)
			s.rawEnd = ""
			continue
		}
		c := line[i]
		i++
		if s.quote != 0 {
			if c == '\\' {
				i++
			} else if c == s.quote {
				guard.exclude(literal, i)
				s.quote = 0
			}
			continue
		}
		switch c {
		case ' ', '\t', '\r', '\f':
			continue
		case '#':
			s.comment = i
			guard.exclude(i, len(line)+1)
			return separators
		}
		start := i - 1
		header := s.header
		s.header = false
		switch c {
		case '\'', '"', '\x60':
			literal = i
			s.quote, s.pending = c, false
		case '(', '[', '{':
			end := closing(c)
			if header && c == '(' {
				end = 'h'
			}
			s.stack = append(s.stack, end)
			s.pending = false
		case ')', ']', '}':
			n := len(s.stack)
			if n == 0 {
				s.invalid = true
				continue
			}
			end := s.stack[n-1]
			if c != end && !(end == 'h' && c == ')') {
				s.invalid = true
				// A typo cannot close an enclosing block or the last open
				// delimiter. Keep that scope for editor range recovery. The
				// console still stops on the first Invalid result.
				if end == '}' || n == 1 {
					continue
				}
			}
			s.stack = s.stack[:n-1]
			s.pending = end == 'h'
		case ';':
			if s.pending {
				s.invalid = true
			}
			if len(s.stack) == 0 && collect {
				separators = append(separators, i-1)
			}
			s.pending = false
		case ',':
			if len(s.stack) == 0 {
				s.invalid = true
			}
			s.pending = false
		case '%':
			// User-defined infix operators can contain #, quotes and brackets,
			// but their two percent signs must occur on the same line.
			at := strings.IndexByte(line[i:], '%')
			if at < 0 {
				guard.exclude(i, len(line)+1)
				s.invalid = true
				return separators
			}
			guard.exclude(i, i+at+1)
			i += at + 1
			s.pending = true
		case '\\':
			s.header, s.pending = true, true // R's abbreviated anonymous function
		case '+', '-', '*', '/', '^', '=', ':', '<', '>', '!', '&', '|', '~', '?', '$', '@':
			s.pending = true
		default:
			s.pending = false
			if (c == 'r' || c == 'R') && i < len(line) && (line[i] == '"' || line[i] == '\'') {
				open := i + 1
				for open < len(line) && line[open] == '-' {
					open++
				}
				if open < len(line) && closing(line[open]) != 0 {
					literal = i + 1
					s.rawEnd = string(closing(line[open])) + line[i+1:open] + line[i:i+1]
					i = open + 1
					if token != nil {
						token(start, line[start:i])
					}
					continue
				}
			}
			for i < len(line) && identByte(line[i]) {
				i++
			}
			switch line[start:i] {
			case "if", "while", "for", "function":
				s.header, s.pending = true, true
			case "repeat", "else", "in":
				s.pending = true
			}
		}
		if token != nil {
			token(start, line[start:i])
		}
	}
	if s.quote != 0 || s.rawEnd != "" {
		guard.exclude(literal, len(line)+1)
	}
	return separators
}

func closing(c byte) byte {
	switch c {
	case '(':
		return ')'
	case '[':
		return ']'
	case '{':
		return '}'
	}
	return 0
}

func identByte(c byte) bool {
	return c >= 128 || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' ||
		c >= '0' && c <= '9' || c == '.' || c == '_'
}

// Incomplete checks a whole draft without collecting statement offsets.
func Incomplete(src string) bool {
	var s Scanner
	for line := range strings.SplitSeq(src, "\n") {
		s.scan(line, false, nil)
		if s.Invalid() {
			return false
		}
	}
	return s.Incomplete()
}

// Indent computes the next line's whitespace from the source before the
// caret. Openers on the same physical line share one continuation indent.
// Never synthesize spaces in a string literal.
func Indent(src string) string {
	var s Scanner
	var indent string
	for line := range strings.SplitSeq(src, "\n") {
		depth, pending := len(s.stack), s.pending
		s.scan(line, false, nil)
		if s.quote != 0 || s.rawEnd != "" {
			indent = ""
			continue
		}
		if at := s.Comment(); at >= 0 {
			line = line[:at]
		}
		body := strings.TrimLeft(line, " \t\r")
		if body == "" {
			if indent == "" {
				indent = strings.TrimSuffix(line, "\r")
			}
			continue
		}
		indent = line[:len(line)-len(body)]
		if len(s.stack) > depth || s.pending && !pending {
			indent += "  "
		}
	}
	return indent
}
