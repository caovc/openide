package rcode

import (
	"strings"
	"testing"
)

func TestExpressionAtCaret(t *testing.T) {
	const fn = "score <- function(x) {\n  y <- mean(x, na.rm = TRUE)\n  round(y, 2)\n}"
	const pipe = "cars |>\n  # filter before printing\n  subset(speed > 10) %>%\n  head()"
	for _, tc := range []struct{ source, caret, want, next string }{
		{fn + "\n\n# use it\nscore(2)", "mean", fn, "score(2)"},
		{pipe + "; print(42)", "subset", pipe, "print(42)"},
		{"  a <- 1;   y <- '汉字; #'; x()", "汉", "y <- '汉字; #'", "x()"},
		{"a <- 1;   y <- 2", ";", "a <- 1", "y <- 2"},
		{"a <- 1;   y <- 2", "   y", "y <- 2", ""},
		{"f <- function(x)\n  if (x) { x; x } else 0\nf(2)", "x;", "f <- function(x)\n  if (x) { x; x } else 0", "f(2)"},
		{"π <- 2 +\r\n  3 # ok\r\nprint(π)", "3", "π <- 2 +\r\n  3", "print(π)"},
		{"x <- 1\n# don't execute\ny <- 2", "don't", "", "y <- 2"},
		{"x <- 1\n   \ny <- 2", "   ", "", "y <- 2"},
		{"x <- 1 # note\nprint(x)", "note", "", "print(x)"},
		{"x <- a +\n# why\nb\nprint(x)", "why", "", "b"},
		{"x <- r\"--(a\n# %%\n;b)--\"; z", ";b", "x <- r\"--(a\n# %%\n;b)--\"", "z"},
	} {
		got := Analyze(tc.source, strings.Index(tc.source, tc.caret)).Expression
		if got.Incomplete || tc.source[got.Start:got.End] != tc.want || got.Ready() != (tc.want != "") {
			t.Errorf("caret %q in %q: got %+v, want %q", tc.caret, tc.source, got, tc.want)
		}
		if tc.next != "" && (got.Next < 0 || !strings.HasPrefix(tc.source[got.Next:], tc.next)) {
			t.Errorf("caret %q in %q: next %d, want %q", tc.caret, tc.source, got.Next, tc.next)
		}
	}
}

func TestIncompleteExpressionBlocked(t *testing.T) {
	for _, s := range []string{"x <- (1\n + 2", "x <- function(x)", "x <- 2 |>", "foo %>% # pipe", "'hi", "mean(x]", "x <- ; stop()", "x <-\n# %%\ny <- 1"} {
		got := Analyze(s, 0)
		if !got.Expression.Incomplete || got.Expression.Ready() || got.File.Ready() || got.Expression.Next != -1 {
			t.Errorf("incomplete %q: %+v", s, got)
		}
	}
	const broken = "f <- function() {\n  x <- ;\n  # %% still nested\n  print(42)\n}\ny <- 1"
	inside := Analyze(broken, strings.Index(broken, "print"))
	if inside.Cells || !inside.Expression.Incomplete || inside.Expression.Ready() {
		t.Fatalf("invalid nested syntax exposed a function body: %+v", inside)
	}
	if !Analyze(broken, strings.Index(broken, "y <-")).Expression.Ready() {
		t.Fatal("a later standalone expression was disabled by the broken function")
	}
	for _, typo := range []string{"c(3, ]", "3]", "3)", "sum(3))"} {
		mismatch := "f <- function() {\n  v <- " + typo + "\n  write.csv(d, 'out.csv')\n}\ny <- 1"
		block := Analyze(mismatch, strings.Index(mismatch, "write.csv"))
		if block.Expression.Ready() || block.File.Ready() || !block.Expression.Incomplete || block.Expression.Start != 0 {
			t.Fatalf("mismatched %q exposed a side effect: %+v", typo, block)
		}
		if !Analyze(mismatch, strings.Index(mismatch, "y <-")).Expression.Ready() {
			t.Fatalf("did not recover after the function containing %q", typo)
		}
	}
}

