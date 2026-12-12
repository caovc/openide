package workbench

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestScienceObjectExpression(t *testing.T) {
	for _, tc := range []struct {
		root string
		path []int
		want string
	}{
		{"nested", nil, "nested"},
		{"nested", []int{2}, "nested[[2]]"},
		{".hidden_1", []int{101, 3}, ".hidden_1[[101]][[3]]"},
		{"if", nil, "`if`"},
		{"NA_character_", nil, "`NA_character_`"},
		{".4", nil, "`.4`"},
		{"净 额", []int{1}, "`净 额`[[1]]"},
		{"a`b\\c", []int{7}, "`a\\`b\\\\c`[[7]]"},
		{"..1", nil, "base::get(\"..1\", envir = base::globalenv(), inherits = FALSE)"},
		{"", nil, ""},
		{"a", []int{0}, ""},
	} {
		if got := scienceObjectExpression(tc.root, tc.path); got != tc.want {
			t.Errorf("expression for %q %v = %q, want %q", tc.root, tc.path, got, tc.want)
		}
	}
}

func TestScienceObjectExpressionRoundTripR(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 validates references with Rscript")
	}
	var code strings.Builder
	for _, name := range []string{
		"nested", "if", ".2", "...", "..1", "..12", "净 额", "   ", "a\\`b",
		"x`; stop('oops'); `y", "\"\t\n\r\x1b", "\u007f\u0085\u202e\u2067", "a\u200db",
	} {
		// Build the fixture independently of reference quoting, including
		// bidirectional controls that R refuses as literal source text.
		var points []string
		for _, r := range name {
			points = append(points, strconv.Itoa(int(r)))
		}
		expr := scienceObjectExpression(name, []int{2, 1})
		if strings.ContainsAny(expr, "\r\n\t\x1b\u007f\u0085\u202e\u2067\u200d") {
			t.Fatalf("raw control character in reference %q", expr)
		}
		fmt.Fprintf(&code, "assign(intToUtf8(c(%s)), list(a=1, a=list(42)))\nstopifnot(identical(%s, 42))\n", strings.Join(points, ","), expr)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "Rscript", "--vanilla", "-")
	cmd.Dir, cmd.Stdin = t.TempDir(), strings.NewReader(code.String())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("R reference did not round trip: %v\n%s", err, out)
	}
}
