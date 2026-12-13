package sascode

import (
	"strings"
	"testing"
)

func sales() Table {
	return Table{Name: "work.Sales", Columns: []Column{{"region", false}, {"amount", true}, {"qty", true}}}
}

func TestJoinedQuery(t *testing.T) {
	q := Task{
		Mode: "query", Source: sales(), Target: "work.report",
		Join:      Join{Kind: "left", Table: Table{Name: "ref.Rates", Columns: []Column{{"region", false}, {"rate", true}}}, Left: 1, Right: 1},
		Filters:   []Filter{{Column: 1, Op: "contains", Value: "O'Brien & %let a=1;"}, {Column: 2, Op: "ge", Value: "-12.5e2"}, {Column: 5, Op: "present"}},
		Aggregate: "mean", Measure: 5, Group: 1, Sort: []SortKey{{Column: 0, Descending: true}, {Column: 1}},
	}
	code, err := q.Build()
	expected := "proc sql;\n" +
		"  create table WORK.'report'n as\n" +
		"  select a.'region'n,\n" +
		"         avg(b.'rate'n) as task_value\n" +
		"  from WORK.'Sales'n as a\n" +
		"  left join REF.'Rates'n as b\n" +
		"    on a.'region'n = b.'region'n\n" +
		"  where (not missing(a.'region'n) and index(upcase(a.'region'n), upcase('O''Brien & %let a=1;')) > 0)\n" +
		"    and (not missing(a.'amount'n) and a.'amount'n >= -12.5e2)\n" +
		"    and not missing(b.'rate'n)\n" +
		"  group by a.'region'n\n" +
		"  order by calculated task_value desc, a.'region'n;\n" +
		"quit;\n"
	if err != nil || code != expected {
		t.Fatalf("unexpected query: %v\n%s", err, code)
	}
	q.Join.Kind, q.Aggregate, q.Target, q.Columns, q.Sort = "inner", "", "", []int{1, 5}, nil
	code, err = q.Build()
	if err != nil || !strings.Contains(code, "outobs=100;") || !strings.Contains(code, "inner join") || !strings.Contains(code, "b.'rate'n") {
		t.Fatalf("%v\n%s", err, code)
	}
	q.Join.Right = 2
	if _, err = q.Build(); err != ErrJoin {
		t.Fatal("accepted mismatched join keys")
	}
}

func TestContainsExcludesMissingSourceBeforeFormatting(t *testing.T) {
	for _, tt := range []struct {
		column      int
		value, want string
	}{
		{2, ".", "(not missing('amount'n) and index(upcase(strip(put('amount'n, best32.))), upcase('.')) > 0)"},
		{1, " ", "(not missing('region'n) and index(upcase('region'n), upcase(' ')) > 0)"},
		{1, "", "not missing('region'n)"},
	} {
		task := Task{Mode: "summary", Source: sales(), Filters: []Filter{{Column: tt.column, Op: "contains", Value: tt.value}}}
		code, err := task.Build()
		if err != nil || !strings.Contains(code, "where "+tt.want+";") {
			t.Errorf("contains %q: %v\n%s", tt.value, err, code)
		}
	}
}

func TestLiteralsAndPaths(t *testing.T) {
	spec := Task{Mode: "query", Source: Table{Name: "work.数据's&x", Columns: []Column{{"%'x", false}}}, Columns: []int{1},
		Filters: []Filter{{Column: 1, Op: "eq", Value: "a'; quit; %put &x;"}}}
	code, err := spec.Build()
	for _, want := range []string{"WORK.'数据''s&x'n", "a.'%''x'n", "'a''; quit; %put &x;'"} {
		if err != nil || !strings.Contains(code, want) {
			t.Fatalf("expected %q (%v): %s", want, err, code)
		}
	}
	spec = Task{Mode: "import", Target: "WORK.New", File: "C:\\O'Brien\\&report%1.csv"}
	code, err = spec.Build()
	if err != nil || !strings.Contains(code, "datafile='C:\\O''Brien\\&report%1.csv'") || spec.Destination() != spec.Target {
		t.Fatalf("%v\n%s", err, code)
	}
	spec = Task{Mode: "export", Source: sales(), File: "\\\\server\\reports\\four.CSV"}
	if code, err = spec.Build(); err != nil || !strings.Contains(code, "proc export") || spec.Destination() != spec.File {
		t.Fatalf("%v\n%s", err, code)
	}
	for _, path := range []string{"relative.csv", "Z:test.csv", "C:\\..\\output.csv", "C:/tmp/name.csv.exe", "X:/test\nname.csv", "Z:\\NUL.csv", "C:/log:foo.csv", "\\\\?\\C:\\out.csv"} {
		spec.File = path
		if _, err = spec.Build(); err != ErrPath {
			t.Fatalf("accepted %q", path)
		}
	}
}

