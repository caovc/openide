// Package sascode translates structured analysis tasks into reviewable SAS
// programs. The generator neither connects to SAS nor touches the file system.
package sascode

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	ErrTable   = errors.New("invalid SAS source table")
	ErrTarget  = errors.New("invalid or conflicting output table")
	ErrColumn  = errors.New("missing or repeated column")
	ErrNumeric = errors.New("numeric column required")
	ErrFilter  = errors.New("invalid filter")
	ErrJoin    = errors.New("invalid join")
	ErrAlias   = errors.New("invalid or conflicting output column name")
	ErrLimit   = errors.New("invalid row limit")
	ErrPath    = errors.New("invalid CSV file name")
	ErrTask    = errors.New("invalid task settings")
)

type Column struct {
	Name    string
	Numeric bool
}

type Table struct {
	Name    string
	Columns []Column
}

// Filter is one WHERE predicate. Or combines it with the previous predicate
// using OR when Group is zero. Group is the id of one contiguous
// parenthesized run: the same id is one pair of parentheses, Or inside that
// run is the only interior connector, and GroupOr joins the whole run to the
// previous clause. The first clause cannot set Or or GroupOr. A flat list
// with every Group at zero is emitted in order without those parentheses, so
// PROC SQL evaluates AND before OR.
type Filter struct {
	Column    int
	Op, Value string
	Or        bool
	Group     int
	GroupOr   bool
}

// FilterGroup is one parenthesized WHERE group. It replaces Filters when set.
// A group contains either Predicates or Groups, never both. A child group may
// contain three further levels of predicate groups; the innermost hold
// predicates only. A further group is rejected. Each level uses one connector:
// AND, or OR when an item after the first sets Or. Later items at that level
// must use that same connector. Or joins this group to the previous group the
// same way. The first item of a level cannot set Or. An empty group is
// rejected. Every level is parenthesized, so the binding does not depend on
// AND-before-OR. Mixed connectors at one level are rejected.
type FilterGroup struct {
	Predicates []Filter
	Groups     []FilterGroup
	Or         bool
}

type SortKey struct {
	Column     int
	Descending bool
}

// JoinKey indexes columns within the source and the first partner, starting at
// one. It is not a global column index. Op compares the pair; empty and "eq"
// stay equality. Or combines the pair with the previous predicate using OR.
// A flat ON list is not parenthesized. JoinKeyGroup parenthesizes its keys
// or nested key groups. A child group may contain three further levels of key
// groups.
type JoinKey struct {
	Left, Right int
	Op          string
	Or          bool
}

// JoinKeyGroup is one parenthesized ON group for the first partner.
// Keys use JoinKey indexes. A child group may contain three further levels of
// key groups; the innermost hold keys only. Connector rules match FilterGroup.
type JoinKeyGroup struct {
	Keys   []JoinKey
	Groups []JoinKeyGroup
	Or     bool
}

// Join pairs the source with Table. Kind is "inner" or "left".
// Left, Right and Additional are the flat predicates on that pair.
// OnGroups replaces those flat predicates with parenthesized groups.
// More joins further tables after Table.
type Join struct {
	Kind        string
	Table       Table
	Left, Right int
	Additional  []JoinKey
	// Op compares Left and Right. Empty and "eq" stay equality.
	Op       string
	OnGroups []JoinKeyGroup
	More     []JoinStep
}

// JoinStep is one table joined after the first partner. Kind is "inner" or "left".
// OnGroups replaces On with parenthesized groups.
type JoinStep struct {
	Kind     string
	Table    Table
	On       []JoinPred
	OnGroups []JoinPredGroup
}

// JoinPred compares two columns using the same one-based indexes as a query's
// selected fields: the source, the first partner, earlier steps, then this
// table. JoinKey indexes are local to the first pair and are not reused here.
// One side must cite this table and the other an earlier table. Op and Or
// match JoinKey. The first predicate in a flat list or in a group cannot set Or.
type JoinPred struct {
	Left, Right int
	Op          string
	Or          bool
}

