package sascode

import (
	"strconv"
	"strings"
	"testing"
)

func advancedQuery() Task {
	return Task{
		Mode: "query", Source: sales(), Target: "WORK.REPORT",
		Join: Join{Kind: "left", Left: 1, Right: 1, Additional: []JoinKey{{Left: 3, Right: 2}},
			Table: Table{Name: "REF.Rates", Columns: []Column{{"REGION", false}, {"units", true}, {"rate", true}}}},
		Columns: []int{1, 4, 6}, Aliases: []string{"", "store_region", "order"},
		InputRows: "250", OutputRows: "50",
		Filters: []Filter{{Column: 2, Op: "gt", Value: "3"}}, Sort: []SortKey{{Column: 6, Descending: true}},
	}
}

func TestQueryAdvancedJoinedOutput(t *testing.T) {
	q := advancedQuery()
	const selectSQL = "select a.'region'n,\n" +
		"         b.'REGION'n as 'store_region'n,\n" +
		"         b.'rate'n as 'order'n\n" +
		"  from WORK.'Sales'n as a\n" +
		"  left join REF.'Rates'n as b\n" +
		"    on a.'region'n = b.'REGION'n\n" +
		"   and a.'qty'n = b.'units'n\n" +
		"  where (not missing(a.'amount'n) and a.'amount'n > 3)\n" +
		"  order by b.'rate'n desc;\nquit;\n"
	const proc = "proc sql inobs=250 outobs=50;\n  "
	if code, err := q.Build(); err != nil || code != proc+"create table WORK.'REPORT'n as\n  "+selectSQL {
		t.Fatalf("execution %v\n%s", err, code)
	}
	if code, err := q.BuildValidation(); err != nil || code != proc+"validate "+selectSQL {
		t.Fatalf("validation %v\n%s", err, code)
	}
	q.Target = ""
	if code, err := q.Build(); err != nil || code != proc+selectSQL {
		t.Fatalf("display %v\n%s", err, code)
	}
	q.OutputRows = ""
	if code, err := q.Build(); err != nil || code != "proc sql inobs=250 outobs=100;\n  "+selectSQL {
		t.Fatalf("default display cap %v\n%s", err, code)
	}
}

func TestQueryAdvancedAggregateAliases(t *testing.T) {
	q := advancedQuery()
	q.Aggregate, q.Group, q.Measure = "sum", 4, 2
	q.GroupAlias, q.ResultAlias = "division", "revenue"
	q.Sort = []SortKey{{Column: 0, Descending: true}, {Column: 4}}
	for _, build := range []func() (string, error){q.Build, q.BuildValidation} {
		code, err := build()
		if err != nil || !strings.Contains(code, "select b.'REGION'n as 'division'n,\n         sum(a.'amount'n) as 'revenue'n") ||
			!strings.Contains(code, "group by b.'REGION'n\n  order by calculated 'revenue'n desc, b.'REGION'n;") {
			t.Fatalf("aggregate %v\n%s", err, code)
		}
	}
	q.GroupAlias, q.ResultAlias = "TASK_VALUE", ""
	if code, err := q.Build(); err != nil || !strings.Contains(code, ") as task_result") ||
		!strings.Contains(code, "order by calculated task_result desc") {
		t.Fatalf("default result collides with renamed group %v\n%s", err, code)
	}
}

func TestQueryAdvancedInvalidInput(t *testing.T) {
	reject := func(q Task, want error) {
		t.Helper()
		for _, build := range []func() (string, error){q.Build, q.BuildValidation} {
			if code, err := build(); err != want || code != "" {
				t.Fatalf("want %v, got %v with %q for %+v", want, err, code, q)
			}
		}
	}
	for _, v := range []string{"0", "2147483648", "-1", "+1", "01.5", "2e4", " 10", "９", "9\n", "2;quit;", "&n", "%let x=1", "00100000000"} {
		q := advancedQuery()
		q.InputRows = v
		reject(q, ErrLimit)
		q.InputRows, q.OutputRows = "", v
		reject(q, ErrLimit)
	}
	for _, name := range []string{"6bad", "a b", "naïve", "var\n", "end'", "x;quit;", "&x", "%put", strings.Repeat("a", 33)} {
		q := advancedQuery()
		q.Aliases[1] = name
		reject(q, ErrAlias)
		q.Aggregate, q.Group, q.GroupAlias = "count", 1, name
		q.Sort = nil
		reject(q, ErrAlias)
		q.GroupAlias, q.ResultAlias = "", name
		reject(q, ErrAlias)
	}
	q := advancedQuery()
	q.Aliases[1] = "REGION"
	reject(q, ErrAlias)
	q.Aliases = nil
	reject(q, ErrAlias)
	q.Aliases = []string{"x"}
	reject(q, ErrAlias)
	q.Columns, q.Aliases = []int{1, 1}, []string{"first", "second"}
	reject(q, ErrColumn)
	q.Aggregate, q.Group, q.GroupAlias, q.ResultAlias = "count", 1, "Sales", "SALES"
	reject(q, ErrAlias)
	q.Group = 0
	reject(q, ErrAlias)
	for _, k := range []JoinKey{{Left: 1, Right: 1}, {Left: 1, Right: 2}, {Left: 2, Right: 1}, {Left: 0, Right: 2}, {Left: 2, Right: 0}, {Left: -1, Right: 3}, {Left: 4, Right: 1}, {Left: 2, Right: 4}} {
		q := advancedQuery()
		q.Join.Additional[0] = k
		reject(q, ErrJoin)
	}
	q = advancedQuery()
	q.Join.Kind = ""
	reject(q, ErrJoin)
	q = advancedQuery()
	q.Join.Table.Name = "work.report "
	reject(q, ErrTarget)
}

func TestQueryAdvancedKeyAndLimitBoundaries(t *testing.T) {
	q := Task{Mode: "query", Source: Table{Name: "WORK.LEFT"}, Join: Join{Kind: "inner", Table: Table{Name: "WORK.RIGHT"}, Left: 1, Right: 1},
		InputRows: "1", OutputRows: "2147483647", Columns: []int{1}, Aliases: []string{strings.Repeat("A", 32)}}
	for i := 1; i <= MaxJoinKeys+1; i++ {
		col := Column{Name: string(rune('a' + i))}
		q.Source.Columns = append(q.Source.Columns, col)
		q.Join.Table.Columns = append(q.Join.Table.Columns, col)
		if i > 1 && i <= MaxJoinKeys {
			q.Join.Additional = append(q.Join.Additional, JoinKey{Left: i, Right: i})
		}
	}
	if code, err := q.Build(); err != nil || strings.Count(code, " = b.") != MaxJoinKeys || !strings.HasPrefix(code, "proc sql inobs=1 outobs=2147483647;") {
		t.Fatalf("valid boundary %v\n%s", err, code)
	}
	q.Join.Additional = append(q.Join.Additional, JoinKey{Left: MaxJoinKeys + 1, Right: MaxJoinKeys + 1})
	if code, err := q.BuildValidation(); err != ErrJoin || code != "" {
		t.Fatalf("too many keys %v\n%s", err, code)
	}
}

func threeTableQuery() Task {
	return Task{
		Mode: "query", Source: sales(), Target: "WORK.REPORT",
		Join: Join{
			Kind: "left", Op: "eq", Left: 1, Right: 1,
			Table: Table{Name: "REF.Rates", Columns: []Column{{"REGION", false}, {"units", true}, {"rate", true}}},
			More: []JoinStep{{
				Kind:  "inner",
				Table: Table{Name: "WORK.Targets", Columns: []Column{{"region", false}, {"floor", true}}},
				On:    []JoinPred{{Left: 4, Right: 7}},
			}},
		},
		Columns: []int{1, 6, 8},
		Filters: []Filter{{Column: 8, Op: "gt", Value: "10"}},
	}
}

func TestQueryThreeTables(t *testing.T) {
	const selectSQL = "select a.'region'n,\n" +
		"         b.'rate'n,\n" +
		"         c.'floor'n\n" +
		"  from WORK.'Sales'n as a\n" +
		"  left join REF.'Rates'n as b\n" +
		"    on a.'region'n = b.'REGION'n\n" +
		"  inner join WORK.'Targets'n as c\n" +
		"    on b.'REGION'n = c.'region'n\n" +
		"  where (not missing(c.'floor'n) and c.'floor'n > 10);\n" +
		"quit;\n"
	expectValidated(t, threeTableQuery(), "WORK.'REPORT'n", selectSQL)

	q := threeTableQuery()
	q.Target = "work.targets"
	expectErr(t, q, ErrTarget)
	q = threeTableQuery()
	q.Join.More[0].On = []JoinPred{{Left: 1, Right: 4}}
	expectErr(t, q, ErrJoin)
	q = threeTableQuery()
	q.Join.More[0].On = []JoinPred{{Left: 7, Right: 8}}
	expectErr(t, q, ErrJoin)
	q = threeTableQuery()
	q.Join.More[0].On[0].Or = true
	expectErr(t, q, ErrJoin)
	q = threeTableQuery()
	q.Join.More[0].Kind = "full"
	expectErr(t, q, ErrJoin)
}

