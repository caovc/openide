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

// where emits filters in order. Connectors are not grouped: PROC SQL
// evaluates AND before OR. Grouped conditions are not represented.
func (t Task) where() (string, error) {
	if len(t.Filters) > 8 || (len(t.Filters) > 0 && t.Filters[0].Or) {
		return "", ErrFilter
	}
	var b strings.Builder
	for i, filter := range t.Filters {
		clause, err := t.predicate(filter)
		if err != nil {
			return "", err
		}
		if i > 0 {
			b.WriteString("\n    ")
			if filter.Or {
				b.WriteString("or ")
			} else {
				b.WriteString("and ")
			}
		}
		b.WriteString(clause)
	}
	return b.String(), nil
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

// MaxJoinTables is the maximum number of tables in one FROM clause, including the source.
const MaxJoinTables = 8

func (t Task) join() (string, error) {
	j := t.Join
	if j.Kind == "" && len(j.Additional) == 0 && len(j.More) == 0 && j.Op == "" {
		return "", nil
	}
	if j.Kind != "left" && j.Kind != "inner" || len(j.Additional) >= MaxJoinKeys || len(j.More) > MaxJoinTables-2 {
		return "", ErrJoin
	}
	head, err := t.firstJoin(j)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("  ")
	b.WriteString(head)
	for i, step := range j.More {
		clause, err := t.nextJoin(i, step)
		if err != nil {
			return "", err
		}
		b.WriteString("\n  ")
		b.WriteString(clause)
	}
	return b.String(), nil
}

func comparison(op string) (string, error) {
	switch op {
	case "", "eq":
		return "=", nil
	case "ne":
		return "ne", nil
	case "lt":
		return "<", nil
	case "le":
		return "<=", nil
	case "gt":
		return ">", nil
	case "ge":
		return ">=", nil
	default:
		return "", ErrJoin
	}
}

func tableAlias(ordinal int) (string, error) {
	if ordinal < 0 || ordinal >= MaxJoinTables {
		return "", ErrJoin
	}
	return string(rune('a' + ordinal)), nil
}

// joinOn aligns "on", "and" and "or" so each predicate starts at the same column.
// ors[0] must be false: the first predicate has no connector, and conditions are not grouped.
func joinOn(preds []string, ors []bool) (string, error) {
	if len(preds) == 0 || len(preds) != len(ors) || len(preds) > MaxJoinKeys || ors[0] {
		return "", ErrJoin
	}
	var b strings.Builder
	b.WriteString("\n    on ")
	b.WriteString(preds[0])
	for i := 1; i < len(preds); i++ {
		if ors[i] {
			b.WriteString("\n    or ")
		} else {
			b.WriteString("\n   and ")
		}
		b.WriteString(preds[i])
	}
	return b.String(), nil
}

func (t Task) firstJoin(j Join) (string, error) {
	name, err := tableName(j.Table.Name, false)
	if err != nil {
		return "", ErrJoin
	}
	keys := append([]JoinKey{{Left: j.Left, Right: j.Right, Op: j.Op}}, j.Additional...)
	preds := make([]string, 0, len(keys))
	ors := make([]bool, 0, len(keys))
	seen := make(map[int]bool)
	for _, k := range keys {
		if k.Left < 1 || k.Left > len(t.Source.Columns) || k.Right < 1 || k.Right > len(j.Table.Columns) {
			return "", ErrJoin
		}
		cmp, err := comparison(k.Op)
		if err != nil {
			return "", err
		}
		rightIndex := len(t.Source.Columns) + k.Right
		// Repeated columns are rejected for equality only, so a range may cite
		// the same column in two inequalities. Equijoin rejection is unchanged.
		if cmp == "=" && (seen[k.Left] || seen[rightIndex]) {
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
		if cmp == "=" {
			seen[k.Left], seen[rightIndex] = true, true
		}
		preds = append(preds, x+" "+cmp+" "+y)
		ors = append(ors, k.Or)
	}
	on, err := joinOn(preds, ors)
	if err != nil {
		return "", err
	}
	return j.Kind + " join " + name + " as b" + on, nil
}

func (t Task) nextJoin(i int, step JoinStep) (string, error) {
	if step.Kind != "left" && step.Kind != "inner" || len(step.On) == 0 || len(step.On) > MaxJoinKeys || len(step.Table.Columns) == 0 {
		return "", ErrJoin
	}
	name, err := tableName(step.Table.Name, false)
	if err != nil {
		return "", ErrJoin
	}
	alias, err := tableAlias(i + 2)
	if err != nil {
		return "", err
	}
	prior := len(t.Source.Columns) + len(t.Join.Table.Columns)
	for n := 0; n < i; n++ {
		prior += len(t.Join.More[n].Table.Columns)
	}
	hi := prior + len(step.Table.Columns)
	preds := make([]string, 0, len(step.On))
	ors := make([]bool, 0, len(step.On))
	for _, p := range step.On {
		if p.Left < 1 || p.Right < 1 || p.Left > hi || p.Right > hi {
			return "", ErrJoin
		}
		if (p.Left > prior) == (p.Right > prior) {
			return "", ErrJoin
		}
		cmp, err := comparison(p.Op)
		if err != nil {
			return "", err
		}
		left, x, err := t.field(p.Left)
		if err != nil {
			return "", ErrJoin
		}
		right, y, err := t.field(p.Right)
		if err != nil || left.Numeric != right.Numeric {
			return "", ErrJoin
		}
		preds = append(preds, x+" "+cmp+" "+y)
		ors = append(ors, p.Or)
	}
	on, err := joinOn(preds, ors)
	if err != nil {
		return "", err
	}
	return step.Kind + " join " + name + " as " + alias + on, nil
}

func (t Task) selection() (fields, group, alias string, err error) {
	if t.Aggregate != "" && len(t.Computed) > 0 {
		return "", "", "", ErrTask
	}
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

const (
	maxComputedColumns = 16
	maxExprDepth       = 8
	maxExprNodes       = 32
)

func (t Task) appendComputed(names map[string]bool) ([]string, error) {
	if len(t.Computed) > maxComputedColumns {
		return nil, ErrTask
	}
	fields := make([]string, 0, len(t.Computed))
	for _, column := range t.Computed {
		if !member.MatchString(column.Alias) {
			return nil, ErrAlias
		}
		key := strings.ToUpper(column.Alias)
		if names[key] {
			return nil, ErrAlias
		}
		nodes := 0
		sql, _, err := t.exprSQL(column.Expr, 1, &nodes)
		if err != nil {
			return nil, err
		}
		names[key] = true
		fields = append(fields, sql+" as "+variable(column.Alias))
	}
	return fields, nil
}

func (t Task) exprSQL(e Expr, depth int, nodes *int) (string, bool, error) {
	if depth > maxExprDepth {
		return "", false, ErrTask
	}
	*nodes++
	if *nodes > maxExprNodes {
		return "", false, ErrTask
	}
	switch {
	case e.Op != "":
		if e.Column != 0 || e.Value != "" || e.Numeric || len(e.Args) != 2 {
			return "", false, ErrTask
		}
		symbol := map[string]string{"add": "+", "sub": "-", "mul": "*", "div": "/"}[e.Op]
		if symbol == "" {
			return "", false, ErrTask
		}
		left, leftNumeric, err := t.exprSQL(e.Args[0], depth+1, nodes)
		if err != nil {
			return "", false, err
		}
		right, rightNumeric, err := t.exprSQL(e.Args[1], depth+1, nodes)
		if err != nil {
			return "", false, err
		}
		if !leftNumeric || !rightNumeric {
			return "", false, ErrNumeric
		}
		return "(" + left + " " + symbol + " " + right + ")", true, nil
	case e.Column != 0:
		if e.Value != "" || e.Numeric || len(e.Args) != 0 {
			return "", false, ErrTask
		}
		col, sql, err := t.field(e.Column)
		if err != nil {
			return "", false, err
		}
		return sql, col.Numeric, nil
	case e.Value != "":
		if len(e.Args) != 0 {
			return "", false, ErrTask
		}
		if !text(e.Value, 512) {
			return "", false, ErrTask
		}
		if e.Numeric {
			value := strings.TrimSpace(e.Value)
			if !decimal.MatchString(value) {
				return "", false, ErrTask
			}
			if _, err := strconv.ParseFloat(value, 64); err != nil {
				return "", false, ErrTask
			}
			return value, true, nil
		}
		return literal(e.Value), false, nil
	default:
		return "", false, ErrTask
	}
}
