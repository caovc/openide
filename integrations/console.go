package integrations

import (
	"iter"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/caovc/openide/integrations/rcode"
)

// ConsoleNames yields the display name and type of an object or column.
type ConsoleNames = iter.Seq2[string, string]

// ConsoleScope reads only metadata the session has already returned. Looking up
// a binding in the live interpreter could evaluate user code during typing.
type ConsoleScope struct {
	Index     ConsoleIndex
	Variables ConsoleNames
	Tables    iter.Seq2[string, ConsoleNames] // object name, columns on its current page
	History   []string                        // oldest first
	// Fields optionally resolves a chain of exact $ names in a preloaded
	// tree. When present it is authoritative, including a missing path.
	Fields func(path []string) ConsoleNames
}

type ConsoleKind uint8

const (
	ConsoleVariable ConsoleKind = iota
	ConsoleColumn
	ConsoleFunction
	ConsoleHistory
	ConsoleArgument
	ConsoleExport
	ConsolePackageName
	ConsoleSlot
)

type ConsoleSuggestion struct {
	Kind                        ConsoleKind
	Label, Type, Insert, Source string
	// Detail and Documentation are the language server's own notes.
	Detail, Documentation string
	InsideCall            bool
	// ReplaceSpan selects a byte range wider than the shared token, such as a
	// qualifier already written before the caret.
	ReplaceSpan            bool
	ReplaceFrom, ReplaceTo int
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
	"abs", "exp", "log", "sqrt", "round", "as.integer", "is.null", "is.numeric",
	"all", "any", "lengths", "dimnames", "strsplit", "grepl", "grep", "gsub",
	"sprintf", "substr", "toupper", "tolower", "trimws", "readLines", "writeLines",
	"getwd", "setwd", "file.path", "list.files", "source", "c", "replicate",
	"numeric", "character", "Sys.time",
}

const (
	consoleMaxSuggestions = 96
	consoleMaxNames       = 4096
	consoleMaxDraft       = 64 << 10
	consoleMaxName        = 1024
)

