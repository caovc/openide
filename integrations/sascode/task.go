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

type Filter struct {
	Column    int
	Op, Value string
}

type SortKey struct {
	Column     int
	Descending bool
}

// JoinKey indexes columns within their own tables, starting at one.
type JoinKey struct{ Left, Right int }

// Join combines its original key and any additional pairs with AND.
type Join struct {
	Kind        string
	Table       Table
	Left, Right int
	Additional  []JoinKey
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
	Sort                  []SortKey
	Aggregate, Chart      string
	Group, Measure, X, Y  int
	Missing               bool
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

func (t Task) field(n int) (Column, string, error) {
	cols, alias := t.Source.Columns, ""
	if t.Mode == "query" {
		alias = "a."
		if n > len(cols) && t.Join.Kind != "" {
			n -= len(cols)
			cols, alias = t.Join.Table.Columns, "b."
		}
	}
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
		if strings.EqualFold(t.Target, strings.TrimRight(t.Source.Name, " ")) || t.Join.Kind != "" && strings.EqualFold(t.Target, strings.TrimRight(t.Join.Table.Name, " ")) {
			return "", "", ErrTarget
		}
	}
	return src, out, nil
}

// Build returns no partial program on validation failure.
func (t Task) Build() (string, error) {
	src, out, err := t.tables()
	if err != nil {
		return "", err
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
