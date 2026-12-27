package rdebugtable

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWindowReply(t *testing.T) {
	const reply = `"ODF1:52:13:51:13:2:1:1:413a42:e794b2:58:49:integer:31:-:END"`
	w := Window{Name: "same", Row: 50, Column: 12}
	got, err := w.Decode(reply)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "same" || got.Total != 52 || got.TotalColumns != 13 || got.ColumnOffset != 12 || got.Offset != 50 ||
		got.RowNames[0] != "A:B" || got.RowNames[1] != "甲" || got.Columns[0].Label != "I" ||
		got.Columns[0].Name != "X" || got.Columns[0].Type != "integer" || *got.Rows[0][0] != "1" || got.Rows[1][0] != nil {
		t.Fatalf("wrong page %#v", got)
	}
	for _, bad := range []string{
		"", `"ODF1:"`, reply[:len(reply)-1], reply + reply, reply[:len(reply)-5] + `"`,
		strings.Replace(reply, ":51:", ":1:", 1), strings.Replace(reply, ":13:", ":12:", 1),
		strings.Replace(reply, ":52:", ":2147483648:", 1), strings.Replace(reply, ":52:", ":53:", 1),
		strings.Replace(reply, ":31:", ":ff:", 1), strings.Replace(reply, "integer", "double", 1),
		strings.Replace(reply, ":31:", ":00:", 1), strings.Replace(reply, ":31:", ":z:", 1),
		strings.Replace(reply, ":31:", ":"+strings.Repeat("61", 4097)+":", 1),
		strings.Repeat("F", maxResponse+1),
	} {
		if view, err := w.Decode(bad); view != nil || !errors.Is(err, ErrResponse) {
			t.Fatalf("accepted %.50q", bad)
		}
	}
	for name, reason := range map[string]error{"binding": ErrBinding, "type": ErrType, "empty": ErrEmpty, "changed": ErrChanged, "size": ErrSize} {
		if _, err := w.Decode(`"ODF1:` + name + `"`); !errors.Is(err, reason) {
			t.Fatalf("%s returned %v", name, err)
		}
	}
	for _, bad := range []Window{{}, {Name: "x\n"}, {Name: "\xff"}, {Name: "\x00"}, {Name: strings.Repeat("q", 1025)}, {Name: "q", Row: -1}, {Name: "q", Column: maxPosition}} {
		if bad.Expression() != "" {
			t.Fatal("invalid expression")
		}
		if page, _ := bad.Decode(reply); page != nil {
			t.Fatal("invalid page")
		}
	}
}

func TestFrameColumnDisplayZone(t *testing.T) {
	// Even a page of missing values has a defined display zone. Calendar
	// dates and durations do not inherit one from the adjacent timestamp.
	const reply = `"ODF1:1:3:1:1:1:3:0:41::POSIXct:-:42::Date:-:43::difftime:-:END"`
	view, err := (Window{Name: "times"}).Decode(reply)
	if err != nil {
		t.Fatal(err)
	}
	if view.Columns[0].TimeZone != "UTC" || view.Columns[1].TimeZone != "" || view.Columns[2].TimeZone != "" {
		t.Fatalf("wrong frame display zones: %+v", view.Columns)
	}
}