func computedQuery() Task {
	return Task{
		Mode: "query", Source: sales(), Target: "WORK.REPORT",
		Join:    Join{Kind: "inner", Left: 1, Right: 1, Table: Table{Name: "REF.Rates", Columns: []Column{{"region", false}, {"rate", true}}}},
		Columns: []int{1},
		Computed: []Computed{{
			Alias: "revenue",
			Expr: Expr{Op: "mul", Args: []Expr{
				{Column: 2},
				{Op: "add", Args: []Expr{{Column: 5}, {Value: "1", Numeric: true}}},
			}},
		}},
	}
}

func TestQueryComputedColumn(t *testing.T) {
	const selectSQL = "select a.'region'n,\n" +
		"         (a.'amount'n * (b.'rate'n + 1)) as 'revenue'n\n" +
		"  from WORK.'Sales'n as a\n" +
		"  inner join REF.'Rates'n as b\n" +
		"    on a.'region'n = b.'region'n;\n" +
		"quit;\n"
	expectValidated(t, computedQuery(), "WORK.'REPORT'n", selectSQL)

	quoted := Task{
		Mode: "query", Target: "WORK.LABEL",
		Source:   Table{Name: "WORK.Sales", Columns: []Column{{"note", false}}},
		Computed: []Computed{{Alias: "label", Expr: Expr{Value: "a'; quit; %put &x;"}}},
	}
	expectValidated(t, quoted, "WORK.'LABEL'n",
		"select 'a''; quit; %put &x;' as 'label'n\n  from WORK.'Sales'n as a;\nquit;\n")

	for _, tc := range []struct{ op, symbol string }{
		{"add", "+"}, {"sub", "-"}, {"mul", "*"}, {"div", "/"},
	} {
		q := Task{
			Mode: "query", Source: sales(), Target: "WORK.REPORT",
			Computed: []Computed{{Alias: "value", Expr: Expr{Op: tc.op, Args: []Expr{
				{Column: 2}, {Value: "2", Numeric: true},
			}}}},
		}
		snippet := "(a.'amount'n " + tc.symbol + " 2) as 'value'n"
		code, err := q.Build()
		if err != nil || !strings.Contains(code, snippet) || !strings.Contains(code, "create table WORK.'REPORT'n") {
			t.Fatalf("%s execution %v\n%s", tc.op, err, code)
		}
		code, err = q.BuildValidation()
		if err != nil || !strings.Contains(code, "validate select "+snippet) || strings.Contains(code, "create table") {
			t.Fatalf("%s validation %v\n%s", tc.op, err, code)
		}
	}

	plain := Task{Mode: "query", Source: sales(), Target: "WORK.REPORT"}
	if code, err := plain.Build(); err != nil || !strings.Contains(code, "select a.*\n") {
		t.Fatalf("star %v\n%s", err, code)
	}

	q := computedQuery()
	q.Computed[0].Alias = "REGION"
	expectErr(t, q, ErrAlias)
	q = computedQuery()
	q.Computed[0].Alias = "1bad"
	expectErr(t, q, ErrAlias)
	q = computedQuery()
	q.Computed[0].Expr = Expr{Op: "mul", Args: []Expr{{Column: 1}, {Column: 2}}}
	expectErr(t, q, ErrNumeric)
	q = computedQuery()
	q.Computed[0].Expr = Expr{Op: "*;quit;", Args: []Expr{{Column: 2}, {Column: 2}}}
	expectErr(t, q, ErrTask)
	q = computedQuery()
	q.Computed[0].Expr = Expr{Value: "1;quit;", Numeric: true}
	expectErr(t, q, ErrTask)
	q = computedQuery()
	q.Aggregate, q.Measure = "sum", 2
	expectErr(t, q, ErrTask)
	expectErr(t, Task{Mode: "summary", Source: sales(), Computed: []Computed{{Alias: "value", Expr: Expr{Column: 2}}}}, ErrTask)

	q = computedQuery()
	expr := Expr{Column: 2}
	for i := 0; i < maxExprDepth; i++ {
		expr = Expr{Op: "add", Args: []Expr{expr, {Value: "1", Numeric: true}}}
	}
	q.Computed[0].Expr = expr
	expectErr(t, q, ErrTask)

	var bushy func(int) Expr
	bushy = func(depth int) Expr {
		if depth == 0 {
			return Expr{Value: "1", Numeric: true}
		}
		return Expr{Op: "add", Args: []Expr{bushy(depth - 1), bushy(depth - 1)}}
	}
	q = computedQuery()
	q.Computed[0].Expr = bushy(5)
	expectErr(t, q, ErrTask)

	q = computedQuery()
	q.Computed = nil
	for i := 0; i < maxComputedColumns+1; i++ {
		q.Computed = append(q.Computed, Computed{Alias: "c" + strconv.Itoa(i), Expr: Expr{Column: 2}})
	}
	expectErr(t, q, ErrTask)
}

func functionQuery() Task {
	return Task{
		Mode: "query", Source: sales(), Target: "WORK.REPORT", Columns: []int{1},
		Computed: []Computed{
			{Alias: "folded", Expr: Expr{Call: "UpCase", Args: []Expr{
				{Call: "lowcase", Args: []Expr{{Call: "STRIP", Args: []Expr{{Column: 1}}}}},
			}}},
			{Alias: "total", Expr: Expr{Call: "SUM", Args: []Expr{
				{Column: 2}, {Column: 3}, {Value: "1.5", Numeric: true},
			}}},
			{Alias: "average", Expr: Expr{Call: "mean", Args: []Expr{{Column: 2}, {Column: 3}}}},
			{Alias: "nvalues", Expr: Expr{Call: "count", Args: []Expr{{Column: 2}}}},
			{Alias: "hits", Expr: Expr{Call: "COUNT", Args: []Expr{{Column: 1}, {Value: "E"}}}},
			{Alias: "filled", Expr: Expr{Call: "n", Args: []Expr{{Column: 1}, {Column: 2}}}},
			{Alias: "blankn", Expr: Expr{Call: "nmiss", Args: []Expr{{Column: 2}}}},
			{Alias: "prefix", Expr: Expr{Call: "substr", Args: []Expr{
				{Column: 1}, {Value: "1", Numeric: true}, {Value: "2", Numeric: true},
			}}},
			{Alias: "place", Expr: Expr{Call: "coalesce", Args: []Expr{{Column: 1}, {Value: "NA"}}}},
			{Alias: "scaled", Expr: Expr{Call: "ifn", Args: []Expr{
				{Column: 2}, {Column: 3}, {Value: "0", Numeric: true},
			}}},
			{Alias: "tag", Expr: Expr{Call: "ifc", Args: []Expr{
				{Column: 2}, {Column: 1}, {Value: "none"},
			}}},
			{Alias: "shifted", Expr: Expr{Op: "add", Args: []Expr{
				{Call: "sum", Args: []Expr{{Column: 2}, {Column: 3}}},
				{Value: "1", Numeric: true},
			}}},
		},
	}
}

func TestQueryComputedFunction(t *testing.T) {
	const selectSQL = "select a.'region'n,\n" +
		"         upcase(lowcase(strip(a.'region'n))) as 'folded'n,\n" +
		"         sum(a.'amount'n, a.'qty'n, 1.5) as 'total'n,\n" +
		"         mean(a.'amount'n, a.'qty'n) as 'average'n,\n" +
		"         count(a.'amount'n) as 'nvalues'n,\n" +
		"         count(a.'region'n, 'E') as 'hits'n,\n" +
		"         n(a.'region'n, a.'amount'n) as 'filled'n,\n" +
		"         nmiss(a.'amount'n) as 'blankn'n,\n" +
		"         substr(a.'region'n, 1, 2) as 'prefix'n,\n" +
		"         coalesce(a.'region'n, 'NA') as 'place'n,\n" +
		"         ifn(a.'amount'n, a.'qty'n, 0) as 'scaled'n,\n" +
		"         ifc(a.'amount'n, a.'region'n, 'none') as 'tag'n,\n" +
		"         (sum(a.'amount'n, a.'qty'n) + 1) as 'shifted'n\n" +
		"  from WORK.'Sales'n as a;\n" +
		"quit;\n"
	expectValidated(t, functionQuery(), "WORK.'REPORT'n", selectSQL)

	quoted := Task{
		Mode: "query", Target: "WORK.LABEL",
		Source: Table{Name: "WORK.Sales", Columns: []Column{{"note", false}}},
		Computed: []Computed{{Alias: "label", Expr: Expr{Call: "coalesce", Args: []Expr{
			{Column: 1}, {Value: "a'; quit; %put &x;"},
		}}}},
	}
	expectValidated(t, quoted, "WORK.'LABEL'n",
		"select coalesce(a.'note'n, 'a''; quit; %put &x;') as 'label'n\n  from WORK.'Sales'n as a;\nquit;\n")

	for _, tc := range []struct {
		expr Expr
		want string
	}{
		{Expr{Call: "mean", Args: []Expr{{Column: 2}}}, "mean(a.'amount'n)"},
		{Expr{Call: "substr", Args: []Expr{{Column: 1}, {Value: "1", Numeric: true}}}, "substr(a.'region'n, 1)"},
		{Expr{Call: "count", Args: []Expr{{Column: 1}, {Value: "e"}, {Value: "i"}}}, "count(a.'region'n, 'e', 'i')"},
		{Expr{Call: "ifn", Args: []Expr{{Column: 2}, {Column: 3}, {Value: "0", Numeric: true}, {Value: "1", Numeric: true}}}, "ifn(a.'amount'n, a.'qty'n, 0, 1)"},
		{Expr{Call: "ifc", Args: []Expr{{Column: 2}, {Column: 1}, {Value: "none"}, {Value: "miss"}}}, "ifc(a.'amount'n, a.'region'n, 'none', 'miss')"},
	} {
		q := Task{Mode: "query", Source: sales(), Target: "WORK.REPORT", Computed: []Computed{{Alias: "value", Expr: tc.expr}}}
		code, err := q.Build()
		if err != nil || !strings.Contains(code, tc.want) || !strings.Contains(code, "create table WORK.'REPORT'n") {
			t.Fatalf("shape %s: %v\n%s", tc.want, err, code)
		}
		code, err = q.BuildValidation()
		if err != nil || !strings.Contains(code, "validate select "+tc.want) || strings.Contains(code, "create table") {
			t.Fatalf("shape validation %s: %v\n%s", tc.want, err, code)
		}
	}
}

