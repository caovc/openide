package rcode

import "testing"

func TestPausedExpression(t *testing.T) {
	for _, source := range []string{
		"x <- 1; x + 1", "净额 <- 1\n净额 * 2",
		"ifelse(TRUE, count, 0)", "列if + for.列", "`if` + `{`",
		"browser", "debugonce", "print(debug)", "isdebugged(h)", "undebug(h)",
		"debug_flag <- TRUE", "debug <- 1; debug + 1", "browser\n(x)",
		"obj$debug('message')", "x@browser()", "obj$`debugonce`(item)",
		"f(debug = TRUE)", "print('browser()')", "# debug(f)\ncount",
		"f <- function() { print('debug(h)'); `if`(TRUE, 5, 0) }; f()",
		"`if`\n(count)", "'if'; (count)", "print(\"while\")", "x <- 'if('",
		"x %if{% y", `"if (TRUE) {"`, `r"---( } if for )---"`,
		"# if (TRUE) {\n 'hello \\' { '", "count # }",
		"f2 <- function() {if (TRUE) {count <<- count + 1}; count}; f2()",
		"(function(){count+1})()", "(\\(x) { x*2 })(21)",
	} {
		if got, ok := PausedExpression(source); !ok || got != source {
			t.Errorf("changed %q to %q (%v)", source, got, ok)
		}
	}
	for source, want := range map[string]string{
		"{ count <- count + 100L; count }":         "count <- count + 100L; count",
		"{\n  净额 <- 1\n  净额 * 2\n}":                "净额 <- 1\n  净额 * 2",
		"# example\n{ x <- '}' # }\n x } # after":  "x <- '}' # }\n x",
		"{ f <- function() { if (TRUE) 1 }; f() }": "f <- function() { if (TRUE) 1 }; f()",
		"{}": "NULL", "{ # no statements\n}": "NULL",
	} {
		if got, ok := PausedExpression(source); !ok || got != want {
			t.Errorf("unwrapping %q got %q (%v), want %q", source, got, ok, want)
		}
	}
	for _, source := range []string{
		"if (TRUE) count else 2L", "count <- if (FALSE) 1L else 2L",
		"browser()", "base::browser()", "base::`browser`()", "((browser))()",
		"debugonce(h); h(6L)", "base::debug(h); h(6L)", "debug(h)", "debugonce(h)",
		"f <- function(x) { browser(); x }; f(6L)", "(function() {debug(h); h(3L)})()",
		"{ x <- 1; browser() }", "list(browser # pause\n())",
		"('debugonce')(h)", "r\"--(browser)--\"()",
		"`if`(TRUE,count,23)", "base::`{`(count,23)", "(`if`)(TRUE,count,23)",
		"\"if\"(TRUE,count,23)", "'{'(count,23)", "r\"--(while)--\"(TRUE,count)",
		"f(\n  `if` # comment\n  (TRUE,count,23))",
		"for(i in 1:2) count <- count+1L", "while(count < 2) count <- count+1",
		"repeat {break}", "count <- { count + 1 }", "({ count })",
		"{if (TRUE) 1}", "foo(); {x}", "{x} + 2", "{x}; y", "{x} # then\ny", "{x} + {y}",
		"{ {x} }", "{x", "{ x # }", "{ /print count }", "f <- function() {1}; if (TRUE) f()",
		"base::eval(base::quote({count <- 5}),base::environment())",
	} {
		if got, ok := PausedExpression(source); ok || got != "" {
			t.Errorf("accepted %q as %q", source, got)
		}
	}
}