// Run the same expressions as a DAP watch in a clean, private R function.
// Shell quoting cannot alter a source name here or in the debug adapter.
func TestRFrameInspection(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("set OPENIDE_TEST_R=1 to run R")
	}
	const unusual = "q\"); touched <<- TRUE #\\中文"
	windows := []Window{
		{Name: "df"}, {Name: "m", Row: 50, Column: 12}, {Name: "big", Row: 999950},
		{Name: unusual}, {Name: "onlyGlobal"}, {Name: "active"}, {Name: "lazy"}, {Name: "empty"},
		{Name: "huge"}, {Name: "obj"}, {Name: "df", Column: 7}, {Name: "v"}, {Name: "times"},
	}
	var code strings.Builder
	code.WriteString(`
df <- onlyGlobal <- data.frame(id=99L)
touched <- FALSE
poison <- function(...) {touched <<- TRUE;stop("side effect")}
names.bad <- dim.bad <- length.bad <- format.bad <- print.bad <- as.character.bad <- poison
assign("[.bad", poison)
assign("[[.bad", poison)
inspect <- function() {
  df <- data.frame(id = c(1L, NA_integer_), grade = factor(c(NA, "A:B")), d = as.Date("2024-04-01")+0:1,
                   note = c("汉字\n\"\r", ""), price = c(1.25, NaN), check.names = FALSE)
  attr(df[[1L]],"label") <- "病例"
  row.names(df) <- c("甲", "乙")
  df$l <- I(list(NULL, list(1L)))
  df <- unclass(df)
  class(df[[5L]]) <- "bad"
  class(df) <- c("bad", "data.frame")
  m <- matrix(seq_len(51L*13L), nrow=51, dimnames=list(paste0("R",1:51),paste0("C",1:13)))
  big <- data.frame(i=seq_len(1000000L))
  assign("q\"); touched <<- TRUE #\\中文", data.frame(z=42L))
  makeActiveBinding("active", poison, environment())
  delayedAssign("lazy", poison())
  empty <- data.frame(z=integer())
  huge <- data.frame(z=strrep("大", 4097))
  obj <- structure(list(3L), class="bad")
  v <- c(A=4,B=5)
  times <- data.frame(category=factor(c(NA, "", "ok"), exclude=NULL),
                      value=c(NaN+0i, NA_complex_, 1+2i),
                      moment=as.POSIXct("2026-06-01 03:30:00",tz="UTC") + c(0.25,1,2),
                      delta=as.difftime(c(3.5,NA,-2), units="hours"))
  attr(times$moment, "tzone") <- "Asia/Shanghai"
  for (method in c("as.POSIXct.character", "as.POSIXct.Date", "as.POSIXlt.Date",
                   "as.POSIXlt.POSIXct", "format.Date", "format.POSIXlt", "format.POSIXct")) {
    assign(method, poison, envir=.GlobalEnv)
  }
  emit <- function(value) cat('"',value,'"\n',sep="")
`)
	for _, w := range windows {
		code.WriteString("  emit(" + w.Expression() + ")\n")
	}
	code.WriteString("}\ninspect()\nstopifnot(!touched, identical(df$id,99L))\n")
	path := filepath.Join(t.TempDir(), "watch.R")
	if err := os.WriteFile(path, []byte(code.String()), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "Rscript", "--vanilla", path)
	cmd.WaitDelay = 2 * time.Second
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v %.1000s", err, out)
	}
	lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(string(out), "\r\n", "\n")), "\n")
	if len(lines) != len(windows) {
		t.Fatalf("unexpected replies %.700s", out)
	}
	rejects := map[int]error{4: ErrBinding, 5: ErrBinding, 6: ErrBinding, 7: ErrEmpty, 8: ErrSize, 9: ErrType, 10: ErrChanged}
	for k, w := range windows {
		view, err := w.Decode(lines[k])
		if !errors.Is(err, rejects[k]) {
			t.Fatalf("%s got %v from %.280q", w.Name, err, lines[k])
		}
		if err != nil {
			continue
		}
		if k == 0 {
			if view.Total != 2 || view.Columns[0].Label != "病例" || view.RowNames[1] != "乙" ||
				*view.Rows[0][0] != "1" || view.Rows[1][0] != nil || view.Rows[0][1] != nil || *view.Rows[1][1] != "A:B" ||
				*view.Rows[1][2] != "2024-04-02" || *view.Rows[0][3] != "汉字\n\"\r" || *view.Rows[1][3] != "" ||
				*view.Rows[1][4] != "NaN" || *view.Rows[1][5] != "<list>" || !view.Columns[5].Nested {
				t.Fatalf("inspect local frame %.500q", lines[k])
			}
		} else if k == 1 {
			if *view.Rows[0][0] != "663" || view.Columns[0].Name != "C13" || view.RowNames[0] != "R51" {
				t.Fatal(lines[k])
			}
		} else if k == 2 {
			if len(view.Rows) != Rows || *view.Rows[Rows-1][0] != "1000000" || view.RowNames != nil {
				t.Fatal("invalid large table window")
			}
		} else if k == 3 {
			if *view.Rows[0][0] != "42" {
				t.Fatal("binding spelling changed")
			}
		} else if k == 11 && (view.RowNames[1] != "B" || *view.Rows[1][0] != "5") {
			t.Fatal("named vector")
		} else if k == 12 {
			if *view.Rows[0][0] != "<NA>" || *view.Rows[1][0] != "" ||
				*view.Rows[0][1] != "NaN+0i" || view.Rows[1][1] != nil ||
				view.Columns[2].Type != "POSIXct" || view.Columns[2].TimeZone != "UTC" ||
				*view.Rows[0][2] != "2026-06-01 03:30:00.250000 UTC" ||
				view.Columns[3].Type != "difftime" || *view.Rows[0][3] != "3.5 hours" || view.Rows[1][3] != nil {
				t.Fatal(lines[k])
			}
		}
	}
}

// Ark evaluates source in the selected frame. Keep all helper calls inside
// the base closure and measure the remaining namespace lookup independently.
func TestRFrameInspectionLexicalParent(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("set OPENIDE_TEST_R=1 to run R")
	}
	query := Window{Name: "samples"}.Expression()
	code := `
samples <- data.frame(id=99L)
hits <- 0L
ns <- get("::",envir=baseenv())
namespace <- function() { hits <<- hits + 1L; ns }
poison <- function() stop("unexpected helper lookup")
outer <- function() {
  samples <- data.frame(id=22L)
  value <- data.frame(id=11L)
  child <- function() {
    samples <- value
    ` + query + `
  }
  here <- environment()
  makeActiveBinding("::", namespace, here)
  for (name in c(":::", "get", "exists", "parent.frame", "eval", "evalq", "baseenv",
                 "list", "environment", "function", "(")) makeActiveBinding(name, poison, here)
  child()
}
result <- outer()
stopifnot(hits <= 1L, identical(result, "ODF1:1:1:1:1:1:1:0:6964::integer:3131:END"),
          identical(samples$id,99L))
`
	script := filepath.Join(t.TempDir(), "lexical.R")
	if err := os.WriteFile(script, []byte(code), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "Rscript", "--vanilla", script)
	cmd.WaitDelay = 2 * time.Second
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v %.1000s", err, out)
	}
}
