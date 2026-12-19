package rformat

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/caovc/openide/integrations/rcode"
)

// Edit uses the document's UTF-8 byte offsets, not display columns. A
// nonempty selection formats complete lines and keeps its direction.
type Edit struct {
	Text          string
	Anchor, Caret int
}

func (r Request) Edit(ctx context.Context, input Edit) (Edit, error) {
	src := input.Text
	if len(src) > MaxInput {
		return Edit{}, ErrTooLarge
	}
	lo, hi := min(input.Anchor, input.Caret), max(input.Anchor, input.Caret)
	if lo < 0 || hi > len(src) || !validText(src) ||
		lo < len(src) && !utf8.RuneStart(src[lo]) || hi < len(src) && !utf8.RuneStart(src[hi]) {
		return Edit{}, ErrSelection
	}
	if lo == hi {
		out, err := r.Format(ctx, src)
		if err != nil {
			return Edit{}, err
		}
		at := caretOffset(src, out, lo)
		return Edit{Text: out, Anchor: at, Caret: at}, nil
	}

	// The formatter sees an independent R fragment. Do not expand a
	// partial expression into adjacent unselected statements. Leading or
	// trailing horizontal whitespace may be outside the selection.
	start := strings.LastIndexByte(src[:lo], '\n') + 1
	end := hi
	eol := src[end-1] == '\n'
	if eol {
		end--
	} else if next := strings.IndexByte(src[hi:], '\n'); next >= 0 {
		end += next
	} else {
		end = len(src)
	}
	if strings.Trim(src[start:lo], " \t") != "" || (!eol && strings.Trim(src[hi:end], " \t") != "") {
		return Edit{}, ErrSelection
	}
	body := src[start:end]
	if strings.TrimSpace(body) == "" {
		return input, nil
	}
	// Never reparse a named argument in isolation as an assignment.
	// The selected lines must also balance without their surroundings.
	if err := checkStatementStart(src[:start]); err != nil {
		return Edit{}, err
	}
	var scan rcode.Scanner
	for line := range strings.SplitSeq(body, "\n") {
		scan.Scan(line)
		if skipDirective(line, &scan) != "" {
			// Reindenting the formatted fragment could still change
			// skipped code. Let Air process the entire file instead.
			return Edit{}, ErrDirective
		}
	}
	if scan.Invalid() || scan.Incomplete() {
		return Edit{}, ErrSelection
	}

	formatted, err := r.Format(ctx, body)
	if err != nil {
		return Edit{}, err
	}
	if formatted == body {
		return input, nil
	}
	// A blank line containing spaces carries no indentation information.
	first := len(body) - len(strings.TrimLeft(body, "\n \t"))
	trimmed := body[strings.LastIndexByte(body[:first], '\n')+1:]
	prefix := trimmed[:len(trimmed)-len(strings.TrimLeft(trimmed, " \t"))]
	part, err := reindent(strings.TrimSuffix(formatted, "\n"), prefix)
	if err != nil {
		return Edit{}, err
	}
	if start+len(part)+len(src)-end > maxResult {
		return Edit{}, ErrTooLarge
	}
	out := src[:start] + part + src[end:]
	first, last := start, start+len(part)
	if eol {
		last++
	}
	if input.Anchor > input.Caret {
		first, last = last, first
	}
	return Edit{Text: out, Anchor: first, Caret: last}, nil
}

// Air only sees the selected lines. Check for skip directives attached to
// an enclosing statement, even when the selection is deep inside its body.
func checkStatementStart(before string) error {
	var scan, skipped rcode.Scanner
	var pending, fileHasCode bool
	for line := range strings.SplitSeq(before, "\n") {
		scan.Scan(line)
		if !pending {
			switch skipDirective(line, &scan) {
			case "skip file":
				if !fileHasCode {
					return ErrDirective
				}
			case "skip":
				skipped, pending = rcode.Scanner{}, true
			}
		}
		code := line
		if i := scan.Comment(); i >= 0 {
			code = line[:i]
		}
		if strings.TrimSpace(code) != "" {
			fileHasCode = true
			if pending {
				skipped.Scan(line)
				pending = skipped.Incomplete()
			}
		}
	}
	if pending {
		return ErrDirective
	}
	if !scan.StatementStart() {
		return ErrSelection
	}
	return nil
}

func skipDirective(line string, scan *rcode.Scanner) string {
	i := scan.Comment()
	if i < 0 || strings.TrimSpace(line[:i]) != "" {
		return ""
	}
	comment := strings.TrimSpace(strings.TrimLeft(line[i:], "#"))
	if after, ok := strings.CutPrefix(comment, "fmt:"); ok {
		switch request := strings.TrimSpace(after); request {
		case "skip", "skip file":
			return request
		}
	}
	return ""
}

func reindent(text, prefix string) (string, error) {
	if prefix == "" {
		return text, nil
	}
	var result strings.Builder
	var scan rcode.Scanner
	first := true
	for line := range strings.SplitSeq(text, "\n") {
		if !first {
			result.WriteByte('\n')
		}
		first = false
		if len(line) > 0 && !scan.InLiteral() {
			result.WriteString(prefix)
		}
		result.WriteString(line)
		if result.Len() > maxResult {
			return "", ErrTooLarge
		}
		scan.Scan(line)
	}
	return result.String(), nil
}

// Air can move statements to new lines and replace assignment '=' by '<-'.
// Follow matching source bytes across those edits. If a transformation is
// unfamiliar, retain the cursor's UTF-8 position in the unchanged suffix.
func caretOffset(src, out string, at int) int {
	if src == out || at == 0 {
		return at
	}
	if at == len(src) {
		return len(out)
	}
	gap := func(c byte) bool { return c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == ';' }
	i, j := 0, 0
	for i < at && j < len(out) {
		switch {
		case src[i] == out[j]:
			i++
			j++
		case gap(src[i]):
			i++
		case gap(out[j]):
			j++
		case src[i] == '=' && strings.HasPrefix(out[j:], "<-"):
			i++
			j += 2
		default:
			if strings.HasSuffix(out, src[at:]) {
				return len(out) - (len(src) - at)
			}
			for j > 0 && !utf8.RuneStart(out[j]) {
				j--
			}
			return j
		}
	}
	if at < len(src) && !gap(src[at]) && at > 0 && gap(src[at-1]) {
		for j < len(out) && gap(out[j]) {
			j++
		}
	}
	return j
}