// JoinPredGroup is one parenthesized ON group for a later partner.
// A child group may contain three further levels of predicate groups; the
// innermost hold predicates only. Connector rules match FilterGroup.
type JoinPredGroup struct {
	Predicates []JoinPred
	Groups     []JoinPredGroup
	Or         bool
}

// Computed is a detail-query output column defined by Expr.
// Alias is a portable SAS V7 name, written as a name literal.
type Computed struct {
	Alias string
	Expr  Expr
}

// CaseWhen is one searched CASE arm. When is one predicate in the same
// form as Filter, including missing, present and contains. Or is rejected.
// Then is an expression. Nested filter groups are not a CASE condition.
type CaseWhen struct {
	When Filter
	Then Expr
}

// Expr is a closed expression, never a fragment of SAS text.
// Set one of Column, Value, Op, Call, or Whens.
// Op is add, sub, mul or div, with exactly two numeric Args.
// Value is a character literal unless Numeric is set. Quotes are doubled.
// Call is an allow-listed function. Args are expressions and may nest.
// Whens is a searched CASE. Else is optional and is also an expression.
type Expr struct {
	Column  int
	Value   string
	Numeric bool
	Op      string
	Args    []Expr
	Call    string
	Whens   []CaseWhen
	Else    *Expr
}

// Task column references are one-based, with joined fields following the
// source fields. Zero omits an optional role or sorts by an aggregate result.
type Task struct {
	Mode         string
	Source       Table
	Target, File string
	Join         Join
	Columns      []int
	// Aliases follow the selected output columns, independently of the
	// optional grouping and statistic names in an aggregate query.
	Aliases                 []string
	GroupAlias, ResultAlias string
	// Raw form input is validated before any SQL is produced. Blank means
	// the existing default. Neither an invalid number nor zero means all.
	InputRows, OutputRows string
	Filters               []Filter
	// FilterGroups replaces Filters. Empty keeps the flat list.
	// Setting both is rejected. Each group may nest four levels.
	FilterGroups         []FilterGroup
	Computed             []Computed
	Sort                 []SortKey
	Aggregate, Chart     string
	Group, Measure, X, Y int
	Missing              bool
}

var (
	libref = regexp.MustCompile("^[a-zA-Z_][a-zA-Z0-9_]{0,7}$")
	member = regexp.MustCompile("^[a-zA-Z_][a-zA-Z0-9_]{0,31}$")
	device = regexp.MustCompile("(?i)^(con|prn|aux|nul|com[0-9]|lpt[0-9])([.]|$)")
)

func text(s string, limit int) bool {
	return utf8.ValidString(s) && utf8.RuneCountInString(s) <= limit && strings.IndexFunc(s, unicode.IsControl) < 0
}

// Single quotes protect both SAS macro triggers (& and %) in addition to
// delimiting text. Name literals also accept spaces, punctuation and keywords.
func literal(s string) string  { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
func variable(s string) string { return literal(s) + "n" }
func tableName(name string, output bool) (string, error) {
	lib, mem, ok := strings.Cut(name, ".")
	if !ok || !libref.MatchString(lib) || !text(mem, 32) || strings.TrimSpace(mem) == "" || output && !member.MatchString(mem) {
		if output {
			return "", ErrTarget
		}
		return "", ErrTable
	}
	return strings.ToUpper(lib) + "." + variable(mem), nil
}

// A local COM session accepts drive-absolute and UNC paths, never a device,
// wildcard, alternate stream or parent-relative path.
func csvFile(name string) (string, error) {
	path := strings.ReplaceAll(name, "/", "\\")
	if !text(path, 1024) || !strings.HasSuffix(strings.ToLower(path), ".csv") {
		return "", ErrPath
	}
	var parts []string
	switch {
	case len(path) > 3 && libref.MatchString(path[:1]) && path[0] != '_' && path[1:3] == ":\\":
		parts = strings.Split(path[3:], "\\")
	case strings.HasPrefix(path, "\\\\"):
		parts = strings.Split(path[2:], "\\")
		if len(parts) < 3 {
			return "", ErrPath
		}
	default:
		return "", ErrPath
	}
	for _, part := range parts {
		if part == "" || strings.ContainsAny(part, "<>:\"|?*") || strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") || device.MatchString(part) {
			return "", ErrPath
		}
	}
	return literal(path), nil
}

