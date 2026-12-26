package workbench

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	sciencePackageEnvironment = regexp.MustCompile("^package:[A-Za-z][A-Za-z0-9.]*$")
	scienceRIdentifier        = regexp.MustCompile("^[A-Za-z.][A-Za-z0-9._]*$")
	scienceRBacktick          = strings.NewReplacer("\\", "\\\\", "`", "\\`")
)

func scienceObjectRoot(name string) string {
	return scienceObjectRootIn(name, "base::globalenv()")
}

// R treats ... and ..1 specially even inside backticks. A quoted lookup
// also keeps control characters out of the console's editable source.
// The caller supplies the environment, either the console or the paused frame.
func scienceObjectRootIn(name, envir string) string {
	if strings.HasPrefix(name, "..") || strings.IndexFunc(name, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
		return scienceObjectLookup(name, envir)
	}
	dotDigit := len(name) > 1 && name[0] == '.' && name[1] >= '0' && name[1] <= '9'
	if !dotDigit && !scienceRReservedWord(name) && scienceRIdentifier.MatchString(name) {
		return name
	}
	return "`" + scienceRBacktick.Replace(name) + "`"
}

func scienceRReservedWord(name string) bool {
	switch name {
	case "if", "else", "repeat", "while", "function", "for", "in", "next", "break",
		"TRUE", "FALSE", "NULL", "Inf", "NaN", "NA", "NA_integer_", "NA_real_", "NA_complex_", "NA_character_":
		return true
	}
	return false
}

func scienceObjectLookup(name, envir string) string {
	return "base::get(" + scienceObjectQuoted(name) + ", envir = " + envir + ", inherits = FALSE)"
}

func scienceObjectQuoted(name string) string {
	var code strings.Builder
	code.WriteByte('"')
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
	code.WriteByte('"')
	return code.String()
}

// R's package names contain only ASCII letters, digits and periods, start
// with a letter and cannot end in a period. Never interpolate a raw search
// path entry or fall back to a global binding when the environment is bad.
func validSciencePackageEnvironment(environment string) bool {
	return sciencePackageEnvironment.MatchString(environment) && !strings.HasSuffix(environment, ".")
}

func scienceObjectReference(environment, root string, path []int) string {
	if environment == "" {
		return scienceObjectExpression(root, path)
	}
	if !validSciencePackageEnvironment(environment) || !validScienceObjectRoot(root) {
		return ""
	}
	lookup := scienceObjectLookup(root, `base::as.environment("`+environment+`")`)
	return scienceObjectPath(lookup, path)
}

func validScienceObjectRoot(root string) bool {
	return root != "" && utf8.ValidString(root) && !strings.ContainsRune(root, 0)
}

func scienceObjectExpression(root string, path []int) string {
	if !validScienceObjectRoot(root) {
		return ""
	}
	return scienceObjectPath(scienceObjectRoot(root), path)
}

// Children use the absolute one-based positions already supplied to R.
// Display names may be blank, repeated, truncated or placeholders.
func scienceObjectPath(lookup string, path []int) string {
	var expression strings.Builder
	expression.WriteString(lookup)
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