func TestTaskValidation(t *testing.T) {
	for _, value := range []string{"1; quit;", "&x", "%eval(1)", "0x10", "1e800", "NaN", "1\n2", "."} {
		q := Task{Mode: "query", Source: sales(), Filters: []Filter{{Column: 2, Op: "gt", Value: value}}}
		if _, err := q.Build(); err != ErrFilter {
			t.Fatalf("accepted numeric literal %q", value)
		}
	}
	for _, q := range []Task{
		{Mode: "query", Source: Table{Name: "bad;lib.input"}},
		{Mode: "query", Source: sales(), Target: "WORK.sales"},
		{Mode: "sort", Source: sales(), Target: "WORK.tmp;run;"},
		{Mode: "sort", Source: sales(), Target: "WORK.tmp", Sort: []SortKey{{1, false}, {1, true}}},
		{Mode: "query", Source: sales(), Aggregate: "x);quit;"},
		{Mode: "query", Source: sales(), Filters: []Filter{{Column: 1, Op: "missing;quit;"}}},
		{Mode: "query", Source: sales(), Columns: []int{-1}},
		{Mode: "query", Source: sales(), Join: Join{Kind: "outer; quit;"}},
		{Mode: "chart", Source: sales(), Chart: "scatter", X: 1, Y: 2},
		{Mode: "correlation", Source: sales(), Columns: []int{2}},
		{Mode: "regression", Source: sales(), Y: 2, Columns: []int{2}},
		{Mode: "summary", Source: sales(), Columns: []int{1}},
		{Mode: "summary;run;", Source: sales()},
	} {
		if code, err := q.Build(); err == nil || code != "" {
			t.Fatalf("expected no code for %+v", q)
		}
	}
}

func TestAnalysisTasks(t *testing.T) {
	for _, sample := range []struct {
		spec Task
		want string
	}{
		{Task{Mode: "summary", Group: 1, Columns: []int{2, 3}}, "class 'region'n;\n  var 'amount'n 'qty'n;"},
		{Task{Mode: "frequency", X: 1, Missing: true}, "tables 'region'n / missing;"},
		{Task{Mode: "contents"}, "proc contents data=WORK.'Sales'n varnum;"},
		{Task{Mode: "sort", Target: "work.output", Sort: []SortKey{{1, false}, {2, true}}}, "by 'region'n descending 'amount'n;"},
		{Task{Mode: "correlation", Columns: []int{2, 3}}, "pearson spearman;"},
		{Task{Mode: "regression", Y: 2, Columns: []int{3}}, "model 'amount'n = 'qty'n;"},
		{Task{Mode: "chart", Chart: "scatter", X: 2, Y: 3, Group: 1}, "scatter x='amount'n y='qty'n / group='region'n;"},
		{Task{Mode: "chart", Chart: "line", X: 2, Y: 3}, "series x='amount'n y='qty'n;"},
		{Task{Mode: "chart", Chart: "bar", X: 1}, "vbar 'region'n;"},
		{Task{Mode: "chart", Chart: "histogram", X: 2}, "histogram 'amount'n;"},
	} {
		sample.spec.Source = sales()
		code, err := sample.spec.Build()
		if err != nil || !strings.Contains(code, sample.want) {
			t.Fatalf("%s: %v\n%s", sample.spec.Mode, err, code)
		}
	}
}