func (t Task) Destination() string {
	switch t.Mode {
	case "query", "sort", "import":
		return t.Target
	case "export":
		return t.File
	}
	return ""
}

// Query fields are numbered through the source, the first partner and More.
// Other tasks only see the source, and never qualify a column with an alias.
func (t Task) field(n int) (Column, string, error) {
	if t.Mode != "query" {
		return columnAt(t.Source.Columns, "", n)
	}
	if t.Join.Kind == "" || n <= len(t.Source.Columns) {
		return columnAt(t.Source.Columns, "a.", n)
	}
	n -= len(t.Source.Columns)
	if n <= len(t.Join.Table.Columns) {
		return columnAt(t.Join.Table.Columns, "b.", n)
	}
	n -= len(t.Join.Table.Columns)
	for i, step := range t.Join.More {
		if n <= len(step.Table.Columns) {
			letter, err := tableAlias(i + 2)
			if err != nil {
				return Column{}, "", ErrColumn
			}
			return columnAt(step.Table.Columns, letter+".", n)
		}
		n -= len(step.Table.Columns)
	}
	return Column{}, "", ErrColumn
}

func columnAt(cols []Column, alias string, n int) (Column, string, error) {
	if n <= 0 || n > len(cols) || !text(cols[n-1].Name, 32) || strings.TrimSpace(cols[n-1].Name) == "" {
		return Column{}, "", ErrColumn
	}
	col := cols[n-1]
	return col, alias + variable(col.Name), nil
}

func (t Task) role(n int, numeric bool) (string, error) {
	col, expr, err := t.field(n)
	if err != nil {
		return "", err
	}
	if numeric && !col.Numeric {
		return "", ErrNumeric
	}
	return expr, nil
}

func (t Task) names(numeric bool) ([]string, error) {
	var names []string
	seen := make(map[string]bool)
	for _, i := range t.Columns {
		col, expr, err := t.field(i)
		if err != nil || seen[strings.ToUpper(col.Name)] {
			return nil, ErrColumn
		}
		if numeric && !col.Numeric {
			return nil, ErrNumeric
		}
		names = append(names, expr)
		seen[strings.ToUpper(col.Name)] = true
	}
	return names, nil
}

// Check the same source and destination names when previewing, validating
// and running a task, even when a validation program will omit the target.
func (t Task) tables() (src, out string, err error) {
	if t.Mode != "import" {
		if src, err = tableName(t.Source.Name, false); err != nil {
			return "", "", err
		}
	}
	if t.Mode == "sort" || t.Mode == "import" || t.Mode == "query" && t.Target != "" {
		if out, err = tableName(t.Target, true); err != nil {
			return "", "", err
		}
		if t.conflictsWithInput(t.Target) {
			return "", "", ErrTarget
		}
	}
	return src, out, nil
}

func (t Task) conflictsWithInput(target string) bool {
	if strings.EqualFold(target, strings.TrimRight(t.Source.Name, " ")) {
		return true
	}
	if t.Join.Kind == "" {
		return false
	}
	if strings.EqualFold(target, strings.TrimRight(t.Join.Table.Name, " ")) {
		return true
	}
	for _, step := range t.Join.More {
		if strings.EqualFold(target, strings.TrimRight(step.Table.Name, " ")) {
			return true
		}
	}
	return false
}

