package sascode

import (
	"strings"
	"testing"
)

func TestValidationUsesSelectOnly(t *testing.T) {
	q := Task{
		Mode: "query", Source: sales(), Target: "work.final_table",
		Join:      Join{Kind: "inner", Table: Table{Name: "ref.Rates", Columns: []Column{{"region", false}, {"rate", true}}}, Left: 1, Right: 1},
		Aggregate: "mean", Measure: 5, Group: 1,
		Filters: []Filter{{Column: 1, Op: "eq", Value: "O'Brien"}, {Column: 5, Op: "gt", Value: "1e-3"}},
		Sort:    []SortKey{{Column: 0, Descending: true}},
	}
	want := "proc sql;\n  validate select a.'region'n,\n" +
		"         avg(b.'rate'n) as task_value\n" +
		"  from WORK.'Sales'n as a\n" +
		"  inner join REF.'Rates'n as b\n" +
		"    on a.'region'n = b.'region'n\n" +
		"  where (not missing(a.'region'n) and a.'region'n = 'O''Brien')\n" +
		"    and (not missing(b.'rate'n) and b.'rate'n > 1e-3)\n" +
		"  group by a.'region'n\n" +
		"  order by calculated task_value desc;\nquit;\n"
	for _, target := range []string{"work.final_table", ""} {
		q.Target = target
		got, err := q.BuildValidation()
		if err != nil || got != want {
			t.Fatalf("validation for %q: %v\n%s", target, err, got)
		}
		program, err := q.Build()
		if err != nil || !strings.HasSuffix(program, strings.TrimPrefix(want, "proc sql;\n  validate ")) ||
			(strings.Contains(program, "create table WORK.'final_table'n") != (target != "")) {
			t.Fatalf("validation changed the executable query: %v\n%s", err, program)
		}
	}
}

func TestValidationKeepsQuotedValuesInsideSelect(t *testing.T) {
	q := Task{
		Mode: "query", Source: Table{Name: "work.O'Brien%&", Columns: []Column{{"a'b;&x", false}}},
		Columns: []int{1}, Filters: []Filter{{Column: 1, Op: "eq", Value: "'; quit; %put &x;"}},
	}
	got, err := q.BuildValidation()
	want := "proc sql;\n  validate select a.'a''b;&x'n\n  from WORK.'O''Brien%&'n as a\n" +
		"  where (not missing(a.'a''b;&x'n) and a.'a''b;&x'n = '''; quit; %put &x;');\nquit;\n"
	if err != nil || got != want {
		t.Fatalf("unsafe validation program: %v\n%s", err, got)
	}
}

func TestValidationRejectsUnsafeOrInvalidQueries(t *testing.T) {
	for _, change := range []func(*Task){
		func(q *Task) { q.Source.Name = "bad;run;.input" },
		func(q *Task) { q.Target = "work.b; quit;" },
		func(q *Task) { q.Target = "WORK.sales" },
		func(q *Task) { q.Join = Join{Kind: "inner", Table: sales(), Left: 1, Right: 2} },
		func(q *Task) { q.Columns = []int{4} },
		func(q *Task) { q.Source.Columns[0].Name = "bad\nname"; q.Columns = []int{1} },
		func(q *Task) { q.Aggregate = "mean;quit;" },
		func(q *Task) { q.Aggregate, q.Measure = "mean", 1 },
		func(q *Task) { q.Filters = []Filter{{Column: 2, Op: "eq", Value: "0;quit;"}} },
		func(q *Task) { q.Filters = []Filter{{Column: 1, Op: "eq", Value: "a\x00b"}} },
		func(q *Task) { q.Sort = []SortKey{{Column: 1}, {Column: 1}} },
	} {
		q := Task{Mode: "query", Source: sales()}
		change(&q)
		_, want := q.Build()
		if code, err := q.BuildValidation(); code != "" || err == nil || err != want {
			t.Errorf("validation %q, %v did not preserve local error %v", code, err, want)
		}
	}
	if code, err := (Task{Mode: "sort", Source: sales(), Target: "work.out"}).BuildValidation(); err != ErrTask || code != "" {
		t.Fatalf("non-query validation: %v, %s", err, code)
	}
}