func TestQueryComputedFunctionRejects(t *testing.T) {
	bad := func(expr Expr, want error) {
		t.Helper()
		expectErr(t, Task{
			Mode: "query", Source: sales(), Target: "WORK.REPORT",
			Computed: []Computed{{Alias: "value", Expr: expr}},
		}, want)
	}
	num := Expr{Column: 2}
	ch := Expr{Column: 1}
	one := Expr{Value: "1", Numeric: true}
	for _, name := range []string{"put", "avg", "min", "max", "lower", "cats", "sum); quit; %put &x; (", " SUM", "sum "} {
		bad(Expr{Call: name, Args: []Expr{num}}, ErrTask)
	}
	bad(Expr{Call: "sum"}, ErrTask)
	bad(Expr{Call: "sum", Args: []Expr{ch}}, ErrNumeric)
	bad(Expr{Call: "upcase", Args: []Expr{num}}, ErrTask)
	bad(Expr{Call: "upcase", Args: []Expr{ch, ch}}, ErrTask)
	bad(Expr{Call: "substr", Args: []Expr{ch}}, ErrTask)
	bad(Expr{Call: "substr", Args: []Expr{num, one}}, ErrTask)
	bad(Expr{Call: "substr", Args: []Expr{ch, ch}}, ErrNumeric)
	bad(Expr{Call: "coalesce", Args: []Expr{ch}}, ErrTask)
	bad(Expr{Call: "coalesce", Args: []Expr{ch, num}}, ErrTask)
	bad(Expr{Call: "ifn", Args: []Expr{num, num}}, ErrTask)
	bad(Expr{Call: "ifn", Args: []Expr{num, ch, num}}, ErrNumeric)
	bad(Expr{Call: "ifc", Args: []Expr{ch, ch, ch}}, ErrNumeric)
	bad(Expr{Call: "ifc", Args: []Expr{num, num, ch}}, ErrTask)
	bad(Expr{Call: "count", Args: []Expr{num, num}}, ErrTask)
	bad(Expr{Call: "count", Args: []Expr{ch, ch, ch, ch}}, ErrTask)
	bad(Expr{Call: "sum", Op: "add", Args: []Expr{num, num}}, ErrTask)
	bad(Expr{Call: "sum", Column: 2}, ErrTask)
	bad(Expr{Call: "sum", Args: []Expr{{Value: "1;quit;", Numeric: true}}}, ErrTask)

	q := functionQuery()
	expr := Expr{Column: 2}
	for i := 0; i < maxExprDepth; i++ {
		expr = Expr{Call: "sum", Args: []Expr{expr, {Value: "1", Numeric: true}}}
	}
	q.Computed = []Computed{{Alias: "value", Expr: expr}}
	expectErr(t, q, ErrTask)

	var bushy func(int) Expr
	bushy = func(depth int) Expr {
		if depth == 0 {
			return Expr{Value: "1", Numeric: true}
		}
		return Expr{Call: "sum", Args: []Expr{bushy(depth - 1), bushy(depth - 1)}}
	}
	q.Computed[0].Expr = bushy(5)
	expectErr(t, q, ErrTask)
}

func caseQuery() Task {
	return Task{
		Mode: "query", Source: sales(), Target: "WORK.REPORT", Columns: []int{1},
		Computed: []Computed{
			{Alias: "band", Expr: Expr{
				Whens: []CaseWhen{
					{When: Filter{Column: 1, Op: "eq", Value: "EAST"}, Then: Expr{Column: 2}},
					{When: Filter{Column: 2, Op: "gt", Value: "10"}, Then: Expr{Call: "mean", Args: []Expr{{Column: 2}, {Column: 3}}}},
				},
				Else: &Expr{Call: "sum", Args: []Expr{{Column: 3}, {Value: "1", Numeric: true}}},
			}},
			{Alias: "bonus", Expr: Expr{Op: "mul", Args: []Expr{
				{Whens: []CaseWhen{{
					When: Filter{Column: 1, Op: "eq", Value: "EAST"},
					Then: Expr{Value: "2", Numeric: true},
				}}, Else: &Expr{Value: "1", Numeric: true}},
				{Column: 2},
			}}},
		},
	}
}

func TestQueryComputedCase(t *testing.T) {
	const selectSQL = "select a.'region'n,\n" +
		"         (case when (not missing(a.'region'n) and a.'region'n = 'EAST') then a.'amount'n\n" +
		"      when (not missing(a.'amount'n) and a.'amount'n > 10) then mean(a.'amount'n, a.'qty'n)\n" +
		"      else sum(a.'qty'n, 1) end) as 'band'n,\n" +
		"         ((case when (not missing(a.'region'n) and a.'region'n = 'EAST') then 2\n" +
		"      else 1 end) * a.'amount'n) as 'bonus'n\n" +
		"  from WORK.'Sales'n as a;\n" +
		"quit;\n"
	expectValidated(t, caseQuery(), "WORK.'REPORT'n", selectSQL)

	quoted := Task{
		Mode: "query", Target: "WORK.LABEL",
		Source: Table{Name: "WORK.Sales", Columns: []Column{{"note", false}}},
		Computed: []Computed{{Alias: "band", Expr: Expr{
			Whens: []CaseWhen{{
				When: Filter{Column: 1, Op: "eq", Value: "a'; quit; %put &x;"},
				Then: Expr{Value: "yes"},
			}},
			Else: &Expr{Value: "a'; quit;"},
		}}},
	}
	expectValidated(t, quoted, "WORK.'LABEL'n",
		"select (case when (not missing(a.'note'n) and a.'note'n = 'a''; quit; %put &x;') then 'yes'\n"+
			"      else 'a''; quit;' end) as 'band'n\n  from WORK.'Sales'n as a;\nquit;\n")

	q := caseQuery()
	q.Computed = q.Computed[:1]
	q.Computed[0].Expr.Else = nil
	code, err := q.Build()
	want := "(case when (not missing(a.'region'n) and a.'region'n = 'EAST') then a.'amount'n\n" +
		"      when (not missing(a.'amount'n) and a.'amount'n > 10) then mean(a.'amount'n, a.'qty'n) end)"
	if err != nil || !strings.Contains(code, want) || strings.Contains(code, "else") {
		t.Fatalf("optional else %v\n%s", err, code)
	}

	for _, tc := range []struct{ op, value, want string }{
		{"contains", "E", "when (not missing(a.'region'n) and index(upcase(a.'region'n), upcase('E')) > 0) then 1"},
		{"missing", "", "when missing(a.'region'n) then 1"},
		{"present", "", "when not missing(a.'region'n) then 1"},
	} {
		arm := Task{
			Mode: "query", Source: sales(), Target: "WORK.REPORT",
			Computed: []Computed{{Alias: "band", Expr: Expr{
				Whens: []CaseWhen{{When: Filter{Column: 1, Op: tc.op, Value: tc.value}, Then: Expr{Value: "1", Numeric: true}}},
				Else:  &Expr{Value: "0", Numeric: true},
			}}},
		}
		code, err = arm.Build()
		if err != nil || !strings.Contains(code, tc.want) {
			t.Fatalf("predicate %s %v\n%s", tc.op, err, code)
		}
	}
}