// ConsoleSuggestions offers edits for a single identifier or an entire
// command prefix. An explicit request also works at an empty prompt.
func (p *Provider) ConsoleSuggestions(code string, caret int, explicit bool, scope ConsoleScope) ConsoleSuggestions {
	var result ConsoleSuggestions
	if p != &R || len(code) > consoleMaxDraft || caret < 0 || caret > len(code) ||
		(caret < len(code) && !utf8.RuneStart(code[caret])) {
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
	namespace := strings.HasSuffix(left, "::")
	if strings.HasSuffix(left, "@") || strings.HasSuffix(left, ":::") {
		return result
	}
	call, valid := rConsoleContext(code[:start])
	if !valid {
		return result
	}
	owner, arguments := scope.arguments(call)
	if !explicit && !member && !namespace && len(arguments) == 0 && utf8.RuneCountInString(prefix) < 2 {
		return result
	}
	result.Start, result.End = start, end
	matches := func(name string) bool {
		return len(name) >= len(prefix) && len(name) <= consoleMaxName &&
			strings.EqualFold(name[:len(prefix)], prefix) && validConsoleName(name)
	}
	add := func(item ConsoleSuggestion) {
		if len(result.Items) < consoleMaxSuggestions && item.Insert != code[start:end] &&
			!slices.ContainsFunc(result.Items, func(prev ConsoleSuggestion) bool { return prev.Insert == item.Insert }) {
			result.Items = append(result.Items, item)
		}
	}
	after := strings.TrimLeft(code[end:], " \t")
	function := func(name, source string) {
		insert := rConsoleName(name)
		call := !strings.HasPrefix(after, "(")
		if call {
			insert += "()"
		}
		add(ConsoleSuggestion{
			Kind: ConsoleFunction, Label: name + "()", Source: source, Insert: insert, InsideCall: call,
			Detail: scope.parameterHint(name),
		})
	}
	if member {
		owner = strings.TrimRight(strings.TrimSuffix(left, "$"), " \t")
		table, names := scope.fields(owner)
		if names != nil {
			scanned := 0
			for name, typ := range names {
				if scanned == consoleMaxNames || len(result.Items) == consoleMaxSuggestions {
					break
				}
				scanned++
				if matches(name) {
					insert := rConsoleName(name)
					if !explicit && insert == code[start:end] {
						return ConsoleSuggestions{}
					}
					add(ConsoleSuggestion{Kind: ConsoleColumn, Label: name, Type: typ, Source: table, Insert: insert})
				}
			}
		}
		return result
	}
	if namespace {
		owner := strings.TrimRight(strings.TrimSuffix(left, "::"), " \t")
		for _, pkg := range scope.packages() {
			if validConsoleName(pkg.Name) && rConsoleOwner(owner, pkg.Name) {
				for _, name := range pkg.Exports[:min(len(pkg.Exports), consoleMaxNames)] {
					if len(result.Items) == consoleMaxSuggestions {
						break
					}
					if matches(name) {
						if rConsoleFunctionPackage(name) == pkg.Name && slices.Contains(rConsoleFunctions[:], name) {
							function(name, pkg.Name)
						} else {
							add(ConsoleSuggestion{Kind: ConsoleExport, Label: name, Source: pkg.Name, Insert: rConsoleName(name)})
						}
					}
				}
				break
			}
		}
		return result
	}
	for _, name := range arguments[:min(len(arguments), consoleMaxNames)] {
		if name != "..." && matches(name) {
			insert := rConsoleName(name)
			if !strings.HasPrefix(after, "=") {
				insert += " = "
			}
			add(ConsoleSuggestion{Kind: ConsoleArgument, Label: name + " =", Source: owner, Insert: insert})
		}
	}
	if scope.Variables != nil {
		scanned := 0
		for name, typ := range scope.Variables {
			if scanned == consoleMaxNames || len(result.Items) == consoleMaxSuggestions {
				break
			}
			scanned++
			if !matches(name) {
				continue
			}
			insert := rConsoleName(name)
			if !explicit && insert == code[start:end] && len(arguments) == 0 {
				return ConsoleSuggestions{}
			}
			if typ == "function" || typ == "closure" {
				function(name, "")
			} else {
				add(ConsoleSuggestion{Kind: ConsoleVariable, Label: name, Type: typ, Insert: insert})
			}
		}
	}
	for _, name := range rConsoleFunctions {
		if matches(name) {
			function(name, rConsoleFunctionPackage(name))
		}
	}
	// Only a whole-prompt match can insert a previous command. Keep long
	// scripts and multiline submissions in the dedicated history search.
	if start == 0 && caret == len(code) && prefix != "" {
		for _, command := range slices.Backward(scope.History) {
			if matches(command) {
				add(ConsoleSuggestion{Kind: ConsoleHistory, Label: command, Insert: command})
			}
		}
	}
	budget := 16000
	for _, pkg := range scope.packages() {
		if !validConsoleName(pkg.Name) {
			continue
		}
		if matches(pkg.Name) {
			name := rConsoleName(pkg.Name)
			if !strings.HasPrefix(after, "::") {
				name += "::"
			}
			add(ConsoleSuggestion{Kind: ConsolePackageName, Label: pkg.Name + "::", Insert: name})
		}
		if !pkg.Attached {
			continue
		}
		exports := pkg.Exports[:min(len(pkg.Exports), consoleMaxNames, budget)]
		budget -= len(exports)
		for _, name := range exports {
			if len(result.Items) == consoleMaxSuggestions {
				return result
			}
			if matches(name) && !slices.Contains(rConsoleFunctions[:], name) {
				add(ConsoleSuggestion{Kind: ConsoleExport, Label: name, Source: pkg.Name, Insert: rConsoleName(name)})
			}
		}
	}
	return result
}

func validConsoleName(name string) bool {
	return name != "" && len(name) <= consoleMaxName && utf8.ValidString(name) && strings.IndexFunc(name, unicode.IsControl) < 0
}

func (scope ConsoleScope) packages() []ConsolePackage {
	return scope.Index.Packages[:min(len(scope.Index.Packages), 256)]
}

func (scope ConsoleScope) fields(owner string) (string, ConsoleNames) {
	if scope.Fields != nil {
		path := rConsoleFieldPath(owner)
		if len(path) == 0 {
			return "", nil
		}
		return path[len(path)-1], scope.Fields(path)
	}
	for _, member := range scope.Index.Members[:min(len(scope.Index.Members), consoleMaxNames)] {
		if validConsoleName(member.Name) && rConsoleOwner(owner, member.Name) {
			return member.Name, func(yield func(string, string) bool) {
				for _, field := range member.Fields {
					if !yield(field, "") {
						return
					}
				}
			}
		}
	}
	if scope.Tables != nil {
		for table, columns := range scope.Tables {
			if validConsoleName(table) && rConsoleOwner(owner, table) {
				return table, columns
			}
		}
	}
	return "", nil
}

func rConsoleRune(r rune) bool {
	return r == '.' || r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

func rConsoleOwner(left, table string) bool {
	if !strings.HasSuffix(left, table) && !strings.HasSuffix(left, "`") {
		return false
	}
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

// Match only direct identifiers and backtick names, with the same escapes
// rConsoleName emits. A dollar sign inside a backtick name is not a separator.
var (
	rConsoleFieldToken   = regexp.MustCompile("([\\p{L}\\p{Nd}_.]+|`(?:[^`\\\\]|\\\\[`\\\\])+`)$")
	rConsoleFieldUnquote = strings.NewReplacer("\\\\", "\\", "\\`", "`")
)

// rConsoleContext has already checked the surrounding call. Walk backwards
// from the last $ so a qualified or computed receiver cannot be mistaken
// for an unrelated local variable with the same final name.
func rConsoleFieldPath(owner string) []string {
	if !rcode.CanInsertOperator(owner, len(owner), len(owner)) {
		return nil
	}
	var path []string
	for len(path) < 16 {
		token := rConsoleFieldToken.FindString(owner)
		if token == "" {
			return nil
		}
		name := token
		if token[0] == '`' {
			name = rConsoleFieldUnquote.Replace(token[1 : len(token)-1])
		} else if rConsoleName(token) != token {
			return nil
		}
		if !validConsoleName(name) {
			return nil
		}
		path = append(path, name)
		left := strings.TrimRight(owner[:len(owner)-len(token)], " \t\r\n")
		if !strings.HasSuffix(left, "$") {
			if left != "" && !strings.ContainsRune("([{,;=+-*/^<>!&|~?%", rune(left[len(left)-1])) {
				return nil
			}
			slices.Reverse(path)
			return path
		}
		owner = strings.TrimRight(left[:len(left)-1], " \t\r\n")
	}
	return nil
}
