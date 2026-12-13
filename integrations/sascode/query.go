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

// maxWherePredicates is the flat-list limit and the grouped-list limit.
// Nested groups count each leaf predicate toward the same limit.
const maxWherePredicates = 8

// maxGroupNest is how many parenthesized group levels a WHERE or ON group
// may contain. Four levels emit (((((A or B) and (C or D)) or (E and F)))).
// A further group is rejected. Shallower groups stay parenthesized the same way.
const maxGroupNest = 4

// where emits a flat filter list, parenthesized runs that share a group id,
// or parenthesized FilterGroups when those are set.
// A flat list with no group id keeps each connector in order and adds no
// group parentheses. PROC SQL evaluates AND before OR in that form.
// Filters that share a positive group id are one parenthesized group. Or
// inside the group is its connector. GroupOr joins that group to the
// previous clause. An ungrouped filter uses Or for the same join.
// FilterGroups, when set, replace that list. Each of those groups is
// parenthesized and uses one connector internally and one connector between
// groups. A group may instead contain groups, and a child group may contain
// three further levels of groups. Each of those levels is parenthesized and uses
// one connector of its own. The innermost groups hold predicates only. A
// further group is rejected.
func (t Task) where() (string, error) {
	if len(t.FilterGroups) > 0 {
		return t.whereGroups()
	}
	if len(t.Filters) > maxWherePredicates {
		return "", ErrFilter
	}
	if filtersHaveGroup(t.Filters) {
		return t.whereByGroup()
	}
	if len(t.Filters) > 0 && t.Filters[0].Or {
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

func filtersHaveGroup(filters []Filter) bool {
	for _, filter := range filters {
		if filter.Group != 0 || filter.GroupOr {
			return true
		}
	}
	return false
}

// whereTerm is one WHERE clause. A grouped term is parenthesized. or joins
// it to the previous term and is ignored on the first term. predOr[0] is
// unused; a later true flag ORs inside the parentheses.
type whereTerm struct {
	grouped bool
	or      bool
	texts   []string
	predOr  []bool
}

type filterSpan struct {
	start, end int
	grouped    bool
	or         bool
}

// filterGroupSpans splits a flat list into contiguous group-id runs.
// Group ids are 1 through 8, each id occurs once, and a run is one
// parenthesized term. Interior connectors are all AND or all OR. GroupOr
// is the same on every member and joins the term to the previous clause.
// A zero id is one ungrouped predicate and uses Or for that join.
func filterGroupSpans(filters []Filter) ([]filterSpan, error) {
	var spans []filterSpan
	seen := make(map[int]bool)
	for i := 0; i < len(filters); {
		filter := filters[i]
		if filter.Group < 0 || filter.Group > 8 {
			return nil, ErrFilter
		}
		if filter.Group == 0 {
			if filter.GroupOr || (len(spans) == 0 && filter.Or) {
				return nil, ErrFilter
			}
			spans = append(spans, filterSpan{start: i, end: i + 1, or: filter.Or})
			i++
			continue
		}
		if seen[filter.Group] {
			return nil, ErrFilter
		}
		seen[filter.Group] = true
		j := i
		for j+1 < len(filters) && filters[j+1].Group == filter.Group {
			j++
		}
		if filter.Or || (len(spans) == 0 && filter.GroupOr) {
			return nil, ErrFilter
		}
		if j > i {
			want := filters[i+1].Or
			for k := i + 1; k <= j; k++ {
				if filters[k].Or != want {
					return nil, ErrFilter
				}
			}
		}
		for k := i; k <= j; k++ {
			if filters[k].GroupOr != filter.GroupOr {
				return nil, ErrFilter
			}
		}
		spans = append(spans, filterSpan{start: i, end: j + 1, grouped: true, or: filter.GroupOr})
		i = j + 1
	}
	return spans, nil
}

func (t Task) whereByGroup() (string, error) {
	spans, err := filterGroupSpans(t.Filters)
	if err != nil {
		return "", err
	}
	terms := make([]whereTerm, len(spans))
	for i, span := range spans {
		term := whereTerm{
			grouped: span.grouped,
			or:      span.or,
			texts:   make([]string, span.end-span.start),
			predOr:  make([]bool, span.end-span.start),
		}
		for j := span.start; j < span.end; j++ {
			line, err := t.predicate(t.Filters[j])
			if err != nil {
				return "", err
			}
			term.texts[j-span.start] = line
			if j > span.start {
				term.predOr[j-span.start] = t.Filters[j].Or
			}
		}
		terms[i] = term
	}
	return writeFilterTerms(terms), nil
}

func writeFilterTerms(terms []whereTerm) string {
	var b strings.Builder
	for i, term := range terms {
		if i > 0 {
			b.WriteString("\n    ")
			if term.or {
				b.WriteString("or ")
			} else {
				b.WriteString("and ")
			}
		}
		if term.grouped {
			b.WriteByte('(')
		}
		for j, text := range term.texts {
			if j > 0 {
				b.WriteString("\n    ")
				if term.predOr[j] {
					b.WriteString("or ")
				} else {
					b.WriteString("and ")
				}
			}
			b.WriteString(text)
		}
		if term.grouped {
			b.WriteByte(')')
		}
	}
	return b.String()
}

func (t Task) whereGroups() (string, error) {
	if len(t.Filters) > 0 {
		return "", ErrFilter
	}
	if filterGroupsNest(t.FilterGroups) {
		return t.whereNested()
	}
	groupOr := make([]bool, len(t.FilterGroups))
	total := 0
	for i, g := range t.FilterGroups {
		groupOr[i] = g.Or
		ors := make([]bool, len(g.Predicates))
		for j, pred := range g.Predicates {
			ors[j] = pred.Or
		}
		if !oneConnector(ors) {
			return "", ErrFilter
		}
		total += len(g.Predicates)
		if total > maxWherePredicates {
			return "", ErrFilter
		}
	}
	if !oneConnector(groupOr) {
		return "", ErrFilter
	}
	texts := make([][]string, len(t.FilterGroups))
	predOr := make([][]bool, len(t.FilterGroups))
	for i, g := range t.FilterGroups {
		texts[i] = make([]string, len(g.Predicates))
		predOr[i] = make([]bool, len(g.Predicates))
		for j, pred := range g.Predicates {
			line, err := t.predicate(pred)
			if err != nil {
				return "", err
			}
			texts[i][j] = line
			predOr[i][j] = pred.Or
		}
	}
	return writeWhereGroups(texts, groupOr, predOr), nil
}

func filterGroupsNest(groups []FilterGroup) bool {
	for _, g := range groups {
		if len(g.Groups) > 0 {
			return true
		}
	}
	return false
}

func (t Task) whereNested() (string, error) {
	flags := make([]condNode, len(t.FilterGroups))
	for i, g := range t.FilterGroups {
		flags[i] = filterCondFlags(g)
	}
	if err := checkCondNodes(flags, maxWherePredicates, ErrFilter); err != nil {
		return "", err
	}
	nodes := make([]condNode, len(t.FilterGroups))
	for i, g := range t.FilterGroups {
		node, err := t.fillFilterNode(g)
		if err != nil {
			return "", err
		}
		nodes[i] = node
	}
	return writeNestedWhere(nodes), nil
}

func filterCondFlags(g FilterGroup) condNode {
	return filterGroupFlags(g, maxGroupNest)
}

func filterGroupFlags(g FilterGroup, levelsBelow int) condNode {
	node := condNode{or: g.Or}
	if len(g.Predicates) > 0 {
		node.predOr = make([]bool, len(g.Predicates))
		for i, pred := range g.Predicates {
			node.predOr[i] = pred.Or
		}
	}
	if len(g.Groups) == 0 {
		return node
	}
	if levelsBelow < 1 {
		node.kids = []condNode{{}}
		return node
	}
	node.kids = make([]condNode, len(g.Groups))
	for i, child := range g.Groups {
		node.kids[i] = filterGroupFlags(child, levelsBelow-1)
	}
	return node
}

func (t Task) fillFilterNode(g FilterGroup) (condNode, error) {
	return t.fillFilterDepth(g, maxGroupNest)
}

func (t Task) fillFilterDepth(g FilterGroup, levelsBelow int) (condNode, error) {
	if len(g.Groups) > 0 {
		if levelsBelow < 1 || len(g.Predicates) > 0 {
			return condNode{}, ErrFilter
		}
		node := condNode{or: g.Or, kids: make([]condNode, len(g.Groups))}
		for i, child := range g.Groups {
			kid, err := t.fillFilterDepth(child, levelsBelow-1)
			if err != nil {
				return condNode{}, err
			}
			node.kids[i] = kid
		}
		return node, nil
	}
	return t.fillFilterLeaves(g)
}

func (t Task) fillFilterLeaves(g FilterGroup) (condNode, error) {
	node := condNode{
		or:     g.Or,
		predOr: make([]bool, len(g.Predicates)),
		texts:  make([]string, len(g.Predicates)),
	}
	for j, pred := range g.Predicates {
		line, err := t.predicate(pred)
		if err != nil {
			return condNode{}, err
		}
		node.texts[j] = line
		node.predOr[j] = pred.Or
	}
	return node, nil
}

// oneConnector accepts a leading false and one repeated flag after it.
// An empty list, a dangling OR on the first item, or mixed flags are rejected.
func oneConnector(flags []bool) bool {
	if len(flags) == 0 || flags[0] {
		return false
	}
	if len(flags) < 2 {
		return true
	}
	for _, flag := range flags[2:] {
		if flag != flags[1] {
			return false
		}
	}
	return true
}

func writeWhereGroups(texts [][]string, groupOr []bool, predOr [][]bool) string {
	var b strings.Builder
	for i, preds := range texts {
		if i > 0 {
			b.WriteString("\n    ")
			if groupOr[i] {
				b.WriteString("or ")
			} else {
				b.WriteString("and ")
			}
		}
		b.WriteByte('(')
		for j, pred := range preds {
			if j > 0 {
				b.WriteString("\n    ")
				if predOr[i][j] {
					b.WriteString("or ")
				} else {
					b.WriteString("and ")
				}
			}
			b.WriteString(pred)
		}
		b.WriteByte(')')
	}
	return b.String()
}

// condNode is one parenthesized condition level. It holds predicate text or
// child nodes, never both. A child may hold three further levels of groups.
// The innermost groups hold predicates only.
type condNode struct {
	or     bool
	texts  []string
	predOr []bool
	kids   []condNode
}

// checkCondNodes accepts one connector on the list and inside each group.
// A group contains predicates or child groups. A child group may contain three
// further levels of predicate groups. An empty group, a deeper group, mixed
// contents, or a dangling OR on the first item of a level is rejected. The
// leaf total cannot exceed limit.
func checkCondNodes(nodes []condNode, limit int, fail error) error {
	ors := make([]bool, len(nodes))
	total := 0
	for i, node := range nodes {
		ors[i] = node.or
		n, err := checkCondNode(node, fail)
		if err != nil {
			return err
		}
		total += n
		if total > limit {
			return fail
		}
	}
	if !oneConnector(ors) {
		return fail
	}
	return nil
}

func checkCondNode(node condNode, fail error) (int, error) {
	return checkCondLevel(node, maxGroupNest, fail)
}

func checkCondLevel(node condNode, levelsBelow int, fail error) (int, error) {
	if len(node.predOr) > 0 && len(node.kids) > 0 {
		return 0, fail
	}
	if len(node.kids) == 0 {
		if !oneConnector(node.predOr) {
			return 0, fail
		}
		return len(node.predOr), nil
	}
	if levelsBelow < 1 {
		return 0, fail
	}
	kors := make([]bool, len(node.kids))
	total := 0
	for i, kid := range node.kids {
		n, err := checkCondLevel(kid, levelsBelow-1, fail)
		if err != nil {
			return 0, err
		}
		kors[i] = kid.or
		total += n
	}
	if !oneConnector(kors) {
		return 0, fail
	}
	return total, nil
}

func writeNestedWhere(nodes []condNode) string {
	var b strings.Builder
	for i, node := range nodes {
		if i > 0 {
			b.WriteString("\n    ")
			if node.or {
				b.WriteString("or ")
			} else {
				b.WriteString("and ")
			}
		}
		b.WriteString(writeWhereNode(node))
	}
	return b.String()
}

func writeWhereNode(node condNode) string {
	if len(node.kids) == 0 {
		return writeWhereGroups([][]string{node.texts}, []bool{false}, [][]bool{node.predOr})
	}
	var b strings.Builder
	b.WriteByte('(')
	for i, kid := range node.kids {
		if i > 0 {
			b.WriteString("\n    ")
			if kid.or {
				b.WriteString("or ")
			} else {
				b.WriteString("and ")
			}
		}
		b.WriteString(writeWhereNode(kid))
	}
	b.WriteByte(')')
	return b.String()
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
	if j.Kind == "" && len(j.Additional) == 0 && len(j.More) == 0 && j.Op == "" && len(j.OnGroups) == 0 {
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
// ors[0] must be false. This is the flat ON list: predicates are not parenthesized.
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
	if len(j.OnGroups) > 0 {
		if j.Left != 0 || j.Right != 0 || j.Op != "" || len(j.Additional) != 0 {
			return "", ErrJoin
		}
		on, err := t.onKeyGroups(j.OnGroups, len(j.Table.Columns))
		if err != nil {
			return "", err
		}
		return j.Kind + " join " + name + " as b" + on, nil
	}
	keys := append([]JoinKey{{Left: j.Left, Right: j.Right, Op: j.Op}}, j.Additional...)
	preds := make([]string, 0, len(keys))
	ors := make([]bool, 0, len(keys))
	seen := make(map[int]bool)
	for _, k := range keys {
		sql, err := t.joinKeySQL(k, len(j.Table.Columns), seen)
		if err != nil {
			return "", err
		}
		preds = append(preds, sql)
		ors = append(ors, k.Or)
	}
	on, err := joinOn(preds, ors)
	if err != nil {
		return "", err
	}
	return j.Kind + " join " + name + " as b" + on, nil
}

func (t Task) joinKeySQL(k JoinKey, partnerCols int, seen map[int]bool) (string, error) {
	if k.Left < 1 || k.Left > len(t.Source.Columns) || k.Right < 1 || k.Right > partnerCols {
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
	return x + " " + cmp + " " + y, nil
}

func (t Task) onKeyGroups(groups []JoinKeyGroup, partnerCols int) (string, error) {
	if keyGroupsNest(groups) {
		return t.onKeyGroupsNested(groups, partnerCols)
	}
	texts, predOr, groupOr, err := groupedFlags(len(groups), func(i int) (bool, []bool) {
		g := groups[i]
		ors := make([]bool, len(g.Keys))
		for j, key := range g.Keys {
			ors[j] = key.Or
		}
		return g.Or, ors
	}, MaxJoinKeys)
	if err != nil {
		return "", ErrJoin
	}
	seen := make(map[int]bool)
	for i, g := range groups {
		texts[i] = make([]string, len(g.Keys))
		for j, key := range g.Keys {
			sql, err := t.joinKeySQL(key, partnerCols, seen)
			if err != nil {
				return "", err
			}
			texts[i][j] = sql
			predOr[i][j] = key.Or
		}
	}
	return writeOnGroups(texts, groupOr, predOr), nil
}

func keyGroupsNest(groups []JoinKeyGroup) bool {
	for _, g := range groups {
		if len(g.Groups) > 0 {
			return true
		}
	}
	return false
}

func (t Task) onKeyGroupsNested(groups []JoinKeyGroup, partnerCols int) (string, error) {
	flags := make([]condNode, len(groups))
	for i, g := range groups {
		flags[i] = keyCondFlags(g)
	}
	if err := checkCondNodes(flags, MaxJoinKeys, ErrJoin); err != nil {
		return "", err
	}
	nodes := make([]condNode, len(groups))
	seen := make(map[int]bool)
	for i, g := range groups {
		node, err := t.fillKeyNode(g, partnerCols, seen)
		if err != nil {
			return "", err
		}
		nodes[i] = node
	}
	return writeOnNodes(nodes), nil
}

func keyCondFlags(g JoinKeyGroup) condNode {
	return keyGroupFlags(g, maxGroupNest)
}

func keyGroupFlags(g JoinKeyGroup, levelsBelow int) condNode {
	node := condNode{or: g.Or}
	if len(g.Keys) > 0 {
		node.predOr = make([]bool, len(g.Keys))
		for i, key := range g.Keys {
			node.predOr[i] = key.Or
		}
	}
	if len(g.Groups) == 0 {
		return node
	}
	if levelsBelow < 1 {
		node.kids = []condNode{{}}
		return node
	}
	node.kids = make([]condNode, len(g.Groups))
	for i, child := range g.Groups {
		node.kids[i] = keyGroupFlags(child, levelsBelow-1)
	}
	return node
}

func (t Task) fillKeyNode(g JoinKeyGroup, partnerCols int, seen map[int]bool) (condNode, error) {
	return t.fillKeyDepth(g, partnerCols, seen, maxGroupNest)
}

func (t Task) fillKeyDepth(g JoinKeyGroup, partnerCols int, seen map[int]bool, levelsBelow int) (condNode, error) {
	if len(g.Groups) > 0 {
		if levelsBelow < 1 || len(g.Keys) > 0 {
			return condNode{}, ErrJoin
		}
		node := condNode{or: g.Or, kids: make([]condNode, len(g.Groups))}
		for i, child := range g.Groups {
			kid, err := t.fillKeyDepth(child, partnerCols, seen, levelsBelow-1)
			if err != nil {
				return condNode{}, err
			}
			node.kids[i] = kid
		}
		return node, nil
	}
	return t.fillKeyLeaves(g, partnerCols, seen)
}

func (t Task) fillKeyLeaves(g JoinKeyGroup, partnerCols int, seen map[int]bool) (condNode, error) {
	node := condNode{
		or:     g.Or,
		predOr: make([]bool, len(g.Keys)),
		texts:  make([]string, len(g.Keys)),
	}
	for j, key := range g.Keys {
		sql, err := t.joinKeySQL(key, partnerCols, seen)
		if err != nil {
			return condNode{}, err
		}
		node.texts[j] = sql
		node.predOr[j] = key.Or
	}
	return node, nil
}

func (t Task) nextJoin(i int, step JoinStep) (string, error) {
	grouped := len(step.OnGroups) > 0
	if step.Kind != "left" && step.Kind != "inner" || len(step.Table.Columns) == 0 || (grouped && len(step.On) != 0) {
		return "", ErrJoin
	}
	if !grouped && (len(step.On) == 0 || len(step.On) > MaxJoinKeys) {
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
	var on string
	if grouped {
		on, err = t.onPredGroups(step.OnGroups, prior, hi)
	} else {
		preds := make([]string, 0, len(step.On))
		ors := make([]bool, 0, len(step.On))
		for _, p := range step.On {
			sql, err := t.joinPredSQL(p, prior, hi)
			if err != nil {
				return "", err
			}
			preds = append(preds, sql)
			ors = append(ors, p.Or)
		}
		on, err = joinOn(preds, ors)
	}
	if err != nil {
		return "", err
	}
	return step.Kind + " join " + name + " as " + alias + on, nil
}

func (t Task) joinPredSQL(p JoinPred, prior, hi int) (string, error) {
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
	return x + " " + cmp + " " + y, nil
}

func (t Task) onPredGroups(groups []JoinPredGroup, prior, hi int) (string, error) {
	if predGroupsNest(groups) {
		return t.onPredGroupsNested(groups, prior, hi)
	}
	texts, predOr, groupOr, err := groupedFlags(len(groups), func(i int) (bool, []bool) {
		g := groups[i]
		ors := make([]bool, len(g.Predicates))
		for j, pred := range g.Predicates {
			ors[j] = pred.Or
		}
		return g.Or, ors
	}, MaxJoinKeys)
	if err != nil {
		return "", ErrJoin
	}
	for i, g := range groups {
		texts[i] = make([]string, len(g.Predicates))
		for j, pred := range g.Predicates {
			sql, err := t.joinPredSQL(pred, prior, hi)
			if err != nil {
				return "", err
			}
			texts[i][j] = sql
			predOr[i][j] = pred.Or
		}
	}
	return writeOnGroups(texts, groupOr, predOr), nil
}

func predGroupsNest(groups []JoinPredGroup) bool {
	for _, g := range groups {
		if len(g.Groups) > 0 {
			return true
		}
	}
	return false
}

func (t Task) onPredGroupsNested(groups []JoinPredGroup, prior, hi int) (string, error) {
	flags := make([]condNode, len(groups))
	for i, g := range groups {
		flags[i] = predCondFlags(g)
	}
	if err := checkCondNodes(flags, MaxJoinKeys, ErrJoin); err != nil {
		return "", err
	}
	nodes := make([]condNode, len(groups))
	for i, g := range groups {
		node, err := t.fillPredNode(g, prior, hi)
		if err != nil {
			return "", err
		}
		nodes[i] = node
	}
	return writeOnNodes(nodes), nil
}

func predCondFlags(g JoinPredGroup) condNode {
	return predGroupFlags(g, maxGroupNest)
}

func predGroupFlags(g JoinPredGroup, levelsBelow int) condNode {
	node := condNode{or: g.Or}
	if len(g.Predicates) > 0 {
		node.predOr = make([]bool, len(g.Predicates))
		for i, pred := range g.Predicates {
			node.predOr[i] = pred.Or
		}
	}
	if len(g.Groups) == 0 {
		return node
	}
	if levelsBelow < 1 {
		node.kids = []condNode{{}}
		return node
	}
	node.kids = make([]condNode, len(g.Groups))
	for i, child := range g.Groups {
		node.kids[i] = predGroupFlags(child, levelsBelow-1)
	}
	return node
}

func (t Task) fillPredNode(g JoinPredGroup, prior, hi int) (condNode, error) {
	return t.fillPredDepth(g, prior, hi, maxGroupNest)
}

func (t Task) fillPredDepth(g JoinPredGroup, prior, hi, levelsBelow int) (condNode, error) {
	if len(g.Groups) > 0 {
		if levelsBelow < 1 || len(g.Predicates) > 0 {
			return condNode{}, ErrJoin
		}
		node := condNode{or: g.Or, kids: make([]condNode, len(g.Groups))}
		for i, child := range g.Groups {
			kid, err := t.fillPredDepth(child, prior, hi, levelsBelow-1)
			if err != nil {
				return condNode{}, err
			}
			node.kids[i] = kid
		}
		return node, nil
	}
	return t.fillPredLeaves(g, prior, hi)
}

func (t Task) fillPredLeaves(g JoinPredGroup, prior, hi int) (condNode, error) {
	node := condNode{
		or:     g.Or,
		predOr: make([]bool, len(g.Predicates)),
		texts:  make([]string, len(g.Predicates)),
	}
	for j, pred := range g.Predicates {
		sql, err := t.joinPredSQL(pred, prior, hi)
		if err != nil {
			return condNode{}, err
		}
		node.texts[j] = sql
		node.predOr[j] = pred.Or
	}
	return node, nil
}

// groupedFlags checks one level of parenthesized ON groups. Each group must
// be non-empty, the first predicate and the first group cannot be a dangling
// OR, and every connector after the first must match. The predicate total
// cannot exceed limit. Returned text slots are empty; callers fill in the
// SQL. Nested groups use checkCondNodes instead.
func groupedFlags(n int, item func(int) (bool, []bool), limit int) ([][]string, [][]bool, []bool, error) {
	texts := make([][]string, n)
	predOr := make([][]bool, n)
	groupOr := make([]bool, n)
	total := 0
	for i := 0; i < n; i++ {
		or, ors := item(i)
		groupOr[i] = or
		predOr[i] = ors
		if !oneConnector(ors) {
			return nil, nil, nil, ErrJoin
		}
		total += len(ors)
		if total > limit {
			return nil, nil, nil, ErrJoin
		}
	}
	if !oneConnector(groupOr) {
		return nil, nil, nil, ErrJoin
	}
	return texts, predOr, groupOr, nil
}

func writeOnPredGroup(preds []string, predOr []bool) string {
	var b strings.Builder
	b.WriteByte('(')
	for j, pred := range preds {
		if j > 0 {
			if predOr[j] {
				b.WriteString("\n    or ")
			} else {
				b.WriteString("\n   and ")
			}
		}
		b.WriteString(pred)
	}
	b.WriteByte(')')
	return b.String()
}

func writeOnGroups(texts [][]string, groupOr []bool, predOr [][]bool) string {
	var b strings.Builder
	for i, preds := range texts {
		if i == 0 {
			b.WriteString("\n    on ")
		} else if groupOr[i] {
			b.WriteString("\n    or ")
		} else {
			b.WriteString("\n   and ")
		}
		b.WriteString(writeOnPredGroup(preds, predOr[i]))
	}
	return b.String()
}

func writeOnNodes(nodes []condNode) string {
	var b strings.Builder
	for i, node := range nodes {
		if i == 0 {
			b.WriteString("\n    on ")
		} else if node.or {
			b.WriteString("\n    or ")
		} else {
			b.WriteString("\n   and ")
		}
		b.WriteString(writeOnNode(node))
	}
	return b.String()
}

func writeOnNode(node condNode) string {
	if len(node.kids) == 0 {
		return writeOnPredGroup(node.texts, node.predOr)
	}
	var b strings.Builder
	b.WriteByte('(')
	for i, kid := range node.kids {
		if i > 0 {
			if kid.or {
				b.WriteString("\n    or ")
			} else {
				b.WriteString("\n   and ")
			}
		}
		b.WriteString(writeOnNode(kid))
	}
	b.WriteByte(')')
	return b.String()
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
	case e.Call != "":
		return t.callSQL(e, depth, nodes)
	case len(e.Whens) > 0 || e.Else != nil:
		return t.caseSQL(e, depth, nodes)
	case e.Op != "":
		if e.Column != 0 || e.Value != "" || e.Numeric || len(e.Args) != 2 || e.Call != "" || len(e.Whens) != 0 || e.Else != nil {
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
		if e.Value != "" || e.Numeric || len(e.Args) != 0 || e.Op != "" || e.Call != "" || len(e.Whens) != 0 || e.Else != nil {
			return "", false, ErrTask
		}
		col, sql, err := t.field(e.Column)
		if err != nil {
			return "", false, err
		}
		return sql, col.Numeric, nil
	case e.Value != "":
		if len(e.Args) != 0 || e.Column != 0 || e.Op != "" || e.Call != "" || len(e.Whens) != 0 || e.Else != nil {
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

// canonicalFn returns the SQL spelling of an allow-listed function.
// Caller spelling is never copied into the program.
// One-argument SUM, MEAN, COUNT, N and NMISS are PROC SQL summary
// functions. Two or more arguments use the SAS row function where SAS
// defines that form. COUNT also accepts the SAS character form of two or
// three character arguments. Every other name is rejected.
func canonicalFn(name string) (string, bool) {
	switch strings.ToLower(name) {
	case "sum":
		return "sum", true
	case "mean":
		return "mean", true
	case "count":
		return "count", true
	case "n":
		return "n", true
	case "nmiss":
		return "nmiss", true
	case "upcase":
		return "upcase", true
	case "lowcase":
		return "lowcase", true
	case "strip":
		return "strip", true
	case "substr":
		return "substr", true
	case "coalesce":
		return "coalesce", true
	case "ifn":
		return "ifn", true
	case "ifc":
		return "ifc", true
	default:
		return "", false
	}
}

func callArity(name string, n int) bool {
	switch name {
	case "sum", "mean", "n", "nmiss":
		return n >= 1 && n <= maxExprNodes
	case "count":
		return n >= 1 && n <= 3
	case "upcase", "lowcase", "strip":
		return n == 1
	case "substr":
		return n == 2 || n == 3
	case "coalesce":
		return n >= 2 && n <= maxExprNodes
	case "ifn", "ifc":
		return n == 3 || n == 4
	default:
		return false
	}
}

func needNumeric(numeric bool) error {
	if !numeric {
		return ErrNumeric
	}
	return nil
}

func needCharacter(numeric bool) error {
	if numeric {
		return ErrTask
	}
	return nil
}

func callResult(name string, numeric []bool) (bool, error) {
	switch name {
	case "sum", "mean", "ifn":
		for _, n := range numeric {
			if err := needNumeric(n); err != nil {
				return false, err
			}
		}
		return true, nil
	case "n", "nmiss":
		return true, nil
	case "count":
		if len(numeric) == 1 {
			return true, nil
		}
		for _, n := range numeric {
			if err := needCharacter(n); err != nil {
				return false, err
			}
		}
		return true, nil
	case "upcase", "lowcase", "strip":
		if err := needCharacter(numeric[0]); err != nil {
			return false, err
		}
		return false, nil
	case "substr":
		if err := needCharacter(numeric[0]); err != nil {
			return false, err
		}
		for _, n := range numeric[1:] {
			if err := needNumeric(n); err != nil {
				return false, err
			}
		}
		return false, nil
	case "coalesce":
		for _, n := range numeric[1:] {
			if n != numeric[0] {
				return false, ErrTask
			}
		}
		return numeric[0], nil
	case "ifc":
		if err := needNumeric(numeric[0]); err != nil {
			return false, err
		}
		for _, n := range numeric[1:] {
			if err := needCharacter(n); err != nil {
				return false, err
			}
		}
		return false, nil
	default:
		return false, ErrTask
	}
}

func (t Task) callSQL(e Expr, depth int, nodes *int) (string, bool, error) {
	if e.Op != "" || e.Column != 0 || e.Value != "" || e.Numeric || len(e.Whens) != 0 || e.Else != nil {
		return "", false, ErrTask
	}
	name, ok := canonicalFn(e.Call)
	if !ok || !callArity(name, len(e.Args)) {
		return "", false, ErrTask
	}
	args := make([]string, len(e.Args))
	numeric := make([]bool, len(e.Args))
	for i, arg := range e.Args {
		sql, num, err := t.exprSQL(arg, depth+1, nodes)
		if err != nil {
			return "", false, err
		}
		args[i], numeric[i] = sql, num
	}
	outNumeric, err := callResult(name, numeric)
	if err != nil {
		return "", false, err
	}
	return name + "(" + strings.Join(args, ", ") + ")", outNumeric, nil
}

func (t Task) caseSQL(e Expr, depth int, nodes *int) (string, bool, error) {
	if e.Op != "" || e.Call != "" || e.Column != 0 || e.Value != "" || e.Numeric || len(e.Args) != 0 || len(e.Whens) == 0 {
		return "", false, ErrTask
	}
	var b strings.Builder
	b.WriteString("(case")
	var resultNumeric bool
	for i, arm := range e.Whens {
		if arm.When.Or {
			return "", false, ErrTask
		}
		pred, err := t.predicate(arm.When)
		if err != nil {
			return "", false, err
		}
		result, numeric, err := t.exprSQL(arm.Then, depth+1, nodes)
		if err != nil {
			return "", false, err
		}
		if i == 0 {
			resultNumeric = numeric
			b.WriteString(" when ")
		} else if numeric != resultNumeric {
			return "", false, ErrTask
		} else {
			b.WriteString("\n      when ")
		}
		b.WriteString(pred)
		b.WriteString(" then ")
		b.WriteString(result)
	}
	if e.Else != nil {
		result, numeric, err := t.exprSQL(*e.Else, depth+1, nodes)
		if err != nil {
			return "", false, err
		}
		if numeric != resultNumeric {
			return "", false, ErrTask
		}
		b.WriteString("\n      else ")
		b.WriteString(result)
	}
	b.WriteString(" end)")
	return b.String(), resultNumeric, nil
}
