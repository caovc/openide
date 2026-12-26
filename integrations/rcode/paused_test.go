package rcode

import "testing"

func TestPausedExpression(t *testing.T) {
	for _, source := range []string{
		"x <- 1; x + 1", "净额 <- 1\n净额 * 2",
		"ifelse(TRUE, count, 0)", "列if + for.列", "`if` + `{`",
		"browser", "debugonce", "print(debug)", "isdebugged(h)", "undebug(h)",
		"debug_flag <- TRUE", "debug <- 1; debug + 1", "browser\n(x)",
		"obj$debug('message')", "x@browser()", "obj$`debugonce`(item)",
		`list("if" = identity)$"if"(42L)`, `list("if" = identity)$"\151f"(42L)`,
		`list("for" = identity)$"\146or"(42L)`, `(logger@"while")(42L)`,
		"logger@`\\173`(42L)", `logger$r"(repeat)"(42L)`,
		`(function() "if")()`, `(function() "\151f")()`, `(function() "\142rowser")()`,
		`(function(debug) debug)(42L)`, `(\(debugonce) (debugonce))(2)`,
		`((function() function() ((browser))))()()`, `(function() base::debug)()`,
		"(function()\n # value\n \"debug\")()",
		"f(debug = TRUE)", "print('browser()')", "# debug(f)\ncount",
		`(function(tag) function(n) n + 1)("if")(2)`,
		`(function(tag) function(n) n+1)(debug)(2)`,
		`(function(debug) (debug + 1))(2)`, `(function(browser) (browser * 2))(3)`,
		`(function(debugonce) (debugonce + 1))(4)`, `(\(debugonce) (debugonce + 1))(4)`,
		`(function(debug = identity) (1L))(3)`, `function(x) { if (debug) (x+1) }`,
		`label("debug")(2)`, `(label(("browser")))(2)`, `label('\\151f')(3)`,
		`label("\151f")(3)`, `label("\x62rowser")(3)`, `label(("debugonce"))(3)`,
		`"\151f"`, `r"(\151f)"(1)`, `"\\151f"(1)`, `"\151fx"(1)`,
		`"\x69f_else"(TRUE,1,2)`, "obj$`\\144ebug`(1)",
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
		`(function(x) (base::browser)())(1)`, `function(x) { if (x) (debugonce)(h) }`,
		`(function() browser())()`, `(function() ("\142rowser")())()`, `(function() (debug)(f))()`,
		`(\() ((base::debugonce))(f))()`, `(function() function() ((browser))())()()`,
		`(function() "if"(TRUE,3L,4L))()`, `(base::"\151f")(TRUE,3L,4L)`,
		`list("if" = identity)$"if"(browser())`, `(logger@"while")((debug)(f))`,
		"f <- function(x) { browser(); x }; f(6L)", "(function() {debug(h); h(3L)})()",
		"{ x <- 1; browser() }", "list(browser # pause\n())",
		"('debugonce')(h)", "r\"--(browser)--\"()",
		`"\151f"(TRUE,3L,4L)`, `"\x69f"(TRUE,3L,4L)`, `"\u0069f"(TRUE,3L,4L)`,
		`"\U00000069f"(TRUE,3L,4L)`, `"\u{69}f"(TRUE,3L,4L)`, `"\U{69}f"(TRUE,3L,4L)`,
		`"\173"(3L,4L)`, `'\x7b'(3L,4L)`, "`\\151f`(TRUE,3L,4L)",
		`"\151\146"(TRUE,3L,4L)`, `("f\157r")(x,seq(3),x)`,
		`"\142rowser"()`, `base::"\x62rowser"()`, `(("\u0064ebug"))(f)`,
		`f <- function() { ("debug\157nce")(h); h() }; f()`,
		"base::`\\x62rowser`()", "base::\n (`\\144ebug`)(f)", "x <-\n ('debugonce')(h)",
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
