package integrations

import "strings"

// Only offer named arguments at the beginning of an argument of a direct
// function call. Commas in strings, subscripts and nested calls belong to
// those expressions. Never invoke an R parser for an incomplete draft.
func rConsoleContext(before string) (call string, code bool) {
	var quote rune
	var stack []int
	escaped := false
	for i, r := range before {
		switch {
		case quote == '#':
			if r == '\n' {
				quote = 0
			}
		case escaped:
			escaped = false
		case quote != 0:
			if r == '\\' {
				escaped = true
			} else if r == quote {
				quote = 0
			}
		case r == '#' || r == '"' || r == '\'' || r == '`':
			quote = r
		case r == '(' || r == '[' || r == '{':
			if len(stack) >= 256 {
				return "", false
			}
			stack = append(stack, i)
		case r == ')' || r == ']' || r == '}':
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}
	}
	if quote != 0 {
		return "", false
	}
	before = strings.TrimRight(before, " \t\r\n")
	if len(stack) != 0 && (strings.HasSuffix(before, "(") || strings.HasSuffix(before, ",")) {
		if i := stack[len(stack)-1]; before[i] == '(' {
			return strings.TrimRight(before[:i], " \t"), true
		}
	}
	return "", true
}

// Common documented arguments are useful before the first session starts.
// A user function with the same name takes precedence.
var rConsoleFormals = [...]struct {
	name   string
	params []string
}{
	{"mean", []string{"x", "trim", "na.rm"}},
	{"sum", []string{"na.rm"}},
	{"min", []string{"na.rm"}},
	{"max", []string{"na.rm"}},
	{"sd", []string{"x", "na.rm"}},
	{"head", []string{"x", "n"}},
	{"tail", []string{"x", "n"}},
	{"read.csv", []string{"file", "header", "sep", "quote", "dec", "row.names", "col.names", "na.strings", "stringsAsFactors", "fileEncoding"}},
	{"write.csv", []string{"x", "file", "row.names", "na", "quote", "fileEncoding"}},
	{"data.frame", []string{"row.names", "check.names", "stringsAsFactors"}},
	{"plot", []string{"x", "y", "type", "main", "xlab", "ylab", "xlim", "ylim", "col", "pch"}},
	{"lm", []string{"formula", "data", "subset", "weights", "na.action"}},
	{"glm", []string{"formula", "family", "data", "subset", "weights", "na.action"}},
	{"sample", []string{"x", "size", "replace", "prob"}},
	{"paste", []string{"sep", "collapse", "recycle0"}},
	{"seq", []string{"from", "to", "by", "length.out", "along.with"}},
}

func (scope ConsoleScope) arguments(call string) (string, []string) {
	if call == "" {
		return "", nil
	}
	for _, member := range scope.Index.Members[:min(len(scope.Index.Members), consoleMaxNames)] {
		if validConsoleName(member.Name) && rConsoleOwner(call, member.Name) {
			return member.Name, member.Arguments
		}
	}
	for _, formals := range rConsoleFormals {
		name := formals.name
		if rConsoleOwner(call, name) {
			return name, formals.params
		}
		if pkg, ok := strings.CutSuffix(call, "::"+name); ok && rConsoleOwner(pkg, rConsoleFunctionPackage(name)) {
			return name, formals.params
		}
	}
	return "", nil
}

// parameterHint is the parameter list already stored for name. Arguments on a
// session member win. The static table is only the fallback used when no
// language server is attached; it is not a runtime signature.
func (scope ConsoleScope) parameterHint(name string) string {
	if name == "" {
		return ""
	}
	for _, member := range scope.Index.Members[:min(len(scope.Index.Members), consoleMaxNames)] {
		if member.Name == name && len(member.Arguments) > 0 {
			return joinConsoleParameters(member.Arguments)
		}
	}
	for _, formals := range rConsoleFormals {
		if formals.name == name {
			return joinConsoleParameters(formals.params)
		}
	}
	return ""
}

func joinConsoleParameters(params []string) string {
	kept := make([]string, 0, len(params))
	for _, name := range params {
		if name != "" {
			kept = append(kept, name)
		}
	}
	return strings.Join(kept, ", ")
}

func rConsoleFunctionPackage(name string) string {
	switch name {
	case "head", "tail", "str", "read.csv", "read.table", "write.csv", "help":
		return "utils"
	case "median", "aggregate", "sd", "var", "cor", "quantile", "lm", "glm", "predict", "coef", "na.omit", "complete.cases":
		return "stats"
	case "hist", "boxplot":
		return "graphics"
	default:
		return "base"
	}
}
