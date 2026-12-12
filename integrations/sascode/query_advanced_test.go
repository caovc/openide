package sascode

import (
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
	for _, k := range []JoinKey{{1, 1}, {1, 2}, {2, 1}, {0, 2}, {2, 0}, {-1, 3}, {4, 1}, {2, 4}} {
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
