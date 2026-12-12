package sascode

import (
	"regexp"
	"strconv"
	"strings"
)

var decimal = regexp.MustCompile("^[+-]?(?:[0-9]+(?:[.][0-9]*)?|[.][0-9]+)(?:[eE][+-]?[0-9]+)?$")

func (t Task) predicate(f Filter) (string, error) {
	col, x, err := t.field(f.Column)
	if err != nil {
		return "", err
	}
	switch f.Op {
	case "missing":
		return "missing(" + x + ")", nil
	case "present":
		return "not missing(" + x + ")", nil
	}
	if f.Op == "contains" && f.Value == "" {
		return "not missing(" + x + ")", nil
	}
	if !text(f.Value, 512) || f.Value == "" {
		return "", ErrFilter
	}
	value := literal(f.Value)
	if f.Op == "contains" {
		// Test missingness on the original field. BEST32. turns missing
		// numeric values into searchable text such as ".".
		formatted := x
		if col.Numeric {
			formatted = "strip(put(" + x + ", best32.))"
		}
		return "(not missing(" + x + ") and index(upcase(" + formatted + "), upcase(" + value + ")) > 0)", nil
	}
	op := map[string]string{"eq": "=", "ne": "ne", "lt": "<", "le": "<=", "gt": ">", "ge": ">="}[f.Op]
	if op == "" {
		return "", ErrFilter
	}
	if col.Numeric {
		value = strings.TrimSpace(f.Value)
		if !decimal.MatchString(value) {
			return "", ErrFilter
		}
		if _, err := strconv.ParseFloat(value, 64); err != nil {
			return "", ErrFilter
		}
	}
	return "(not missing(" + x + ") and " + x + " " + op + " " + value + ")", nil
}

func (t Task) where() (string, error) {
	if len(t.Filters) > 8 {
		return "", ErrFilter
	}
	clauses := make([]string, 0, len(t.Filters))
	for _, filter := range t.Filters {
		clause, err := t.predicate(filter)
		if err != nil {
			return "", err
		}
		clauses = append(clauses, clause)
	}
	return strings.Join(clauses, "\n    and "), nil
}

func (t Task) order(aggregate string) (string, error) {
	if len(t.Sort) > 4 {
		return "", ErrColumn
	}
	var terms []string
	seen := make(map[int]bool)
	for _, key := range t.Sort {
		if seen[key.Column] {
			return "", ErrColumn
		}
		seen[key.Column] = true
		var x string
		if aggregate != "" && key.Column == 0 {
			x = "calculated " + aggregate
		} else {
			if aggregate != "" && key.Column != t.Group {
				return "", ErrColumn
			}
			var err error
			x, err = t.role(key.Column, false)
			if err != nil {
				return "", err
			}
		}
		if key.Descending {
			if t.Mode == "sort" {
				x = "descending " + x
			} else {
				x += " desc"
			}
		}
		terms = append(terms, x)
	}
	if t.Mode == "sort" {
		return strings.Join(terms, " "), nil
	}
	return strings.Join(terms, ", "), nil
}

const MaxJoinKeys = 8

func (t Task) join() (string, error) {
	j := t.Join
	if j.Kind == "" && len(j.Additional) == 0 {
		return "", nil
	}
	if j.Kind != "left" && j.Kind != "inner" || len(j.Additional) >= MaxJoinKeys {
		return "", ErrJoin
	}
	name, err := tableName(j.Table.Name, false)
	if err != nil {
		return "", ErrJoin
	}
	seen := make(map[int]bool)
	pairs := make([]string, 0, len(j.Additional)+1)
	for _, k := range append([]JoinKey{{Left: j.Left, Right: j.Right}}, j.Additional...) {
		if k.Left < 1 || k.Left > len(t.Source.Columns) || k.Right < 1 || k.Right > len(j.Table.Columns) {
			return "", ErrJoin
		}
		rightIndex := len(t.Source.Columns) + k.Right
		if seen[k.Left] || seen[rightIndex] {
			return "", ErrJoin
		}
		left, x, err := t.field(k.Left)
		if err != nil {
			return "", ErrJoin
		}
		right, y, err := t.field(rightIndex)
		if err != nil || left.Numeric != right.Numeric {
			return "", ErrJoin
		}
		seen[k.Left], seen[rightIndex] = true, true
		pairs = append(pairs, x+" = "+y)
	}
	return "  " + j.Kind + " join " + name + " as b\n    on " + strings.Join(pairs, "\n   and "), nil
}

func (t Task) selection() (fields, group, alias string, err error) {
	if t.Aggregate == "" {
		fields, err = t.outputColumns()
		return fields, "", "", err
	}
	alias = "task_value"
	if t.Group != 0 {
		col, x, err := t.field(t.Group)
		if err != nil {
			return "", "", "", err
		}
		group = x
		output, name, err := outputField(x, col.Name, t.GroupAlias)
		if err != nil {
			return "", "", "", err
		}
		fields = output + ",\n         "
		if strings.EqualFold(name, alias) {
			alias = "task_result"
		}
		if t.ResultAlias != "" && strings.EqualFold(name, t.ResultAlias) {
			return "", "", "", ErrAlias
		}
	} else if t.GroupAlias != "" {
		return "", "", "", ErrAlias
	}
	if t.ResultAlias != "" {
		if !member.MatchString(t.ResultAlias) {
			return "", "", "", ErrAlias
		}
		alias = variable(t.ResultAlias)
	}
	switch t.Aggregate {
	case "count":
		fields += "count(*)"
	case "mean", "sum", "min", "max":
		measure, err := t.role(t.Measure, true)
		if err != nil {
			return "", "", "", err
		}
		// AVG has unambiguous aggregate semantics in PROC SQL.
		op := t.Aggregate
		if op == "mean" {
			op = "avg"
		}
		fields += op + "(" + measure + ")"
	default:
		return "", "", "", ErrTask
	}
	return fields + " as " + alias, group, alias, nil
}

// BuildValidation checks the structured query and asks PROC SQL to validate
// only its SELECT. Never rewrite an executable program or accept raw SQL.
func (t Task) BuildValidation() (string, error) {
	if t.Mode != "query" {
		return "", ErrTask
	}
	src, _, err := t.tables()
	if err != nil {
		return "", err
	}
	return t.sql(src, "", true)
}

func (t Task) sql(src, out string, validate bool) (string, error) {
	join, err := t.join()
	if err != nil {
		return "", err
	}
	fields, group, alias, err := t.selection()
	if err != nil {
		return "", err
	}
	where, err := t.where()
	if err != nil {
		return "", err
	}
	order, err := t.order(alias)
	if err != nil {
		return "", err
	}
	options, err := t.rowOptions(!validate && out == "")
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("proc sql" + options + ";\n  ")
	if validate {
		b.WriteString("validate ")
	} else if out != "" {
		b.WriteString("create table " + out + " as\n  ")
	}
	b.WriteString("select " + fields + "\n  from " + src + " as a")
	if join != "" {
		b.WriteString("\n" + join)
	}
	if where != "" {
		b.WriteString("\n  where " + where)
	}
	if group != "" {
		b.WriteString("\n  group by " + group)
	}
	if order != "" {
		b.WriteString("\n  order by " + order)
	}
	b.WriteString(";\nquit;\n")
	return b.String(), nil
}
