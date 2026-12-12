package integrations

import (
	"iter"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ConsoleNames yields the display name and type of an object or column.
type ConsoleNames = iter.Seq2[string, string]

// ConsoleScope reads only metadata the session has already returned. Looking up
// a binding in the live interpreter could evaluate user code during typing.
type ConsoleScope struct {
	Variables ConsoleNames
	Tables    iter.Seq2[string, ConsoleNames] // object name, columns on its current page
	History   []string                        // oldest first
}

type ConsoleKind uint8

const (
	ConsoleVariable ConsoleKind = iota
	ConsoleColumn
	ConsoleFunction
	ConsoleHistory
)

type ConsoleSuggestion struct {
	Kind                ConsoleKind
	Label, Type, Insert string
	InsideCall          bool
}

// Start and End are UTF-8 byte offsets in the unmodified draft.
type ConsoleSuggestions struct {
	Start, End int
	Items      []ConsoleSuggestion
}

// These are local snippets for commonly used functions in the default R
// packages. They do not claim to describe installed packages or signatures.
var rConsoleFunctions = [...]string{
	"head", "summary", "str", "mean", "median", "sum", "length", "names",
	"table", "plot", "print", "tail", "dim", "class", "typeof", "attributes",
	"nrow", "ncol", "colnames", "rownames", "data.frame", "as.data.frame",
	"as.numeric", "as.character", "as.factor", "factor", "list", "matrix",
	"read.csv", "read.table", "readRDS", "write.csv", "saveRDS", "subset",
	"transform", "aggregate", "merge", "unique", "sort", "order", "which",
	"cbind", "rbind", "apply", "lapply", "sapply", "tapply", "vapply",
	"min", "max", "sd", "var", "cor", "quantile", "range", "lm", "glm",
	"predict", "coef", "hist", "boxplot", "is.na", "na.omit", "complete.cases",
	"seq", "rep", "sample", "set.seed", "paste", "paste0", "library", "help",
}

const (
	consoleMaxSuggestions = 48
	consoleMaxNames       = 4096
	consoleMaxDraft       = 64 << 10
	consoleMaxName        = 1024
)

// ConsoleSuggestions offers edits for a single identifier or an entire
// command prefix. An explicit request also works at an empty prompt.
func (p *Provider) ConsoleSuggestions(code string, caret int, explicit bool, scope ConsoleScope) ConsoleSuggestions {
	var result ConsoleSuggestions
	if p != &R || len(code) > consoleMaxDraft || caret < 0 || caret > len(code) ||
		(caret < len(code) && !utf8.RuneStart(code[caret])) || !rConsoleCode(code[:caret]) {
		return result
	}
	start, end := caret, caret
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
	prefix := code[start:caret]
	left := strings.TrimRight(code[:start], " \t")
	member := strings.HasSuffix(left, "$")
	if !member && (strings.HasSuffix(left, "@") || strings.HasSuffix(left, "::") ||
		!explicit && utf8.RuneCountInString(prefix) < 2) {
		return result
	}
	result.Start, result.End = start, end
	matches := func(name string) bool {
		return len(name) >= len(prefix) && len(name) <= consoleMaxName &&
			strings.EqualFold(name[:len(prefix)], prefix)
	}
	add := func(item ConsoleSuggestion) {
		if len(result.Items) < consoleMaxSuggestions && item.Insert != code[start:end] &&
			!slices.ContainsFunc(result.Items, func(prev ConsoleSuggestion) bool { return prev.Insert == item.Insert }) {
			result.Items = append(result.Items, item)
		}
	}
	names, kind := scope.Variables, ConsoleVariable
	if member {
		// A table page can only supply its own columns. Never guess for a
		// similarly named object, an expression preview or a nested member.
		owner := strings.TrimRight(strings.TrimSuffix(left, "$"), " \t")
		names, kind = nil, ConsoleColumn
		if scope.Tables != nil {
			for table, columns := range scope.Tables {
				if table != "" && len(table) <= consoleMaxName && rConsoleOwner(owner, table) {
					names = columns
					break
				}
			}
		}
	}
	if names != nil {
		scanned := 0
		for name, typ := range names {
			if scanned == consoleMaxNames || len(result.Items) == consoleMaxSuggestions {
				break
			}
			scanned++
			if name == "" || !matches(name) || strings.IndexFunc(name, unicode.IsControl) >= 0 {
				continue
			}
			insert := rConsoleName(name)
			if !explicit && insert == code[start:end] {
				// Enter on a complete variable still evaluates it.
				return ConsoleSuggestions{}
			}
			add(ConsoleSuggestion{Kind: kind, Label: name, Type: typ, Insert: insert})
		}
	}
	if member {
		return result
	}
	for _, name := range rConsoleFunctions {
		if matches(name) {
			insert := name
			call := !strings.HasPrefix(strings.TrimLeft(code[end:], " \t"), "(")
			if call {
				insert += "()"
			}
			add(ConsoleSuggestion{Kind: ConsoleFunction, Label: name + "()", Insert: insert, InsideCall: call})
		}
	}
	// Only a whole-prompt match can insert a previous command. Keep long
	// scripts and multiline submissions in the dedicated history search.
	if start == 0 && caret == len(code) && prefix != "" {
		for _, command := range slices.Backward(scope.History) {
			if matches(command) && !strings.ContainsAny(command, "\r\n") {
				add(ConsoleSuggestion{Kind: ConsoleHistory, Label: command, Insert: command})
			}
		}
	}
	return result
}

func rConsoleRune(r rune) bool {
	return r == '.' || r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

func rConsoleOwner(left, table string) bool {
	before, ok := strings.CutSuffix(left, rConsoleName(table))
	if !ok {
		return false
	}
	r, _ := utf8.DecodeLastRuneInString(strings.TrimRight(before, " \t"))
	return !rConsoleRune(r) && r != '$' && r != '@' && r != ':'
}

func rConsoleName(name string) string {
	first, _ := utf8.DecodeRuneInString(name)
	plain := unicode.IsLetter(first) || first == '.' && (len(name) < 2 || name[1] < '0' || name[1] > '9')
	switch name {
	case "if", "else", "repeat", "while", "function", "for", "in", "next", "break",
		"TRUE", "FALSE", "NULL", "Inf", "NaN", "NA", "NA_integer_", "NA_real_", "NA_complex_", "NA_character_":
		plain = false
	}
	if plain && strings.IndexFunc(name, func(r rune) bool { return !rConsoleRune(r) }) < 0 {
		return name
	}
	return "`" + strings.ReplaceAll(strings.ReplaceAll(name, "\\", "\\\\"), "`", "\\`") + "`"
}

// Suppress suggestions inside quoted text, backticks and comments. The
// console leaves validation of the resulting expression to the interpreter.
func rConsoleCode(before string) bool {
	var quote rune
	escaped := false
	for _, r := range before {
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
		}
	}
	return quote == 0
}