func TestQueryComputedCaseRejects(t *testing.T) {
	bad := func(expr Expr, want error) {
		t.Helper()
		expectErr(t, Task{
			Mode: "query", Source: sales(), Target: "WORK.REPORT",
			Computed: []Computed{{Alias: "value", Expr: expr}},
		}, want)
	}
	east := Filter{Column: 1, Op: "eq", Value: "EAST"}
	num := Expr{Column: 2}
	ch := Expr{Column: 1}
	bad(Expr{Else: &num}, ErrTask)
	bad(Expr{Whens: []CaseWhen{{When: Filter{Column: 1, Op: "eq", Value: "EAST", Or: true}, Then: num}}}, ErrTask)
	bad(Expr{Whens: []CaseWhen{{When: east, Then: num}}, Else: &ch}, ErrTask)
	bad(Expr{Whens: []CaseWhen{{When: east, Then: num}, {When: east, Then: ch}}}, ErrTask)
	bad(Expr{Whens: []CaseWhen{{When: Filter{Column: 99, Op: "eq", Value: "EAST"}, Then: num}}}, ErrColumn)
	bad(Expr{Whens: []CaseWhen{{When: Filter{Column: 2, Op: "gt", Value: "1;quit;"}, Then: num}}}, ErrFilter)
	bad(Expr{Whens: []CaseWhen{{When: Filter{Column: 1, Op: "<>", Value: "EAST"}, Then: num}}}, ErrFilter)
	bad(Expr{Call: "sum", Whens: []CaseWhen{{When: east, Then: num}}, Args: []Expr{num}}, ErrTask)
	bad(Expr{Column: 2, Whens: []CaseWhen{{When: east, Then: num}}}, ErrTask)
	bad(Expr{Op: "add", Args: []Expr{
		{Whens: []CaseWhen{{When: east, Then: ch}}, Else: &ch},
		num,
	}}, ErrNumeric)

	q := caseQuery()
	expr := Expr{Column: 2}
	for i := 0; i < maxExprDepth; i++ {
		expr = Expr{Whens: []CaseWhen{{When: Filter{Column: 2, Op: "gt", Value: "0"}, Then: expr}}}
	}
	q.Computed = []Computed{{Alias: "value", Expr: expr}}
	expectErr(t, q, ErrTask)
}

func nonEquiQuery() Task {
	return Task{
		Mode: "query", Source: sales(), Target: "WORK.REPORT", Columns: []int{1, 2},
		Join: Join{
			Kind: "inner", Op: "ge", Left: 2, Right: 2,
			Additional: []JoinKey{{Left: 2, Right: 3, Op: "lt"}},
			Table:      Table{Name: "REF.Rates", Columns: []Column{{"region", false}, {"units", true}, {"rate", true}}},
		},
	}
}

func TestQueryNonEquijoin(t *testing.T) {
	const selectSQL = "select a.'region'n,\n" +
		"         a.'amount'n\n" +
		"  from WORK.'Sales'n as a\n" +
		"  inner join REF.'Rates'n as b\n" +
		"    on a.'amount'n >= b.'units'n\n" +
		"   and a.'amount'n < b.'rate'n;\n" +
		"quit;\n"
	expectValidated(t, nonEquiQuery(), "WORK.'REPORT'n", selectSQL)

	q := nonEquiQuery()
	q.Join.More = []JoinStep{{
		Kind:  "left",
		Table: Table{Name: "WORK.Bands", Columns: []Column{{"low", true}, {"high", true}}},
		On:    []JoinPred{{Left: 2, Right: 7, Op: "ge"}, {Left: 2, Right: 8, Op: "lt"}},
	}}
	code, err := q.Build()
	if err != nil || !strings.Contains(code, "left join WORK.'Bands'n as c\n    on a.'amount'n >= c.'low'n\n   and a.'amount'n < c.'high'n") {
		t.Fatalf("range on third table %v\n%s", err, code)
	}
	if code, err = q.BuildValidation(); err != nil || strings.Contains(code, "create table") || !strings.Contains(code, "c.'high'n") {
		t.Fatalf("range validation %v\n%s", err, code)
	}
	q.Join.More[0].Table.Columns[0].Numeric = false
	expectErr(t, q, ErrJoin)

	q = nonEquiQuery()
	q.Join.Left = 1
	expectErr(t, q, ErrJoin)
	q = nonEquiQuery()
	q.Join.Op = "<>"
	expectErr(t, q, ErrJoin)
	q = nonEquiQuery()
	q.Join.Additional[0].Op = "contains"
	expectErr(t, q, ErrJoin)
}

func TestQueryOrCondition(t *testing.T) {
	where := Task{
		Mode: "query", Source: sales(), Target: "WORK.REPORT", Columns: []int{1, 2},
		Filters: []Filter{
			{Column: 1, Op: "eq", Value: "EAST"},
			{Column: 1, Op: "eq", Value: "WEST", Or: true},
		},
	}
	const whereSQL = "select a.'region'n,\n" +
		"         a.'amount'n\n" +
		"  from WORK.'Sales'n as a\n" +
		"  where (not missing(a.'region'n) and a.'region'n = 'EAST')\n" +
		"    or (not missing(a.'region'n) and a.'region'n = 'WEST');\n" +
		"quit;\n"
	expectValidated(t, where, "WORK.'REPORT'n", whereSQL)

	joined := Task{
		Mode: "query", Source: sales(), Target: "WORK.REPORT", Columns: []int{1},
		Join: Join{
			Kind: "left", Left: 1, Right: 1,
			Additional: []JoinKey{{Left: 2, Right: 2, Op: "gt", Or: true}},
			Table:      Table{Name: "REF.Rates", Columns: []Column{{"region", false}, {"rate", true}}},
		},
	}
	const joinSQL = "select a.'region'n\n" +
		"  from WORK.'Sales'n as a\n" +
		"  left join REF.'Rates'n as b\n" +
		"    on a.'region'n = b.'region'n\n" +
		"    or a.'amount'n > b.'rate'n;\n" +
		"quit;\n"
	expectValidated(t, joined, "WORK.'REPORT'n", joinSQL)

	where.Filters[0].Or = true
	expectErr(t, where, ErrFilter)

	summary := Task{Mode: "summary", Source: sales(), Filters: []Filter{
		{Column: 1, Op: "eq", Value: "EAST"},
		{Column: 1, Op: "eq", Value: "WEST", Or: true},
	}}
	code, err := summary.Build()
	want := "where (not missing('region'n) and 'region'n = 'EAST')\n    or (not missing('region'n) and 'region'n = 'WEST');"
	if err != nil || !strings.Contains(code, want) {
		t.Fatalf("summary or %v\n%s", err, code)
	}
}

// GRID-035: one group id is one parenthesized run. Or is the connector
// inside that run. GroupOr joins the run to the previous clause. A flat
// list has no group parentheses, so AND binds before OR.
func TestQueryFilterGroupBindsOutsideAnd(t *testing.T) {
	demo := Table{Name: "WORK.DEMO", Columns: []Column{{"id", true}, {"group", false}, {"net", true}}}
	grouped := Task{
		Mode: "query", Source: demo, Target: "WORK.REPORT", Columns: []int{1},
		Filters: []Filter{
			{Column: 2, Op: "eq", Value: "A", Group: 1},
			{Column: 3, Op: "missing", Group: 1, Or: true},
			{Column: 1, Op: "le", Value: "12"},
		},
	}
	const groupedSQL = "select a.'id'n\n" +
		"  from WORK.'DEMO'n as a\n" +
		"  where ((not missing(a.'group'n) and a.'group'n = 'A')\n" +
		"    or missing(a.'net'n))\n" +
		"    and (not missing(a.'id'n) and a.'id'n <= 12);\n" +
		"quit;\n"
	expectValidated(t, grouped, "WORK.'REPORT'n", groupedSQL)

	flat := grouped
	flat.Filters = []Filter{
		{Column: 2, Op: "eq", Value: "A"},
		{Column: 3, Op: "missing", Or: true},
		{Column: 1, Op: "le", Value: "12"},
	}
	const flatSQL = "select a.'id'n\n" +
		"  from WORK.'DEMO'n as a\n" +
		"  where (not missing(a.'group'n) and a.'group'n = 'A')\n" +
		"    or missing(a.'net'n)\n" +
		"    and (not missing(a.'id'n) and a.'id'n <= 12);\n" +
		"quit;\n"
	expectValidated(t, flat, "WORK.'REPORT'n", flatSQL)

	joined := grouped
	joined.Filters = []Filter{
		{Column: 1, Op: "le", Value: "12"},
		{Column: 2, Op: "eq", Value: "A", Group: 1, GroupOr: true},
		{Column: 3, Op: "missing", Group: 1, Or: true, GroupOr: true},
	}
	const joinedSQL = "select a.'id'n\n" +
		"  from WORK.'DEMO'n as a\n" +
		"  where (not missing(a.'id'n) and a.'id'n <= 12)\n" +
		"    or ((not missing(a.'group'n) and a.'group'n = 'A')\n" +
		"    or missing(a.'net'n));\n" +
		"quit;\n"
	expectValidated(t, joined, "WORK.'REPORT'n", joinedSQL)

	split := grouped
	split.Filters = []Filter{
		{Column: 2, Op: "eq", Value: "A", Group: 1},
		{Column: 1, Op: "le", Value: "12"},
		{Column: 3, Op: "missing", Group: 1, Or: true},
	}
	expectErr(t, split, ErrFilter)
	mixed := grouped
	mixed.Filters = []Filter{
		{Column: 2, Op: "eq", Value: "A", Group: 1},
		{Column: 3, Op: "missing", Group: 1, Or: true},
		{Column: 1, Op: "le", Value: "12", Group: 1},
	}
	expectErr(t, mixed, ErrFilter)
	leading := grouped
	leading.Filters = []Filter{
		{Column: 2, Op: "eq", Value: "A", Group: 1, GroupOr: true},
		{Column: 3, Op: "missing", Group: 1, Or: true, GroupOr: true},
	}
	expectErr(t, leading, ErrFilter)
	disagree := grouped
	disagree.Filters = []Filter{
		{Column: 1, Op: "le", Value: "12"},
		{Column: 2, Op: "eq", Value: "A", Group: 1, GroupOr: true},
		{Column: 3, Op: "missing", Group: 1, Or: true},
	}
	expectErr(t, disagree, ErrFilter)
}

