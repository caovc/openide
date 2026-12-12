package rcode

import (
	"slices"
	"strings"
	"testing"
)

func TestRContinuationIncomplete(t *testing.T) {
	for _, code := range []string{
		"mean(c(1,", "iris[1,", "z[[1]", "x <- # comment", "x %>%\n # a step", "data |>",
		"x +", "x &&", "stats::", "df$", "x@slot ~", "a %?#% # comment", "f <-",
		"if", "if (TRUE)", "while (f(x)) # body follows", "for (x in seq_len(2))",
		"if (x) x else", "repeat", "f <- function(a, b=2)", "f <- \\(x)",
		"f <- function\n(x)\n# TODO", "if (TRUE) {\n  42", "01; mean(",
		"print(\"unclosed", "'ignore ) #", "\x60a\\\x60b", "r\"(unclosed \" # )", "R'--[a]--",
	} {
		if !Incomplete(code) {
			t.Errorf("expected another line after %q", code)
		}
	}
	for _, code := range []string{
		"", " \t\n# (", "1+2", "mean(c(1,\n  2))", "x[[1]]", "x[ , c(1,2)]",
		"花 <- 1; if (花) {\n  x <- \"('\"\n}", "function(x) if (x) 1 else 2",
		"f <- \\(x) x^2", "x %?#% y", "v |> # comment\r\n  head()",
		"\"text \\\" #\" # {", "\x60if\x60()", "x <- r\"(abc \" )]\" # )\"",
		"R'--{a }' # }--'", "r\"-[hi\n# [ ) ]-\"", "'a\\\nb'", "print(foo = )", "1;",
		"mean(1,))", "1 + ; x <-", "(x]", "x %bad", "y,",
	} {
		if Incomplete(code) {
			t.Errorf("unexpected continuation for %q", code)
		}
	}
}

func TestRContinuationScanner(t *testing.T) {
	var s Scanner
	if !s.TopLevel() || s.Comment() != -1 || s.Invalid() || s.Incomplete() {
		t.Fatal("scanner zero value")
	}
	line := "列 <- '#;'; x <- r\"--( # ; "
	if got := s.Scan(line); !slices.Equal(got, []int{strings.LastIndex(line, "; x")}) ||
		s.Comment() != -1 || !s.Incomplete() || s.TopLevel() {
		t.Fatalf("opening raw string %v, state %+v", got, s)
	}
	line = " # ; )--\"; f({a; '#'}); y <- # no ; "
	if got := s.Scan(line); !slices.Equal(got, []int{strings.Index(line, "; f"), strings.Index(line, "; y")}) ||
		s.Comment() != strings.Index(line, "# no") || !s.Incomplete() || !s.TopLevel() {
		t.Fatalf("raw closer and comment %v, state %+v", got, s)
	}
	s.Scan("   # continued")
	if !s.Incomplete() || s.Comment() != 3 {
		t.Fatal("lost pending operator across comment")
	}
	s.Scan("  100")
	if s.Incomplete() || s.Invalid() || s.Comment() != -1 {
		t.Fatalf("completed assignment %+v", s)
	}
	for _, code := range []string{")", "(]", "x + ; y", "x <- ;", "fn(1] # bad", "x %oops"} {
		s = Scanner{}
		s.Scan(code)
		if !s.Invalid() || s.Incomplete() {
			t.Errorf("expected structural error in %q", code)
		}
	}
}

func TestRContinuationIndent(t *testing.T) {
	for _, tc := range []struct{ code, want string }{
		{"mean(c(1,", "  "}, {"mean(c(1,\n  2,", "  "}, {"x <- 1", ""},
		{"  f <- function(x) {", "    "}, {"if (x)", "  "}, {"if (x) { # )", "  "},
		{"if (x) {\n  print(x)", "  "}, {"iris |>\n  head() |>", "  "},
		{"iris |> # head\n# choose a value", "  "}, {"\tif (TRUE) {", "\t  "},
		{"  x <- 'a", ""}, {"  r\"(literal", ""}, {"f(\n  ", "  "},
	} {
		if got := Indent(tc.code); got != tc.want {
			t.Errorf("Indent(%q) = %q, want %q", tc.code, got, tc.want)
		}
	}
}
