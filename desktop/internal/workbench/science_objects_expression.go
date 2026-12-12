package workbench

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

var (
	scienceRIdentifier = regexp.MustCompile("^[A-Za-z.][A-Za-z0-9._]*$")
	scienceRBacktick   = strings.NewReplacer("\\", "\\\\", "`", "\\`")
)

// R treats ... and ..1 specially even inside backticks. A quoted lookup
// also keeps control characters out of the console's editable source.
func scienceObjectRoot(name string) string {
	if strings.HasPrefix(name, "..") || strings.IndexFunc(name, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
		var code strings.Builder
		code.WriteString("base::get(\"")
		for _, r := range name {
			switch {
			case r == '"' || r == '\\':
				code.WriteByte('\\')
				code.WriteRune(r)
			case unicode.IsPrint(r):
				code.WriteRune(r)
			case r <= 0xffff:
				fmt.Fprintf(&code, "\\u%04x", r)
			default:
				fmt.Fprintf(&code, "\\U%08x", r)
			}
		}
		code.WriteString("\", envir = base::globalenv(), inherits = FALSE)")
		return code.String()
	}
	switch name {
	case "if", "else", "repeat", "while", "function", "for", "in", "next", "break",
		"TRUE", "FALSE", "NULL", "Inf", "NaN", "NA", "NA_integer_", "NA_real_", "NA_complex_", "NA_character_":
	default:
		dotDigit := len(name) > 1 && name[0] == '.' && name[1] >= '0' && name[1] <= '9'
		if !dotDigit && scienceRIdentifier.MatchString(name) {
			return name
		}
	}
	return "`" + scienceRBacktick.Replace(name) + "`"
}

// Children use the absolute one-based positions already supplied to R.
// Display names may be blank, repeated, truncated or placeholders.
func scienceObjectExpression(root string, path []int) string {
	if root == "" || strings.IndexByte(root, 0) >= 0 {
		return ""
	}
	var expression strings.Builder
	expression.WriteString(scienceObjectRoot(root))
	for _, index := range path {
		if index < 1 {
			return ""
		}
		expression.WriteString("[[")
		expression.WriteString(strconv.Itoa(index))
		expression.WriteString("]]")
	}
	return expression.String()
}