func groupedQuery() Task {
	return Task{
		Mode: "query", Source: sales(), Target: "WORK.REPORT", Columns: []int{1, 2},
		Join: Join{
			Kind:  "inner",
			Table: Table{Name: "REF.Rates", Columns: []Column{{"region", false}, {"units", true}, {"rate", true}}},
			OnGroups: []JoinKeyGroup{{
				Keys: []JoinKey{
					{Left: 2, Right: 2, Op: "ge"},
					{Left: 2, Right: 3, Op: "lt"},
				},
			}},
		},
		FilterGroups: []FilterGroup{
			{Predicates: []Filter{
				{Column: 1, Op: "eq", Value: "EAST"},
				{Column: 2, Op: "gt", Value: "1"},
			}},
			{Or: true, Predicates: []Filter{
				{Column: 1, Op: "eq", Value: "WEST"},
				{Column: 3, Op: "gt", Value: "2"},
			}},
		},
	}
}

func TestQueryConditionGroups(t *testing.T) {
	const selectSQL = "select a.'region'n,\n" +
		"         a.'amount'n\n" +
		"  from WORK.'Sales'n as a\n" +
		"  inner join REF.'Rates'n as b\n" +
		"    on (a.'amount'n >= b.'units'n\n" +
		"   and a.'amount'n < b.'rate'n)\n" +
		"  where ((not missing(a.'region'n) and a.'region'n = 'EAST')\n" +
		"    and (not missing(a.'amount'n) and a.'amount'n > 1))\n" +
		"    or ((not missing(a.'region'n) and a.'region'n = 'WEST')\n" +
		"    and (not missing(a.'qty'n) and a.'qty'n > 2));\n" +
		"quit;\n"
	expectValidated(t, groupedQuery(), "WORK.'REPORT'n", selectSQL)

	summary := Task{Mode: "summary", Source: sales(), FilterGroups: groupedQuery().FilterGroups}
	code, err := summary.Build()
	want := "where ((not missing('region'n) and 'region'n = 'EAST')\n" +
		"    and (not missing('amount'n) and 'amount'n > 1))\n" +
		"    or ((not missing('region'n) and 'region'n = 'WEST')\n" +
		"    and (not missing('qty'n) and 'qty'n > 2));"
	if err != nil || !strings.Contains(code, want) {
		t.Fatalf("summary groups %v\n%s", err, code)
	}
}

func TestQueryConditionGroupConnectors(t *testing.T) {
	q := Task{
		Mode: "query", Source: sales(), Target: "WORK.REPORT", Columns: []int{1, 2, 8},
		Join: Join{
			Kind:  "left",
			Table: Table{Name: "REF.Rates", Columns: []Column{{"REGION", false}, {"units", true}, {"rate", true}}},
			OnGroups: []JoinKeyGroup{
				{Keys: []JoinKey{{Left: 1, Right: 1}}},
				{Or: true, Keys: []JoinKey{{Left: 2, Right: 3, Op: "gt"}}},
			},
			More: []JoinStep{{
				Kind:  "inner",
				Table: Table{Name: "WORK.Targets", Columns: []Column{{"region", false}, {"floor", true}}},
				OnGroups: []JoinPredGroup{
					{Predicates: []JoinPred{
						{Left: 6, Right: 8, Op: "gt"},
						{Left: 2, Right: 8, Op: "ge", Or: true},
					}},
					{Predicates: []JoinPred{{Left: 1, Right: 7}}},
				},
			}},
		},
		FilterGroups: []FilterGroup{
			{Predicates: []Filter{
				{Column: 1, Op: "eq", Value: "EAST"},
				{Column: 1, Op: "eq", Value: "WEST", Or: true},
			}},
			{Predicates: []Filter{
				{Column: 2, Op: "gt", Value: "1"},
				{Column: 3, Op: "gt", Value: "2", Or: true},
			}},
		},
	}
	const selectSQL = "select a.'region'n,\n" +
		"         a.'amount'n,\n" +
		"         c.'floor'n\n" +
		"  from WORK.'Sales'n as a\n" +
		"  left join REF.'Rates'n as b\n" +
		"    on (a.'region'n = b.'REGION'n)\n" +
		"    or (a.'amount'n > b.'rate'n)\n" +
		"  inner join WORK.'Targets'n as c\n" +
		"    on (b.'rate'n > c.'floor'n\n" +
		"    or a.'amount'n >= c.'floor'n)\n" +
		"   and (a.'region'n = c.'region'n)\n" +
		"  where ((not missing(a.'region'n) and a.'region'n = 'EAST')\n" +
		"    or (not missing(a.'region'n) and a.'region'n = 'WEST'))\n" +
		"    and ((not missing(a.'amount'n) and a.'amount'n > 1)\n" +
		"    or (not missing(a.'qty'n) and a.'qty'n > 2));\n" +
		"quit;\n"
	expectValidated(t, q, "WORK.'REPORT'n", selectSQL)
}

func TestQueryConditionGroupRejects(t *testing.T) {
	q := groupedQuery()
	q.Filters = []Filter{{Column: 1, Op: "eq", Value: "EAST"}}
	expectErr(t, q, ErrFilter)

	q = groupedQuery()
	q.FilterGroups[0].Predicates[0].Or = true
	expectErr(t, q, ErrFilter)
	q = groupedQuery()
	q.FilterGroups[0].Or = true
	expectErr(t, q, ErrFilter)
	q = groupedQuery()
	q.FilterGroups = []FilterGroup{{}}
	expectErr(t, q, ErrFilter)
	q = groupedQuery()
	q.FilterGroups[0].Predicates = append(q.FilterGroups[0].Predicates, Filter{Column: 3, Op: "gt", Value: "1", Or: true})
	expectErr(t, q, ErrFilter)
	q = groupedQuery()
	q.FilterGroups = append(q.FilterGroups, FilterGroup{Predicates: []Filter{{Column: 2, Op: "gt", Value: "4"}}})
	expectErr(t, q, ErrFilter)
	q = groupedQuery()
	q.FilterGroups[0].Predicates[1].Value = "1;quit;"
	expectErr(t, q, ErrFilter)
	q = groupedQuery()
	q.FilterGroups[0].Predicates[0].Column = 99
	expectErr(t, q, ErrColumn)

	many := make([]Filter, maxWherePredicates)
	for i := range many {
		many[i] = Filter{Column: 1, Op: "eq", Value: strconv.Itoa(i + 1)}
	}
	q = groupedQuery()
	q.FilterGroups = []FilterGroup{{Predicates: many[:4]}, {Predicates: many[4:]}}
	if code, err := q.Build(); err != nil || strings.Count(code, "\n    and ") != 7 {
		t.Fatalf("eight predicates %v\n%s", err, code)
	}
	q.FilterGroups[1].Predicates = append(q.FilterGroups[1].Predicates, Filter{Column: 1, Op: "eq", Value: "9"})
	expectErr(t, q, ErrFilter)

	q = groupedQuery()
	q.Join.Left = 1
	expectErr(t, q, ErrJoin)
	q = groupedQuery()
	q.Join.Op = "eq"
	expectErr(t, q, ErrJoin)
	q = groupedQuery()
	q.Join.Additional = []JoinKey{{Left: 1, Right: 1}}
	expectErr(t, q, ErrJoin)
	q = groupedQuery()
	q.Join.OnGroups = []JoinKeyGroup{{}}
	expectErr(t, q, ErrJoin)
	q = groupedQuery()
	q.Join.OnGroups[0].Keys[0].Or = true
	expectErr(t, q, ErrJoin)
	q = groupedQuery()
	q.Join.OnGroups[0].Or = true
	expectErr(t, q, ErrJoin)
	q = groupedQuery()
	q.Join.OnGroups[0].Keys = append(q.Join.OnGroups[0].Keys, JoinKey{Left: 3, Right: 2, Op: "gt", Or: true})
	expectErr(t, q, ErrJoin)
	q = groupedQuery()
	q.Join.OnGroups = []JoinKeyGroup{
		{Keys: []JoinKey{{Left: 2, Right: 2, Op: "ge"}}},
		{Or: true, Keys: []JoinKey{{Left: 2, Right: 3, Op: "lt"}}},
		{Keys: []JoinKey{{Left: 3, Right: 2, Op: "gt"}}},
	}
	expectErr(t, q, ErrJoin)
	q = groupedQuery()
	q.Join.OnGroups = []JoinKeyGroup{
		{Keys: []JoinKey{{Left: 1, Right: 1}}},
		{Or: true, Keys: []JoinKey{{Left: 1, Right: 1}}},
	}
	expectErr(t, q, ErrJoin)
	q = groupedQuery()
	q.Join.OnGroups[0].Keys = []JoinKey{{Left: 1, Right: 1}, {Left: 1, Right: 1}}
	expectErr(t, q, ErrJoin)
	q = groupedQuery()
	q.Join.OnGroups[0].Keys = []JoinKey{{Left: 1, Right: 2, Op: "gt"}}
	expectErr(t, q, ErrJoin)

	keys := make([]JoinKey, MaxJoinKeys)
	for i := range keys {
		keys[i] = JoinKey{Left: 2, Right: 2, Op: "gt"}
	}
	q = groupedQuery()
	q.FilterGroups = nil
	q.Join.Table.Columns = []Column{{"region", false}, {"units", true}}
	q.Join.OnGroups = []JoinKeyGroup{{Keys: keys}}
	if code, err := q.Build(); err != nil || strings.Count(code, "a.'amount'n > b.'units'n") != MaxJoinKeys {
		t.Fatalf("eight join keys %v\n%s", err, code)
	}
	q.Join.OnGroups[0].Keys = append(keys, JoinKey{Left: 2, Right: 2, Op: "gt"})
	expectErr(t, q, ErrJoin)

	step := threeTableQuery()
	step.Join.More[0].On = nil
	expectErr(t, step, ErrJoin)
	step = threeTableQuery()
	step.Join.More[0].OnGroups = []JoinPredGroup{{Predicates: []JoinPred{{Left: 2, Right: 8, Op: "gt"}}}}
	expectErr(t, step, ErrJoin)
	step = threeTableQuery()
	step.Join.More[0].On = nil
	step.Join.More[0].OnGroups = []JoinPredGroup{{Predicates: []JoinPred{{Left: 7, Right: 8}}}}
	expectErr(t, step, ErrJoin)
	step = threeTableQuery()
	step.Join.More[0].On = nil
	step.Join.More[0].OnGroups = []JoinPredGroup{{Predicates: []JoinPred{{Left: 2, Right: 8, Op: "gt", Or: true}}}}
	expectErr(t, step, ErrJoin)

	flat := Task{
		Mode: "query", Source: sales(), Target: "WORK.REPORT", Columns: []int{1},
		Filters: []Filter{{Column: 1, Op: "eq", Value: "EAST"}},
		Join:    Join{Kind: "inner", Left: 1, Right: 1, Table: Table{Name: "REF.Rates", Columns: []Column{{"region", false}}}},
	}
	withEmpty := flat
	withEmpty.FilterGroups = []FilterGroup{}
	withEmpty.Join.OnGroups = []JoinKeyGroup{}
	code, err := flat.Build()
	again, againErr := withEmpty.Build()
	if err != nil || againErr != nil || code != again || !strings.Contains(code, "    on a.'region'n = b.'region'n\n") {
		t.Fatalf("empty groups changed the flat join %v %v\n%s\n%s", err, againErr, code, again)
	}
}

