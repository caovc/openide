package rformat

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func requestForTest(t *testing.T) Request {
	t.Helper()
	r := Request{Root: t.TempDir(), Executable: os.Getenv("OPENIDE_TEST_AIR"), Trusted: func() bool { return true }}
	r.Path = filepath.Join(r.Root, "分析 脚本.R")
	if err := os.WriteFile(r.Path, []byte("x = 45\n"), 0600); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestAirTrustAndPath(t *testing.T) {
	r := requestForTest(t)
	r.Executable = r.Path
	r.Trusted = nil
	if _, err := r.Format(t.Context(), "x=1"); !errors.Is(err, ErrScope) {
		t.Fatal(err)
	}
	r.Trusted = func() bool { return false }
	if _, err := r.Format(t.Context(), "x=1"); !errors.Is(err, ErrScope) {
		t.Fatal(err)
	}
	r.Trusted = func() bool { return true }
	r.Executable = "air"
	if _, err := r.Format(t.Context(), "x=1"); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := r.Format(ctx, "x=1"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := r.Format(t.Context(), strings.Repeat("a", MaxInput+1)); !errors.Is(err, ErrTooLarge) {
		t.Fatal(err)
	}
	if _, err := r.Format(t.Context(), "#\xff"); !errors.Is(err, ErrFormat) {
		t.Fatal(err)
	}
	root, script := r.Root, r.Path
	if _, _, err := r.script(); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{root, "file.R", filepath.Join(root, "missing.R"), requestForTest(t).Path} {
		r.Path = path
		if _, _, err := r.script(); !errors.Is(err, ErrScope) {
			t.Fatalf("%q: %v", path, err)
		}
	}
	link := filepath.Join(root, "link.R")
	if os.Symlink(requestForTest(t).Path, link) == nil {
		r.Path = link
		if _, _, err := r.script(); !errors.Is(err, ErrScope) {
			t.Fatal("outside link accepted")
		}
	}
	r.Path = script
	for _, e := range []Edit{
		{"x=1; y=2", 0, 3}, {"x=1", 1, 2}, {"\x60one\ntwo\x60", 5, 9}, {"r\"(abc\nq\n)\"", 7, 8},
		{"中文", 1, 4}, {"a", -1, 1}, {"a", 0, 3},
		{"f(\n  x=1\n)", 3, 8}, {"f <- function(\n  x=1\n) x", 15, 20},
		{"v[\n  drop=TRUE\n]", 3, 14}, {"a +\n  b=1", 4, 9},
		{"if (ok) {\n  x=1\n}", 0, 9}, {"f(\n  x\n)", 0, 2},
	} {
		if _, err := r.Edit(t.Context(), e); !errors.Is(err, ErrSelection) {
			t.Fatalf("%+v: %v", e, err)
		}
	}
}

func TestAirProtectedSelections(t *testing.T) {
	for _, before := range []string{
		"# fmt: skip file\nx= 1\n",
		"x <- 2\n# fmt: skip\n",
		"##fmt:skip\n # why\n\n",
		"# fmt: skip\nfn = function(a) {\n  b= 1\n",
		"if (ok) {\n  # fmt: skip\n",
	} {
		if err := checkStatementStart(before); !errors.Is(err, ErrDirective) {
			t.Fatalf("unprotected %q: %v", before, err)
		}
	}
	for _, before := range []string{
		"# fmt: skip\nz=1\n",
		"# fmt: skip\nfn = function(a) {\n  b= 1\n}\n",
		"x <- r\"(a\n# fmt: skip file\n)\"\n",
		"x <- '# fmt: skip file'\n",
	} {
		if err := checkStatementStart(before); err != nil {
			t.Fatalf("unexpected protection in %q: %v", before, err)
		}
	}
}

func TestAirOffsetsAndIndent(t *testing.T) {
	for _, item := range []struct{ src, out string }{
		{"@x=1", "@x <- 1\n"},
		{"a=@ 2", "a <-@ 2\n"},
		{"x=1; y=@ 3", "x <- 1\ny <-@ 3\n"},
		{"  甲=@ 1", "甲 <-@ 1\n"},
		{"数=   @值", "数 <- @值\n"},
		{"x + 1@", "x + 1\n@"},
		{"x + 1\n@", "x + 1\n@"},
	} {
		from, _, _ := strings.Cut(item.src, "@")
		to, _, _ := strings.Cut(item.out, "@")
		src, out := strings.Replace(item.src, "@", "", 1), strings.Replace(item.out, "@", "", 1)
		if at := caretOffset(src, out, len(from)); at != len(to) || !utf8.ValidString(out[:at]) {
			t.Fatalf("%q -> %q = %d want %d", item.src, item.out, at, len(to))
		}
	}
	in := "z <- r\"--(一\n  two\n)--\"\nx <- 1\n\ny <- 'one\ntwo'"
	out, err := reindent(in, "  ")
	if err != nil || out != "  z <- r\"--(一\n  two\n)--\"\n  x <- 1\n\n  y <- 'one\ntwo'" {
		t.Fatalf("reindent: %q, %v", out, err)
	}
	if _, err := reindent(strings.Repeat("a\n", 2050), strings.Repeat(" ", 4096)); !errors.Is(err, ErrTooLarge) {
		t.Fatal(err)
	}
}

func TestAirExecutable(t *testing.T) {
	r := requestForTest(t)
	if r.Executable == "" {
		t.Skip("set OPENIDE_TEST_AIR to the absolute path of Posit Air")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	src := "值=   2 # 注释\nx=  sum(值,3)"
	got, err := r.Edit(ctx, Edit{src, len("值=   "), len("值=   ")})
	want := "值 <- 2 # 注释\nx <- sum(值, 3)\n"
	if err != nil || got.Text != want || got.Caret != len("值 <- ") || got.Anchor != got.Caret {
		t.Fatalf("whole document = %+v %v", got, err)
	}
	const pre = "if (TRUE) {\n"
	const body = "  结果= 1\n  b= 2\n"
	const after = "  keep=  7\n}\n"
	selected, err := r.Edit(ctx, Edit{pre + body + after, len(pre + body), len(pre)})
	const part = "  结果 <- 1\n  b <- 2\n"
	if err != nil || selected != (Edit{pre + part + after, len(pre + part), len(pre)}) {
		t.Fatalf("reversed range = %+v %v", selected, err)
	}
	const blank = " \n  x= 2"
	rangeEdit, err := r.Edit(ctx, Edit{pre + blank + "\n}\n", len(pre), len(pre + blank)})
	if err != nil || rangeEdit.Text != pre+"  x <- 2\n}\n" {
		t.Fatalf("leading whitespace-only line: %q %v", rangeEdit.Text, err)
	}
	const before = "x <- 2\n# fmt: skip\n"
	const protected = before + "y=  2\n"
	for _, start := range []int{len(before), len("x <- 2\n")} {
		if _, err := r.Edit(ctx, Edit{protected, start, len(protected)}); !errors.Is(err, ErrDirective) {
			t.Fatalf("skip directive ignored: %v", err)
		}
	}
	if file, err := r.Edit(ctx, Edit{protected, 0, 0}); err != nil || file.Text != protected {
		t.Fatalf("Air lost a directive: %q %v", file.Text, err)
	}
	if disk, err := os.ReadFile(r.Path); err != nil || string(disk) != "x = 45\n" {
		t.Fatal("formatter touched the on-disk script")
	}
	if _, err := r.Format(ctx, "secret_value = ("); !errors.Is(err, ErrFormat) || strings.Contains(err.Error(), "secret_value") {
		t.Fatalf("parse error: %v", err)
	}
	if err := os.WriteFile(filepath.Join(r.Root, "air.toml"), []byte("[format]\nindent-width = 4\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if out, err := r.Format(ctx, "if(ok){x=2}"); err != nil || !strings.Contains(out, "\n    x <- 2\n") {
		t.Fatalf("project config = %q %v", out, err)
	}
	r.Path = filepath.Join(r.Root, "script.Rscript")
	if err := os.WriteFile(r.Path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if out, err := r.Format(ctx, "y=3"); err != nil || out != "y <- 3\n" {
		t.Fatalf("Rscript = %q %v", out, err)
	}
	calls := 0
	r.Trusted = func() bool { calls++; return calls < 3 }
	if _, err := r.Format(ctx, "x=3"); !errors.Is(err, ErrScope) {
		t.Fatalf("lost trust: %v", err)
	}
}
