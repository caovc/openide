package datasession

import (
	"context"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Exercise one live kernel through the desktop protocol. The adapter has its
// own PID, so compare the PID reported by R across independent submissions.
func TestArkSessionIntegration(t *testing.T) {
	adapter := os.Getenv("OPENIDE_TEST_ARK_ADAPTER")
	if adapter == "" {
		t.Skip("set OPENIDE_TEST_ARK_ADAPTER to the absolute path of openide-ark-lsp")
	}
	if !filepath.IsAbs(adapter) {
		t.Fatal("OPENIDE_TEST_ARK_ADAPTER must be an absolute path")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	c := NewWithArk(ctx, t.TempDir(), "", func(ctx context.Context) (string, error) {
		return adapter, ctx.Err()
	})
	t.Cleanup(func() {
		shutdown, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		if err := c.Wait(shutdown); err != nil {
			t.Errorf("Ark shutdown: %v", err)
		}
	})
	do := func(req Request) Response {
		t.Helper()
		reply, err := c.Do(ctx, req)
		if err != nil || !reply.OK {
			t.Fatalf("Ark %s failed: %v %s\n%.1200s", req.Op, err, reply.Error, reply.Log)
		}
		return reply
	}
	start := do(Request{Op: "start", MergeConsole: true})
	if !strings.Contains(start.Output, "The R Foundation for Statistical Computing") {
		t.Fatal("missing R welcome on explicit start")
	}
	launcher, version := c.ArkInstallation()
	if !filepath.IsAbs(launcher) || launcher != start.RScriptPath || version == "" || version != start.RVersion {
		t.Fatalf("Ark did not report its own interpreter: %q %q", launcher, version)
	}
	if info, err := os.Stat(launcher); err != nil || !info.Mode().IsRegular() {
		t.Fatalf("reported Rscript is not installed: %q (%v)", launcher, err)
	}
	first := do(Request{Op: "execute", Code: `stopifnot(isTRUE(interactive()), identical(as.character(getRversion()), ` + strconv.Quote(version) + `))
ark_step <- 7L
ark_rows <- data.frame(id = 1:5, label = paste0("row-", 1:5))
cat(Sys.getpid())`})
	pid, err := strconv.Atoi(strings.TrimSpace(first.Output))
	if err != nil || pid <= 0 || pid == c.process.Pid() {
		t.Fatalf("expected the Ark kernel PID, got %q (adapter PID %d)", first.Output, c.process.Pid())
	}
	merged := do(Request{Op: "execute", MergeConsole: true, Code: `ark_rows$id <- ark_rows$id + ark_step
cat("before:")
message("ark-message")
cat("after\n")`})
	if strings.ReplaceAll(merged.Output, "\r\n", "\n") != "before:ark-message\nafter\n" || strings.Contains(merged.Log, "ark-message") {
		t.Fatalf("unexpected console stream: output %q log %q", merged.Output, merged.Log)
	}
	objects := do(Request{Op: "objects"}).Objects
	if !slices.ContainsFunc(objects, func(o Object) bool {
		return o.Name == "ark_rows" && o.Table && o.Rows == 5 && o.Columns == 2
	}) || !slices.ContainsFunc(objects, func(o Object) bool { return o.Name == "ark_step" && !o.Table }) {
		t.Fatalf("missing workspace objects after the second submission: %+v", objects)
	}
	for _, offset := range []int{0, 2, 4} {
		page := do(Request{Op: "table", Name: "ark_rows", StableOnly: true, Offset: offset, Limit: 2}).Table
		if page == nil || page.Total != 5 || page.Offset != offset || len(page.Rows) != min(2, 5-offset) ||
			len(page.Columns) != 2 || page.Columns[0].Name != "id" || page.Columns[1].Name != "label" {
			t.Fatalf("unexpected Ark table page at offset %d: %+v", offset, page)
		}
		for i, row := range page.Rows {
			n := offset + i + 1
			if row[0] == nil || *row[0] != strconv.Itoa(n+7) || row[1] == nil || *row[1] != "row-"+strconv.Itoa(n) {
				t.Fatalf("unexpected data at source row %d", n)
			}
		}
	}

	plots := do(Request{Op: "execute", Code: "graphics::plot(ark_rows$id)"}).Plots
	if len(plots) != 1 {
		t.Fatalf("expected one plot from Ark, got %d", len(plots))
	}
	file, err := os.Open(plots[0])
	if err != nil {
		t.Fatal(err)
	}
	plot, err := png.Decode(file)
	file.Close()
	if err != nil || plot.Bounds().Empty() {
		t.Fatalf("invalid Ark plot: %v", err)
	}
	help := do(Request{Op: "help", Name: "base", Query: "mean"})
	if help.Document == nil || help.Document.Kind != "topic" || help.Document.Package != "base" ||
		help.Document.Topic != "mean" || !strings.Contains(help.Help, "mean") {
		t.Fatal("missing base::mean documentation")
	}
	packages := do(Request{Op: "packages"}).Packages
	if !slices.ContainsFunc(packages, func(p Package) bool { return p.Name == "base" && p.Loaded && p.Version != "" }) {
		t.Fatal("the Ark package list did not include the loaded base package")
	}

	failed, err := c.Do(ctx, Request{Op: "execute", Code: `stop("ark-test-error")`})
	if err != nil || failed.OK || !strings.Contains(failed.Error, "ark-test-error") {
		t.Fatalf("R evaluation error was not returned in its own frame: %v %q", err, failed.Error)
	}
	checkPID := func(code string) {
		t.Helper()
		reply := do(Request{Op: "execute", Code: code + "\nstopifnot(isTRUE(interactive()))\ncat(Sys.getpid())"})
		if strings.TrimSpace(reply.Output) != strconv.Itoa(pid) {
			t.Fatalf("expected original kernel PID %d, got %q", pid, reply.Output)
		}
	}
	checkPID("stopifnot(ark_step == 7L, ark_rows$id[5] == 12L)")
	cleared := do(Request{Op: "clearObjects", ExpectedObjects: []string{"ark_step", "ark_rows"}})
	if len(cleared.Objects) != 0 || len(do(Request{Op: "objects"}).Objects) != 0 {
		t.Fatal("clearObjects left user objects behind")
	}
	checkPID(`stopifnot(!exists("ark_rows", inherits = FALSE), !exists("ark_step", inherits = FALSE))
ark_ready <- 6L * 7L
stopifnot(ark_ready == 42L)`)
}

// Hold each readline until its preceding output has reached the host. This
// exercises streaming without assuming how long a command or a disk write takes.
func TestArkSessionInteractiveIntegration(t *testing.T) {
	adapter := os.Getenv("OPENIDE_TEST_ARK_ADAPTER")
	if adapter == "" {
		t.Skip("set OPENIDE_TEST_ARK_ADAPTER to a built openide-ark-lsp")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	c := arkTestClient(t, "", func(context.Context) (string, error) { return adapter, nil })
	req := Request{Op: "execute", MergeConsole: true, Code: `cat("first:")
message("notice")
stopifnot(identical(readline("Name?"), "测试"))
cat("second\n")
stopifnot(nchar(getOption("askpass")("Secret?")) == 8L)
cat("done\n")`}
	if c.PrepareInterrupt(&req) == nil {
		t.Fatal("missing Ark interrupt")
	}
	type result struct {
		reply Response
		err   error
	}
	output := make(chan string, 8)
	prompts := make(chan *InputRequest, 2)
	complete := make(chan result, 1)
	go func() {
		r, err := c.DoInteractive(ctx, req, func(string) {},
			func(s string) { output <- strings.ReplaceAll(s, "\r\n", "\n") },
			func(in *InputRequest) { prompts <- in })
		complete <- result{r, err}
	}()
	respond := func(prompt string, password bool, want, value string) {
		t.Helper()
		var in *InputRequest
		var preview string
		for in == nil || preview != want {
			select {
			case in = <-prompts:
				if in.Prompt != prompt || in.Password != password {
					t.Fatal("incorrect input prompt or password flag")
				}
			case preview = <-output:
				if !strings.HasPrefix(want, preview) {
					t.Fatal("expected cumulative output without input echo")
				}
			case r := <-complete:
				t.Fatalf("Ark returned before %s: %v %s", prompt, r.err, r.reply.Error)
			case <-ctx.Done():
				t.Fatalf("timed out waiting for %s and its preceding console output", prompt)
			}
		}
		if err := in.Reply(ctx, value); err != nil {
			t.Fatal(err)
		}
		if err := in.Reply(ctx, "duplicate"); err != os.ErrClosed {
			t.Fatal("input token was reusable")
		}
	}
	respond("Name?", false, "first:notice\n", "测试")
	respond("Secret?", true, "first:notice\nsecond\n", " opaque ")
	select {
	case r := <-complete:
		if r.err != nil || !r.reply.OK || strings.ReplaceAll(r.reply.Output, "\r\n", "\n") != "first:notice\nsecond\ndone\n" ||
			strings.Contains(r.reply.Log, "opaque") || strings.Contains(r.reply.Error, "opaque") {
			t.Fatalf("unexpected final console response: %v, success=%t", r.err, r.reply.OK)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	req = Request{Op: "execute", MergeConsole: true, Code: `interrupted_value <- readline("Cancel?")`}
	token := c.PrepareInterrupt(&req)
	var late *InputRequest
	var sendErr error
	reply, err := c.DoInteractive(ctx, req, nil, nil, func(r *InputRequest) {
		late = r
		sendErr = token.Send(ctx)
	})
	if err != nil || sendErr != nil || late == nil || reply.OK || !reply.Interrupted {
		t.Fatalf("interrupt while awaiting input: %v, %v, interrupted=%t", err, sendErr, reply.Interrupted)
	}
	if late.Reply(ctx, "expired") != os.ErrClosed {
		t.Fatal("accepted a reply after interrupt")
	}
	next, err := c.Do(ctx, Request{Op: "execute", Code: `stopifnot(!exists("interrupted_value", inherits = FALSE)); cat(42)`})
	if err != nil || !next.OK || next.Output != "42" {
		t.Fatalf("Ark failed after interrupting readline: %v", err)
	}
}

// These base-R helpers use the same stdin channel in different ways. Menu
// choices are printed separately from the prompt, scan requests more lines
// and a blank response can be a meaningful default.
func TestArkSessionInputHelpers(t *testing.T) {
	adapter := os.Getenv("OPENIDE_TEST_ARK_ADAPTER")
	if adapter == "" {
		t.Skip("set OPENIDE_TEST_ARK_ADAPTER to a built openide-ark-lsp")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	c := arkTestClient(t, "", func(context.Context) (string, error) { return adapter, nil })
	req := Request{Op: "execute", MergeConsole: true, Code: `idx <- utils::menu(c("first","second"), graphics = FALSE)
proceed <- utils::askYesNo("Continue?", default = TRUE)
values <- scan(what = integer(), quiet = TRUE)
stopifnot(idx == 2, isTRUE(proceed), identical(values, c(1L, 3L, 5L)))
cat("done")`}
	interrupt := c.PrepareInterrupt(&req)
	answers := []string{"2", "", "1 3 5", ""}
	var sendErr error
	reply, err := c.DoInteractive(ctx, req, func(string) {}, nil, func(in *InputRequest) {
		if len(answers) == 0 || in.Password {
			t.Error("unexpected additional input or password request")
			sendErr = interrupt.Send(ctx)
			return
		}
		sendErr = in.Reply(ctx, answers[0])
		answers = answers[1:]
	})
	if err != nil || sendErr != nil || !reply.OK || len(answers) != 0 || !strings.Contains(reply.Output, "second") || !strings.HasSuffix(reply.Output, "done") {
		t.Fatalf("failed to answer R menu, yes/no or scan: %v, %v, %s", err, sendErr, reply.Error)
	}
}