// nestedQuery is ((A or B) and (C or D)) or (E and F) on WHERE and on the
// first join. The later join is ((A or B) and (C or D)). Each level is one
// connector and one pair of parentheses.
func nestedQuery() Task {
	return Task{
		Mode: "query", Source: sales(), Target: "WORK.REPORT", Columns: []int{1, 2},
		Join: Join{
			Kind:  "inner",
			Table: Table{Name: "REF.Rates", Columns: []Column{{"region", false}, {"units", true}, {"rate", true}}},
			OnGroups: []JoinKeyGroup{
				{Groups: []JoinKeyGroup{
					{Keys: []JoinKey{
						{Left: 1, Right: 1},
						{Left: 2, Right: 3, Op: "gt", Or: true},
					}},
					{Keys: []JoinKey{
						{Left: 2, Right: 2, Op: "ge"},
						{Left: 2, Right: 3, Op: "lt", Or: true},
					}},
				}},
				{Or: true, Keys: []JoinKey{
					{Left: 3, Right: 2, Op: "gt"},
					{Left: 3, Right: 3, Op: "ge"},
				}},
			},
			More: []JoinStep{{
				Kind:  "inner",
				Table: Table{Name: "WORK.Targets", Columns: []Column{{"region", false}, {"floor", true}}},
				OnGroups: []JoinPredGroup{{
					Groups: []JoinPredGroup{
						{Predicates: []JoinPred{
							{Left: 1, Right: 7},
							{Left: 2, Right: 8, Op: "gt", Or: true},
						}},
						{Predicates: []JoinPred{
							{Left: 6, Right: 8, Op: "ge"},
							{Left: 3, Right: 8, Op: "lt", Or: true},
						}},
					},
				}},
			}},
		},
		FilterGroups: []FilterGroup{
			{Groups: []FilterGroup{
				{Predicates: []Filter{
					{Column: 1, Op: "eq", Value: "EAST"},
					{Column: 1, Op: "eq", Value: "WEST", Or: true},
				}},
				{Predicates: []Filter{
					{Column: 2, Op: "gt", Value: "1"},
					{Column: 3, Op: "gt", Value: "2", Or: true},
				}},
			}},
			{Or: true, Predicates: []Filter{
				{Column: 1, Op: "eq", Value: "EAST"},
				{Column: 2, Op: "gt", Value: "1"},
			}},
		},
	}
}

func TestQueryNestedConditionGroups(t *testing.T) {
	const selectSQL = "select a.'region'n,\n" +
		"         a.'amount'n\n" +
		"  from WORK.'Sales'n as a\n" +
		"  inner join REF.'Rates'n as b\n" +
		"    on ((a.'region'n = b.'region'n\n" +
		"    or a.'amount'n > b.'rate'n)\n" +
		"   and (a.'amount'n >= b.'units'n\n" +
		"    or a.'amount'n < b.'rate'n))\n" +
		"    or (a.'qty'n > b.'units'n\n" +
		"   and a.'qty'n >= b.'rate'n)\n" +
		"  inner join WORK.'Targets'n as c\n" +
		"    on ((a.'region'n = c.'region'n\n" +
		"    or a.'amount'n > c.'floor'n)\n" +
		"   and (b.'rate'n >= c.'floor'n\n" +
		"    or a.'qty'n < c.'floor'n))\n" +
		"  where (((not missing(a.'region'n) and a.'region'n = 'EAST')\n" +
		"    or (not missing(a.'region'n) and a.'region'n = 'WEST'))\n" +
		"    and ((not missing(a.'amount'n) and a.'amount'n > 1)\n" +
		"    or (not missing(a.'qty'n) and a.'qty'n > 2)))\n" +
		"    or ((not missing(a.'region'n) and a.'region'n = 'EAST')\n" +
		"    and (not missing(a.'amount'n) and a.'amount'n > 1));\n" +
		"quit;\n"
	expectValidated(t, nestedQuery(), "WORK.'REPORT'n", selectSQL)
}

