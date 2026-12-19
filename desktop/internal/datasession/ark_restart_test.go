package datasession

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// Run several real lifetimes in the same process so stale state, handles
// or temporary files from the previous kernel are visible to the next one.
// Timing is diagnostic only. An idle machine is needed for comparisons.
func TestArkRepeatedShutdown(t *testing.T) {
	adapter := os.Getenv("OPENIDE_TEST_ARK_ADAPTER")
	if adapter == "" || os.Getenv("OPENIDE_TEST_ARK_RESTART") != "1" {
		t.Skip("set OPENIDE_TEST_ARK_RESTART=1 and OPENIDE_TEST_ARK_ADAPTER")
	}
	tmp, root := t.TempDir(), t.TempDir()
	for _, name := range []string{"TMPDIR", "TEMP", "TMP"} {
		t.Setenv(name, tmp)
	}
	for i := 1; i <= 10; i++ {
		if !t.Run(strconv.Itoa(i), func(t *testing.T) { arkRestartCycle(t, adapter, root, tmp) }) {
			break
		}
	}
}

func arkRestartCycle(t *testing.T, adapter, root, tmp string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	c := NewWithArk(ctx, root, "", func(ctx context.Context) (string, error) { return adapter, ctx.Err() })
	defer func() {
		shutdown, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		if err := c.Wait(shutdown); err != nil {
			t.Errorf("closing session: %v", err)
		}
	}()
	do := func(req Request) Response {
		t.Helper()
		r, err := c.Do(ctx, req)
		if err != nil || !r.OK {
			t.Fatalf("%s: %v %.250s", req.Op, err, r.Error)
		}
		return r
	}
	start := time.Now()
	do(Request{Op: "start", MergeConsole: true})
	first := do(Request{Op: "execute", MergeConsole: true, Code: `stopifnot(interactive(), !exists("oi_previous_cycle", envir=.GlobalEnv, inherits=FALSE))
oi_previous_cycle <- 42L
cat(Sys.getpid())`})
	started := time.Now()
	kernel, err := strconv.Atoi(strings.TrimSpace(first.Output))
	adapterPID := c.process.Pid()
	if err != nil || kernel <= 0 || adapterPID <= 0 || kernel == adapterPID || c.ArkDirectory() == "" {
		t.Fatal("incomplete Ark handshake")
	}
	dir := c.ArkDirectory()
	req := Request{Op: "execute", MergeConsole: true, Code: `stopifnot(identical(readline("Name?"), "测试"), oi_previous_cycle == 42L)
cat("ok\n")`}
	if c.PrepareInterrupt(&req) == nil {
		t.Fatal("missing input handle")
	}
	var ask, answer time.Time
	var replyErr error
	result, err := c.DoInteractive(ctx, req, nil, nil, func(in *InputRequest) {
		ask = time.Now()
		if in.Password || in.Prompt != "Name?" || !answer.IsZero() {
			t.Error("unexpected prompt")
			c.Close()
			return
		}
		replyErr = in.Reply(ctx, "测试")
		answer = time.Now()
	})
	done := time.Now()
	if err != nil || replyErr != nil || ask.IsZero() || answer.IsZero() || !result.OK || strings.TrimSpace(result.Output) != "ok" {
		t.Fatalf("interactive response: %v %v", err, replyErr)
	}
	output := do(Request{Op: "execute", MergeConsole: true, Code: `cat("前言\n\n", strrep("列🧪",40000L),sep="")`}).Output
	if n := len(output); n < 256<<10 || n > 256<<10+4 || !utf8.ValidString(output) || strings.ContainsRune(output, '�') ||
		!strings.HasPrefix(strings.ReplaceAll(output[:30], "\r\n", "\n"), "前言\n\n列🧪") || !strings.HasSuffix(output, "\n…") {
		t.Fatalf("invalid UTF-8 or broken stream boundary at %d bytes", n)
	}
	final := do(Request{Op: "execute", MergeConsole: true, Code: "cat(Sys.getpid())"})
	if strings.TrimSpace(final.Output) != strconv.Itoa(kernel) {
		t.Fatal("long output replaced the kernel")
	}
	rss := func(pid int) string {
		if runtime.GOOS == "linux" {
			data, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "status"))
			if err == nil {
				for line := range strings.SplitSeq(string(data), "\n") {
					if value, ok := strings.CutPrefix(line, "VmRSS:"); ok {
						return strings.TrimSpace(value)
					}
				}
			}
		}
		return "unknown"
	}
	kernelRSS, adapterRSS := rss(kernel), rss(adapterPID)
	closing := time.Now()
	if err := c.Wait(ctx); err != nil {
		t.Fatal(err)
	}
	stopped := time.Now()
	if c.ArkDirectory() != "" || c.ArtifactContext().Err() == nil {
		t.Fatal("closed session is still attached")
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("session directory survived shutdown")
	}
	entries, err := os.ReadDir(tmp)
	if err != nil || len(entries) != 0 {
		t.Fatalf("%d residual temp entries: %v", len(entries), err)
	}
	if runtime.GOOS == "linux" {
		for _, pid := range []int{kernel, adapterPID} {
			if _, err := os.Stat(filepath.Join("/proc", strconv.Itoa(pid))); !os.IsNotExist(err) {
				t.Errorf("process %d survived shutdown", pid)
			}
		}
	}
	t.Logf("start=%dms prompt=%dms response=%dms close=%dms kernel=%s adapter=%s", started.Sub(start).Milliseconds(), ask.Sub(started).Milliseconds(), done.Sub(answer).Milliseconds(), stopped.Sub(closing).Milliseconds(), kernelRSS, adapterRSS)
}