// Build returns no partial program on validation failure.
func (t Task) Build() (string, error) {
	src, out, err := t.tables()
	if err != nil {
		return "", err
	}
	if len(t.Computed) > 0 && t.Mode != "query" {
		return "", ErrTask
	}
	var file string
	if t.Mode == "import" || t.Mode == "export" {
		if file, err = csvFile(t.File); err != nil {
			return "", err
		}
	}
	switch t.Mode {
	case "import":
		return fmt.Sprintf("proc import datafile=%s\n    out=%s dbms=csv replace;\n  getnames=yes;\n  guessingrows=max;\nrun;\n", file, out), nil
	case "export":
		return fmt.Sprintf("proc export data=%s\n    outfile=%s dbms=csv replace;\n  putnames=yes;\nrun;\n", src, file), nil
	case "contents":
		return fmt.Sprintf("proc contents data=%s varnum;\nrun;\n", src), nil
	case "query":
		return t.sql(src, out, false)
	}
	where, err := t.where()
	if err != nil {
		return "", err
	}
	if where != "" {
		where = "  where " + where + ";\n"
	}
	switch t.Mode {
	case "sort":
		if len(t.Sort) == 0 {
			return "", ErrColumn
		}
		order, err := t.order("")
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("proc sort data=%s out=%s;\n%s  by %s;\nrun;\n", src, out, where, order), nil
	case "chart":
		return t.plot(src, where)
	case "frequency":
		x, err := t.role(t.X, false)
		if err != nil {
			return "", err
		}
		if t.Group != 0 {
			y, err := t.role(t.Group, false)
			if err != nil || x == y {
				return "", ErrColumn
			}
			x = y + " * " + x
		}
		if t.Missing {
			x += " / missing"
		}
		return fmt.Sprintf("proc freq data=%s;\n%s  tables %s;\nrun;\n", src, where, x), nil
	case "summary", "correlation", "regression":
		vars, err := t.names(true)
		if err != nil {
			return "", err
		}
		names := strings.Join(vars, " ")
		switch t.Mode {
		case "summary":
			if t.Group != 0 {
				group, err := t.role(t.Group, false)
				if err != nil {
					return "", err
				}
				where += "  class " + group + ";\n"
			}
			if names != "" {
				where += "  var " + names + ";\n"
			}
			return fmt.Sprintf("proc means data=%s n nmiss mean std min median max;\n%srun;\n", src, where), nil
		case "correlation":
			if len(vars) < 2 {
				return "", ErrColumn
			}
			return fmt.Sprintf("proc corr data=%s pearson spearman;\n%s  var %s;\nrun;\n", src, where, names), nil
		default:
			y, err := t.role(t.Y, true)
			if err != nil {
				return "", err
			}
			if len(vars) == 0 {
				return "", ErrColumn
			}
			for _, x := range vars {
				if y == x {
					return "", ErrColumn
				}
			}
			return fmt.Sprintf("proc reg data=%s;\n%s  model %s = %s;\nrun;\nquit;\n", src, where, y, names), nil
		}
	}
	return "", ErrTask
}

func (t Task) plot(src, where string) (string, error) {
	x, err := t.role(t.X, t.Chart != "bar")
	if err != nil {
		return "", err
	}
	var stmt string
	switch t.Chart {
	case "bar":
		stmt = "vbar " + x
	case "histogram":
		stmt = "histogram " + x
	case "scatter", "line":
		y, err := t.role(t.Y, true)
		if err != nil {
			return "", err
		}
		if x == y {
			return "", ErrColumn
		}
		verb := "scatter"
		if t.Chart == "line" {
			verb = "series"
		}
		stmt = verb + " x=" + x + " y=" + y
	default:
		return "", ErrTask
	}
	if t.Group != 0 {
		group, err := t.role(t.Group, false)
		if err != nil {
			return "", err
		}
		stmt += " / group=" + group
	}
	return fmt.Sprintf("proc sgplot data=%s;\n%s  %s;\nrun;\n", src, where, stmt), nil
}