func TestQueryNestedConditionGroupRejects(t *testing.T) {
	q := nestedQuery()
	q.FilterGroups[0].Predicates = []Filter{{Column: 1, Op: "eq", Value: "EAST"}}
	expectErr(t, q, ErrFilter)
	q = nestedQuery()
	q.FilterGroups[0].Groups[0].Groups = []FilterGroup{{Predicates: []Filter{{Column: 1, Op: "eq", Value: "EAST"}}}}
	expectErr(t, q, ErrFilter)
	q = nestedQuery()
	q.FilterGroups[0].Groups[0].Predicates = nil
	expectErr(t, q, ErrFilter)
	q = nestedQuery()
	q.FilterGroups[0].Or = true
	expectErr(t, q, ErrFilter)
	q = nestedQuery()
	q.FilterGroups[0].Groups[0].Or = true
	expectErr(t, q, ErrFilter)
	q = nestedQuery()
	q.FilterGroups[0].Groups[0].Predicates[0].Or = true
	expectErr(t, q, ErrFilter)
	q = nestedQuery()
	q.FilterGroups[0].Groups[1].Predicates = append(q.FilterGroups[0].Groups[1].Predicates, Filter{Column: 1, Op: "eq", Value: "EAST"})
	expectErr(t, q, ErrFilter)
	q = nestedQuery()
	q.FilterGroups[0].Groups = append(q.FilterGroups[0].Groups, FilterGroup{Or: true, Predicates: []Filter{{Column: 1, Op: "eq", Value: "EAST"}}})
	expectErr(t, q, ErrFilter)
	q = nestedQuery()
	q.FilterGroups[0].Groups[0].Predicates[0].Column = 99
	expectErr(t, q, ErrColumn)

	many := make([]Filter, maxWherePredicates)
	for i := range many {
		many[i] = Filter{Column: 1, Op: "eq", Value: strconv.Itoa(i + 1)}
	}
	q = nestedQuery()
	q.FilterGroups = []FilterGroup{{Groups: []FilterGroup{{Predicates: many[:4]}, {Predicates: many[4:]}}}}
	if code, err := q.Build(); err != nil || !strings.Contains(code, "((not missing(a.'region'n)") {
		t.Fatalf("eight nested predicates %v\n%s", err, code)
	}
	q.FilterGroups[0].Groups[1].Predicates = append(q.FilterGroups[0].Groups[1].Predicates, Filter{Column: 1, Op: "eq", Value: "9"})
	expectErr(t, q, ErrFilter)

	q = nestedQuery()
	q.Join.OnGroups[0].Keys = []JoinKey{{Left: 1, Right: 1}}
	expectErr(t, q, ErrJoin)
	q = nestedQuery()
	q.Join.OnGroups[0].Groups[0].Groups = []JoinKeyGroup{{Keys: []JoinKey{{Left: 1, Right: 1}}}}
	expectErr(t, q, ErrJoin)
	q = nestedQuery()
	q.Join.OnGroups[0].Groups[0].Keys = nil
	expectErr(t, q, ErrJoin)
	q = nestedQuery()
	q.Join.OnGroups[0].Or = true
	expectErr(t, q, ErrJoin)
	q = nestedQuery()
	q.Join.OnGroups[0].Groups[0].Or = true
	expectErr(t, q, ErrJoin)
	q = nestedQuery()
	q.Join.OnGroups[0].Groups[0].Keys[0].Or = true
	expectErr(t, q, ErrJoin)
	q = nestedQuery()
	q.Join.OnGroups[0].Groups[0].Keys = []JoinKey{{Left: 1, Right: 2, Op: "gt"}}
	expectErr(t, q, ErrJoin)
	q = nestedQuery()
	q.Join.OnGroups[0].Groups = []JoinKeyGroup{
		{Keys: []JoinKey{{Left: 1, Right: 1}}},
		{Keys: []JoinKey{{Left: 1, Right: 1}}},
	}
	expectErr(t, q, ErrJoin)

	keys := make([]JoinKey, MaxJoinKeys)
	for i := range keys {
		keys[i] = JoinKey{Left: 2, Right: 2, Op: "gt"}
	}
	q = nestedQuery()
	q.Join.OnGroups = []JoinKeyGroup{{Groups: []JoinKeyGroup{{Keys: keys[:4]}, {Keys: keys[4:]}}}}
	if code, err := q.Build(); err != nil || strings.Count(code, "a.'amount'n > b.'units'n") != MaxJoinKeys {
		t.Fatalf("eight nested join keys %v\n%s", err, code)
	}
	q.Join.OnGroups[0].Groups[1].Keys = append(keys[4:], JoinKey{Left: 2, Right: 2, Op: "gt"})
	expectErr(t, q, ErrJoin)

	q = nestedQuery()
	q.Join.More[0].OnGroups[0].Predicates = []JoinPred{{Left: 1, Right: 7}}
	expectErr(t, q, ErrJoin)
	q = nestedQuery()
	q.Join.More[0].OnGroups[0].Groups[0].Groups = []JoinPredGroup{{Predicates: []JoinPred{{Left: 1, Right: 7}}}}
	expectErr(t, q, ErrJoin)
	q = nestedQuery()
	q.Join.More[0].OnGroups[0].Groups[0].Predicates = nil
	expectErr(t, q, ErrJoin)
	q = nestedQuery()
	q.Join.More[0].OnGroups[0].Groups[0].Or = true
	expectErr(t, q, ErrJoin)
	q = nestedQuery()
	q.Join.More[0].OnGroups[0].Groups[0].Predicates[0].Or = true
	expectErr(t, q, ErrJoin)
	preds := make([]JoinPred, MaxJoinKeys+1)
	for i := range preds {
		preds[i] = JoinPred{Left: 2, Right: 8, Op: "gt"}
	}
	q = nestedQuery()
	q.Join.More[0].OnGroups = []JoinPredGroup{{Groups: []JoinPredGroup{{Predicates: preds[:4]}, {Predicates: preds[4:]}}}}
	expectErr(t, q, ErrJoin)
}

// deeperQuery is (((A or B) and (C or D)) or (E and F)) on WHERE and on both
// joins. The inner (A or B) and (C or D) is a child group that itself contains
// groups. deepestQuery wraps this shape in one more pair of parentheses.
// The one-level form in nestedQuery stays parenthesized the same way.
func deeperQuery() Task {
	return Task{
		Mode: "query", Source: sales(), Target: "WORK.REPORT", Columns: []int{1, 2},
		Join: Join{
			Kind:  "inner",
			Table: Table{Name: "REF.Rates", Columns: []Column{{"region", false}, {"units", true}, {"rate", true}}},
			OnGroups: []JoinKeyGroup{{
				Groups: []JoinKeyGroup{
					{Groups: []JoinKeyGroup{
						{Keys: []JoinKey{
							{Left: 1, Right: 1},
							{Left: 2, Right: 3, Op: "gt", Or: true},
						}},
						{Keys: []JoinKey{
							{Left: 2, Right: 2, Op: "ge"},
							{Left: 2, Right: 3, Op: "lt", Or: true},
						}},
					}},
					{Or: true, Keys: []JoinKey{
						{Left: 3, Right: 2, Op: "gt"},
						{Left: 3, Right: 3, Op: "ge"},
					}},
				},
			}},
			More: []JoinStep{{
				Kind:  "inner",
				Table: Table{Name: "WORK.Targets", Columns: []Column{{"region", false}, {"floor", true}}},
				OnGroups: []JoinPredGroup{{
					Groups: []JoinPredGroup{
						{Groups: []JoinPredGroup{
							{Predicates: []JoinPred{
								{Left: 1, Right: 7},
								{Left: 2, Right: 8, Op: "gt", Or: true},
							}},
							{Predicates: []JoinPred{
								{Left: 6, Right: 8, Op: "ge"},
								{Left: 3, Right: 8, Op: "lt", Or: true},
							}},
						}},
						{Or: true, Predicates: []JoinPred{
							{Left: 4, Right: 7},
							{Left: 5, Right: 8, Op: "gt"},
						}},
					},
				}},
			}},
		},
		FilterGroups: []FilterGroup{{
			Groups: []FilterGroup{
				{Groups: []FilterGroup{
					{Predicates: []Filter{
						{Column: 1, Op: "eq", Value: "EAST"},
						{Column: 1, Op: "eq", Value: "WEST", Or: true},
					}},
					{Predicates: []Filter{
						{Column: 2, Op: "gt", Value: "1"},
						{Column: 3, Op: "gt", Value: "2", Or: true},
					}},
				}},
				{Or: true, Predicates: []Filter{
					{Column: 1, Op: "eq", Value: "EAST"},
					{Column: 2, Op: "gt", Value: "1"},
				}},
			},
		}},
	}
}

func TestQueryDeeperConditionGroups(t *testing.T) {
	const selectSQL = "select a.'region'n,\n" +
		"         a.'amount'n\n" +
		"  from WORK.'Sales'n as a\n" +
		"  inner join REF.'Rates'n as b\n" +
		"    on (((a.'region'n = b.'region'n\n" +
		"    or a.'amount'n > b.'rate'n)\n" +
		"   and (a.'amount'n >= b.'units'n\n" +
		"    or a.'amount'n < b.'rate'n))\n" +
		"    or (a.'qty'n > b.'units'n\n" +
		"   and a.'qty'n >= b.'rate'n))\n" +
		"  inner join WORK.'Targets'n as c\n" +
		"    on (((a.'region'n = c.'region'n\n" +
		"    or a.'amount'n > c.'floor'n)\n" +
		"   and (b.'rate'n >= c.'floor'n\n" +
		"    or a.'qty'n < c.'floor'n))\n" +
		"    or (b.'region'n = c.'region'n\n" +
		"   and b.'units'n > c.'floor'n))\n" +
		"  where ((((not missing(a.'region'n) and a.'region'n = 'EAST')\n" +
		"    or (not missing(a.'region'n) and a.'region'n = 'WEST'))\n" +
		"    and ((not missing(a.'amount'n) and a.'amount'n > 1)\n" +
		"    or (not missing(a.'qty'n) and a.'qty'n > 2)))\n" +
		"    or ((not missing(a.'region'n) and a.'region'n = 'EAST')\n" +
		"    and (not missing(a.'amount'n) and a.'amount'n > 1)));\n" +
		"quit;\n"
	expectValidated(t, deeperQuery(), "WORK.'REPORT'n", selectSQL)
}