func TestMismatchedDelimiterKeepsOuterScope(t *testing.T) {
	for _, tc := range []struct{ open, typo, close string }{
		{"f(", "3]", ")"},
		{"items[", "3)", "]"},
		{"answer <- (", "3}", ")"},
	} {
		source := tc.open + "\n  x <- " + tc.typo + "\n  write.csv(d, 'out.csv')\n" + tc.close + "\ndone()"
		got := Analyze(source, strings.Index(source, "write.csv"))
		if got.Expression.Ready() || !got.Expression.Incomplete || got.Expression.Start != 0 {
			t.Fatalf("invalid %s exposed an inner statement: %+v", tc.open, got)
		}
		after := Analyze(source, strings.Index(source, "done()")).Expression
		if !after.Ready() || source[after.Start:after.End] != "done()" {
			t.Fatalf("did not recover after %s: %+v", tc.close, after)
		}
	}
}

func TestAdjacentCells(t *testing.T) {
	const preamble = "值 <- 2"
	const body = "f <- function(x) {\r\n  # %% inner\r\n  x + 值\r\n}"
	const last = "print(f(3))"
	const src = preamble + "\r\n# %% First\r\n" + body + "\r\n# + Empty\r\n# no code\r\n# Results ----\r\n" + last
	check := func(caret, previous, next, priorCode, nextCode, below string) {
		t.Helper()
		got := Analyze(src, strings.Index(src, caret))
		start := func(part string) int {
			if part == "" {
				return -1
			}
			return strings.Index(src, part)
		}
		if got.PreviousStart != start(previous) || got.Cell.Next != start(next) {
			t.Fatalf("wrong adjacent markers at %q: %+v", caret, got)
		}
		for _, test := range []struct {
			r    Range
			code string
		}{{got.Previous, priorCode}, {got.Following, nextCode}, {got.Below, below}} {
			r := test.r
			if r.Next != -1 || r.Ready() != (test.code != "") || src[r.Start:r.End] != test.code {
				t.Fatalf("adjacent range at %q was %+v, want %q", caret, r, test.code)
			}
		}
	}
	check("值 <-", "", "# %% First", "", body, body+"\r\n# + Empty\r\n# no code\r\n# Results ----\r\n"+last)
	check("# %% First", preamble, "# + Empty", preamble, "", last)
	check("inner", preamble, "# + Empty", preamble, "", last)
	check("Empty", "# %% First", "# Results", body, last, last)
	check("Results", "# + Empty", "", "", "", "")
	broken := Analyze("# %%\nx <- 1\n# %%\ny <- 2\n# %%\nz <-", 0)
	if !broken.Following.Ready() || broken.Below.Ready() || !broken.Below.Incomplete || broken.PreviousStart != -1 {
		t.Fatal("an incomplete trailing cell must block only the affected range")
	}
	plain := Analyze("x <- 1", 0)
	if plain.Cells || plain.Cell.Next >= 0 || plain.PreviousStart >= 0 || plain.Below.Ready() {
		t.Fatal("unmarked code acquired adjacent targets")
	}
}

func TestCellAndPriorCells(t *testing.T) {
	const body = "fn <- function(x) {\n  # %% nested\n  x + 1\n}"
	const src = "# preamble\nx <- 1\n# %% name\n" + body + "\n# +\n# empty\n# Section ----\nprint(fn(x))"
	check := func(at, current, above, next string) {
		t.Helper()
		got := Analyze(src, strings.Index(src, at))
		if !got.Cells || src[got.Cell.Start:got.Cell.End] != current || src[got.Above.Start:got.Above.End] != above ||
			got.Cell.Ready() != (current != "") || got.Above.Ready() != (above != "") {
			t.Fatalf("cell at %q: %+v", at, got)
		}
		if next == "" && got.Cell.Next != -1 || next != "" && (got.Cell.Next < 0 || !strings.HasPrefix(src[got.Cell.Next:], next)) {
			t.Fatalf("cell at %q advances to %d, want %q", at, got.Cell.Next, next)
		}
	}
	check("preamble", "x <- 1", "", "# %% name")
	check("# %% name", body, "x <- 1", "# +")
	check("nested", body, "x <- 1", "# +")
	check("empty", "", "x <- 1\n# %% name\n"+body, "# Section")
	check("Section", "print(fn(x))", "x <- 1\n# %% name\n"+body, "")
	plain := Analyze("text <- '# %%'; stop('x')", 4)
	if plain.Cells || plain.Cell.Ready() || plain.Above.Ready() {
		t.Fatal("a string literal turned a whole script into a cell")
	}
}