func TestQueryDeeperConditionGroupRejects(t *testing.T) {
	q := deeperQuery()
	q.FilterGroups[0].Groups[0].Groups[0].Predicates = nil
	expectErr(t, q, ErrFilter)
	q = deeperQuery()
	q.FilterGroups[0].Groups[0].Groups[0].Or = true
	expectErr(t, q, ErrFilter)
	q = deeperQuery()
	q.FilterGroups[0].Groups[0].Groups = append(q.FilterGroups[0].Groups[0].Groups, FilterGroup{
		Or:         true,
		Predicates: []Filter{{Column: 1, Op: "eq", Value: "EAST"}},
	})
	expectErr(t, q, ErrFilter)
	q = deeperQuery()
	q.FilterGroups[0].Groups[0].Predicates = []Filter{{Column: 1, Op: "eq", Value: "EAST"}}
	expectErr(t, q, ErrFilter)

	many := make([]Filter, maxWherePredicates)
	for i := range many {
		many[i] = Filter{Column: 1, Op: "eq", Value: strconv.Itoa(i + 1)}
	}
	q = deeperQuery()
	q.FilterGroups = []FilterGroup{{Groups: []FilterGroup{{
		Groups: []FilterGroup{{Predicates: many[:4]}, {Predicates: many[4:]}},
	}}}}
	if code, err := q.Build(); err != nil || !strings.Contains(code, "(((not missing(a.'region'n)") {
		t.Fatalf("eight deeper predicates %v\n%s", err, code)
	}
	q.FilterGroups[0].Groups[0].Groups[1].Predicates = append(q.FilterGroups[0].Groups[0].Groups[1].Predicates, Filter{Column: 1, Op: "eq", Value: "9"})
	expectErr(t, q, ErrFilter)
}

// deepestQuery is ((((A or B) and (C or D)) or (E and F))) on WHERE and on
// both joins. It is deeperQuery wrapped in one more parenthesized group.
// outerQuery wraps this shape in one more pair of parentheses.
// The shapes in nestedQuery and deeperQuery stay parenthesized the same way.
func deepestQuery() Task {
	q := deeperQuery()
	q.FilterGroups = []FilterGroup{{Groups: q.FilterGroups}}
	q.Join.OnGroups = []JoinKeyGroup{{Groups: q.Join.OnGroups}}
	q.Join.More[0].OnGroups = []JoinPredGroup{{Groups: q.Join.More[0].OnGroups}}
	return q
}

func TestQueryDeepestConditionGroups(t *testing.T) {
	const selectSQL = "select a.'region'n,\n" +
		"         a.'amount'n\n" +
		"  from WORK.'Sales'n as a\n" +
		"  inner join REF.'Rates'n as b\n" +
		"    on ((((a.'region'n = b.'region'n\n" +
		"    or a.'amount'n > b.'rate'n)\n" +
		"   and (a.'amount'n >= b.'units'n\n" +
		"    or a.'amount'n < b.'rate'n))\n" +
		"    or (a.'qty'n > b.'units'n\n" +
		"   and a.'qty'n >= b.'rate'n)))\n" +
		"  inner join WORK.'Targets'n as c\n" +
		"    on ((((a.'region'n = c.'region'n\n" +
		"    or a.'amount'n > c.'floor'n)\n" +
		"   and (b.'rate'n >= c.'floor'n\n" +
		"    or a.'qty'n < c.'floor'n))\n" +
		"    or (b.'region'n = c.'region'n\n" +
		"   and b.'units'n > c.'floor'n)))\n" +
		"  where (((((not missing(a.'region'n) and a.'region'n = 'EAST')\n" +
		"    or (not missing(a.'region'n) and a.'region'n = 'WEST'))\n" +
		"    and ((not missing(a.'amount'n) and a.'amount'n > 1)\n" +
		"    or (not missing(a.'qty'n) and a.'qty'n > 2)))\n" +
		"    or ((not missing(a.'region'n) and a.'region'n = 'EAST')\n" +
		"    and (not missing(a.'amount'n) and a.'amount'n > 1))));\n" +
		"quit;\n"
	expectValidated(t, deepestQuery(), "WORK.'REPORT'n", selectSQL)
}

// outerQuery is (((((A or B) and (C or D)) or (E and F)))) on WHERE and on
// both joins. It is deepestQuery wrapped in one more parenthesized group.
// One further group is still rejected and writes no SQL. The shapes in
// nestedQuery, deeperQuery and deepestQuery stay parenthesized the same way.
func outerQuery() Task {
	q := deepestQuery()
	q.FilterGroups = []FilterGroup{{Groups: q.FilterGroups}}
	q.Join.OnGroups = []JoinKeyGroup{{Groups: q.Join.OnGroups}}
	q.Join.More[0].OnGroups = []JoinPredGroup{{Groups: q.Join.More[0].OnGroups}}
	return q
}

func TestQueryOuterConditionGroups(t *testing.T) {
	const selectSQL = "select a.'region'n,\n" +
		"         a.'amount'n\n" +
		"  from WORK.'Sales'n as a\n" +
		"  inner join REF.'Rates'n as b\n" +
		"    on (((((a.'region'n = b.'region'n\n" +
		"    or a.'amount'n > b.'rate'n)\n" +
		"   and (a.'amount'n >= b.'units'n\n" +
		"    or a.'amount'n < b.'rate'n))\n" +
		"    or (a.'qty'n > b.'units'n\n" +
		"   and a.'qty'n >= b.'rate'n))))\n" +
		"  inner join WORK.'Targets'n as c\n" +
		"    on (((((a.'region'n = c.'region'n\n" +
		"    or a.'amount'n > c.'floor'n)\n" +
		"   and (b.'rate'n >= c.'floor'n\n" +
		"    or a.'qty'n < c.'floor'n))\n" +
		"    or (b.'region'n = c.'region'n\n" +
		"   and b.'units'n > c.'floor'n))))\n" +
		"  where ((((((not missing(a.'region'n) and a.'region'n = 'EAST')\n" +
		"    or (not missing(a.'region'n) and a.'region'n = 'WEST'))\n" +
		"    and ((not missing(a.'amount'n) and a.'amount'n > 1)\n" +
		"    or (not missing(a.'qty'n) and a.'qty'n > 2)))\n" +
		"    or ((not missing(a.'region'n) and a.'region'n = 'EAST')\n" +
		"    and (not missing(a.'amount'n) and a.'amount'n > 1)))));\n" +
		"quit;\n"
	expectValidated(t, outerQuery(), "WORK.'REPORT'n", selectSQL)
}

func TestQueryOuterConditionGroupRejects(t *testing.T) {
	q := outerQuery()
	q.FilterGroups[0].Groups[0].Groups[0].Groups[0].Groups[0].Predicates = nil
	q.FilterGroups[0].Groups[0].Groups[0].Groups[0].Groups[0].Groups = []FilterGroup{{
		Predicates: []Filter{{Column: 1, Op: "eq", Value: "EAST"}},
	}}
	expectErr(t, q, ErrFilter)

	q = outerQuery()
	q.Join.OnGroups[0].Groups[0].Groups[0].Groups[0].Groups[0].Keys = nil
	q.Join.OnGroups[0].Groups[0].Groups[0].Groups[0].Groups[0].Groups = []JoinKeyGroup{{
		Keys: []JoinKey{{Left: 1, Right: 1}},
	}}
	expectErr(t, q, ErrJoin)

	q = outerQuery()
	q.Join.More[0].OnGroups[0].Groups[0].Groups[0].Groups[0].Groups[0].Predicates = nil
	q.Join.More[0].OnGroups[0].Groups[0].Groups[0].Groups[0].Groups[0].Groups = []JoinPredGroup{{
		Predicates: []JoinPred{{Left: 1, Right: 7}},
	}}
	expectErr(t, q, ErrJoin)
}

func TestQueryJoinTableLimit(t *testing.T) {
	q := Task{
		Mode: "query", Target: "WORK.OUT", Columns: []int{1},
		Source: Table{Name: "WORK.A", Columns: []Column{{"id", true}}},
		Join:   Join{Kind: "inner", Left: 1, Right: 1, Table: Table{Name: "WORK.B", Columns: []Column{{"id", true}}}},
	}
	for i := 0; i < MaxJoinTables-2; i++ {
		q.Join.More = append(q.Join.More, JoinStep{
			Kind:  "inner",
			Table: Table{Name: "WORK." + string(rune('C'+i)), Columns: []Column{{"id", true}}},
			On:    []JoinPred{{Left: 1, Right: 2 + i + 1}},
		})
	}
	code, err := q.Build()
	if err != nil || strings.Count(code, " join ") != MaxJoinTables-1 || !strings.Contains(code, "as c\n") || !strings.Contains(code, "as h\n") || strings.Contains(code, "as i") {
		t.Fatalf("eight tables %v\n%s", err, code)
	}
	q.Join.More = append(q.Join.More, JoinStep{
		Kind:  "inner",
		Table: Table{Name: "WORK.I", Columns: []Column{{"id", true}}},
		On:    []JoinPred{{Left: 1, Right: MaxJoinTables + 1}},
	})
	expectErr(t, q, ErrJoin)
}

func expectValidated(t *testing.T, q Task, table, want string) {
	t.Helper()
	if code, err := q.Build(); err != nil || code != "proc sql;\n  create table "+table+" as\n  "+want {
		t.Fatalf("execution %v\n%s", err, code)
	}
	if code, err := q.BuildValidation(); err != nil || code != "proc sql;\n  validate "+want {
		t.Fatalf("validation %v\n%s", err, code)
	}
}

func expectErr(t *testing.T, q Task, want error) {
	t.Helper()
	if code, err := q.Build(); err != want || code != "" {
		t.Fatalf("build want %v, got %v\n%s", want, err, code)
	}
	if q.Mode != "query" {
		return
	}
	if code, err := q.BuildValidation(); err != want || code != "" {
		t.Fatalf("validation want %v, got %v\n%s", want, err, code)
	}
}
