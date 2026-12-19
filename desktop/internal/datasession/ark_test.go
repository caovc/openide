package datasession

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/integrations"
)

// TestMain doubles as an isolated adapter and a version-manager probe. Neither
// transport nor cancellation tests require a local R or a network connection.
func TestMain(m *testing.M) {
	if mode := os.Getenv("OPENIDE_DATASESSION_STUB"); mode != "" && len(os.Args) > 1 {
		switch os.Args[1] {
		case "--session":
			os.Exit(arkTestAdapter(mode))
		case "--vanilla":
			if os.Getenv("R_HOME") != "" || os.Getenv("RHOME") != "" || os.Getenv("R_ARCH") != "" {
				os.Exit(2)
			}
			fmt.Print(os.Getenv("OPENIDE_TEST_PROBE_HOME"))
			os.Exit(0)
		}
	}
	os.Exit(m.Run())
}

func arkTestAdapter(mode string) int {
	prefix := os.Getenv("OPENIDE_REPLY_PREFIX")
	if len(os.Args) != 3 || prefix == "" || os.Getenv("OPENIDE_ARK_ATTACH") != "" || !filepath.IsAbs(os.Args[2]) {
		return 2
	}
	dir := os.Args[2]
	script, err := os.ReadFile(filepath.Join(dir, "session.R"))
	if err != nil || string(script) != integrations.R.Script {
		return 3
	}
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() || runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		return 4
	}
	in := bufio.NewScanner(os.Stdin)
	for next := 1; in.Scan(); next++ {
		var req struct {
			Request
			Interruptible bool
		}
		if json.Unmarshal(in.Bytes(), &req) != nil || req.ID != next || req.Op == "arkInterrupt" {
			return 5
		}
		resp := Response{ID: next, OK: true}
		if next == 1 {
			if req.Op != "start" || req.Interruptible {
				return 6
			}
			resp.Output = strconv.FormatBool(req.MergeConsole)
			resp.RScriptPath = filepath.Join(os.Getenv("R_HOME"), "bin", "Rscript")
			resp.RVersion = "4.5.0"
			resp.OK = mode != "fail"
		} else if req.Code == "wait" {
			if !req.Interruptible {
				return 7
			}
			fmt.Printf("%s{\"id\":%d,\"executingPID\":%d}\n", prefix, next, os.Getpid())
			var interrupt map[string]any
			if !in.Scan() || json.Unmarshal(in.Bytes(), &interrupt) != nil || len(interrupt) != 2 || interrupt["op"] != "arkInterrupt" || interrupt["id"] != float64(next) {
				return 8
			}
			resp.OK, resp.Interrupted = false, true
		} else {
			resp.Output = os.Getenv("R_HOME")
		}
		b, _ := json.Marshal(resp)
		fmt.Println(prefix + string(b))
		if req.Op == "stop" || !resp.OK && !resp.Interrupted {
			return 0
		}
	}
	return 0
}

func arkTestClient(t *testing.T, launcher string, resolve func(context.Context) (string, error)) *Client {
	t.Helper()
	c := NewWithArk(t.Context(), t.TempDir(), launcher, resolve)
	t.Cleanup(func() {
		closeCtx, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		if err := c.Wait(closeCtx); err != nil {
			t.Errorf("joining Ark: %v", err)
		}
	})
	return c
}

func TestArkTransport(t *testing.T) {
	t.Setenv("OPENIDE_DATASESSION_STUB", "session")
	t.Setenv("OPENIDE_ARK_ATTACH", "must-not-attach")
	t.Setenv("R_HOME", t.TempDir())
	calls := 0
	c := arkTestClient(t, "", func(context.Context) (string, error) {
		calls++
		return os.Executable()
	})
	if c.ArkDirectory() != "" || calls != 0 {
		t.Fatal("Ark started before the first request")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	req := Request{Op: "execute", Code: "wait", MergeConsole: true}
	token := c.PrepareInterrupt(&req)
	if token == nil {
		t.Fatal("missing Ark interrupt")
	}
	early := make(chan error, 1)
	go func() { early <- token.Send(ctx) }()
	var dir, banner string
	reply, err := c.DoWithStartup(ctx, req, func(text string) {
		dir, banner = c.ArkDirectory(), text
		if path, version := c.ArkInstallation(); path != filepath.Join(os.Getenv("R_HOME"), "bin", "Rscript") || version != "4.5.0" {
			t.Errorf("implicit startup did not publish the selected interpreter: %q %q", path, version)
		}
	})
	if err != nil || reply.OK || !reply.Interrupted || dir == "" || banner != "true" || calls != 1 {
		t.Fatalf("Ark interrupt or implicit startup failed: %v, banner=%q, interrupted=%t", err, banner, reply.Interrupted)
	}
	select {
	case err := <-early:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if err := token.Send(ctx); err != nil {
		t.Fatal(err)
	}
	r, err := c.Do(ctx, Request{Op: "objects"})
	if err != nil || !r.OK || r.Output != os.Getenv("R_HOME") || calls != 1 || c.ArkDirectory() != dir {
		t.Fatalf("late interrupt affected next request: %v", err)
	}
	if r, err := c.Do(ctx, Request{Op: "stop"}); err != nil || !r.OK || c.ArkDirectory() != "" {
		t.Fatalf("stale Ark directory after stop: %v", err)
	}
	if err := c.Wait(ctx); err != nil {
		t.Fatal(err)
	}
	if path, version := c.ArkInstallation(); path != "" || version != "" {
		t.Fatal("closed client still advertised an R installation")
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("private session directory survived shutdown: %v", err)
	}
}

func TestArkLibraryPathsFollowHome(t *testing.T) {
	old, selected, custom := t.TempDir(), t.TempDir(), t.TempDir()
	paths := func(parts ...string) string { return strings.Join(parts, string(os.PathListSeparator)) }
	site := filepath.Join(selected, "site-library")
	inherited := []string{
		"R_HOME=" + old, "RHOME=" + custom,
		"R_LIBS_SITE=" + paths(custom, filepath.Join(old, "site-library"), site),
		"R_LIBS_USER=" + custom,
		"LD_LIBRARY_PATH=" + paths(filepath.Join(old, "lib"), custom),
		"DYLD_LIBRARY_PATH=" + custom,
	}
	extra := map[string]string{}
	arkLibraryPaths(extra, selected, inherited)
	if len(extra) != 2 || extra["R_LIBS_SITE"] != paths(custom, site) ||
		extra["LD_LIBRARY_PATH"] != paths(filepath.Join(selected, "lib"), custom) {
		t.Fatalf("unexpected library overrides: %v", extra)
	}
	unchanged := map[string]string{}
	arkLibraryPaths(unchanged, old, inherited)
	if len(unchanged) != 0 {
		t.Fatal("selecting the inherited R changed its library order")
	}
}

func TestArkLibraryPathsFollowHomeAliases(t *testing.T) {
	old, selected, custom := t.TempDir(), t.TempDir(), t.TempDir()
	link := filepath.Join(t.TempDir(), "R-current")
	if err := os.Symlink(old, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	for _, name := range []string{"site-library", "lib"} {
		if err := os.Mkdir(filepath.Join(old, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	paths := func(parts ...string) string { return strings.Join(parts, string(os.PathListSeparator)) }
	for _, pair := range []struct{ name, home, libraries string }{
		{"home link", link, old},
		{"library links", old, link},
	} {
		t.Run(pair.name, func(t *testing.T) {
			inherited := []string{
				"RHOME=" + pair.home,
				"R_LIBS_SITE=" + paths(custom, filepath.Join(pair.libraries, "site-library"), "user"),
				"LD_LIBRARY_PATH=" + paths(filepath.Join(pair.libraries, "lib"), custom),
			}
			extra := map[string]string{}
			arkLibraryPaths(extra, selected, inherited)
			if len(extra) != 2 || extra["R_LIBS_SITE"] != paths(custom, filepath.Join(selected, "site-library"), "user") ||
				extra["LD_LIBRARY_PATH"] != paths(filepath.Join(selected, "lib"), custom) {
				t.Fatalf("wrong library directories for aliased R: %v", extra)
			}
			unchanged := map[string]string{}
			arkLibraryPaths(unchanged, pair.libraries, inherited)
			if len(unchanged) != 0 {
				t.Fatalf("the same installation changed inherited aliases: %v", unchanged)
			}
		})
	}
}

func TestRProcessEnvironment(t *testing.T) {
	home, old := t.TempDir(), t.TempDir()
	for _, path := range []string{"library/base/DESCRIPTION", filepath.Join("bin", rLauncherName())} {
		name := filepath.Join(home, path)
		if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, nil, 0700); err != nil {
			t.Fatal(err)
		}
	}
	launcher := filepath.Join(home, "bin", rLauncherName())
	t.Setenv("R_HOME", home)
	if selected, err := DiscoverRProcessLauncher(t.Context()); err != nil || selected != launcher {
		t.Fatalf("R_HOME lost precedence over PATH: %q %v", selected, err)
	}
	t.Setenv("R_HOME", old)
	if _, err := DiscoverRProcessLauncher(t.Context()); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("invalid explicit R_HOME silently chose another installation: %v", err)
	}
	t.Setenv("RHOME", old)
	t.Setenv("R_LIBS_SITE", filepath.Join(old, "site-library"))
	t.Setenv("LD_LIBRARY_PATH", filepath.Join(old, "lib"))
	before := os.Getenv("PATH")
	env, err := RProcessEnvironment(t.Context(), launcher)
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := filepath.EvalSymlinks(home)
	if err != nil {
		t.Fatal(err)
	}
	if env["R_HOME"] != resolved || env["RHOME"] != resolved || env["R_LIBS_SITE"] != filepath.Join(resolved, "site-library") ||
		env["LD_LIBRARY_PATH"] != filepath.Join(resolved, "lib") || filepath.SplitList(env["PATH"])[0] != filepath.Join(resolved, "bin") {
		t.Fatalf("child did not select %s", resolved)
	}
	if _, ok := env["OPENIDE_ARK_ATTACH"]; ok || os.Getenv("RHOME") != old || os.Getenv("PATH") != before {
		t.Fatal("Ark transport or process environment leaked")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := RProcessEnvironment(ctx, launcher); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled launch: %v", err)
	}
}

func TestArkSelectedRHome(t *testing.T) {
	t.Setenv("OPENIDE_DATASESSION_STUB", "session")
	t.Setenv("R_HOME", t.TempDir())
	t.Setenv("RHOME", t.TempDir())
	t.Setenv("R_ARCH", "old")
	home := filepath.Join(t.TempDir(), "R 选择")
	for _, path := range []string{"library/base/DESCRIPTION", "bin/Rscript.exe"} {
		name := filepath.Join(home, path)
		if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, nil, 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("OPENIDE_TEST_PROBE_HOME", home)
	probe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	resolver := func(context.Context) (string, error) { return probe, nil }
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	for _, launcher := range []string{filepath.Join(home, "bin", "Rscript.exe"), probe} {
		c := arkTestClient(t, launcher, resolver)
		r, err := c.DoWithStartup(ctx, Request{Op: "objects"}, func(string) {})
		if err != nil || !r.OK || r.Output != home {
			t.Fatalf("selected R home lost: %v %q", err, r.Output)
		}
		c.Close()
		if c.ArkDirectory() != "" {
			t.Fatal("closed client still advertised a kernel")
		}
	}
	for _, invalid := range []string{"relative", t.TempDir(), home + "\n" + home, strings.Repeat("A", 24000)} {
		t.Setenv("OPENIDE_TEST_PROBE_HOME", invalid)
		c := arkTestClient(t, probe, resolver)
		if _, err := c.Do(ctx, Request{Op: "start"}); !errors.Is(err, ErrUnavailable) || c.ArkDirectory() != "" || c.process != nil {
			t.Fatalf("invalid launcher fell back: %v", err)
		}
	}
}

func TestArkStartupFailure(t *testing.T) {
	t.Setenv("OPENIDE_DATASESSION_STUB", "fail")
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	for _, resolve := range []func(context.Context) (string, error){
		nil,
		func(context.Context) (string, error) { return "openide-ark-lsp", nil },
		func(context.Context) (string, error) { return "", os.ErrNotExist },
		func(context.Context) (string, error) { return os.Executable() },
	} {
		c := arkTestClient(t, "", resolve)
		if _, err := c.Do(ctx, Request{Op: "start"}); err == nil || c.ArkDirectory() != "" {
			t.Fatal("advertised an unverified or failed kernel")
		}
	}
}

func TestArkCancelBeforeReady(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	started := make(chan struct{})
	c := arkTestClient(t, "", func(ctx context.Context) (string, error) {
		close(started)
		<-ctx.Done()
		return "", ctx.Err()
	})
	req := Request{Op: "execute"}
	token := c.PrepareInterrupt(&req)
	done := make(chan error, 1)
	go func() { _, err := c.Do(ctx, req); done <- err }()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	cancelled, stop := context.WithCancel(ctx)
	stop()
	if err := token.Send(cancelled); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	c.Close()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) || c.ArkDirectory() != "" || c.process != nil {
			t.Fatalf("cancelled resolver launched a process: %v", err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}

// Wait for the expression itself to start, then interrupt and verify that the
// next evaluation still uses the same live kernel and working environment.
func TestArkSessionInterruptIntegration(t *testing.T) {
	adapter := os.Getenv("OPENIDE_TEST_ARK_ADAPTER")
	if adapter == "" {
		t.Skip("set OPENIDE_TEST_ARK_ADAPTER to a built openide-ark-lsp")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	c := arkTestClient(t, "", func(context.Context) (string, error) { return adapter, nil })
	req := Request{Op: "execute", MergeConsole: true, Code: "saved <- Sys.getpid(); invisible(file.create('evaluating')); Sys.sleep(60); saved <- NULL"}
	token := c.PrepareInterrupt(&req)
	type result struct {
		resp Response
		err  error
	}
	complete := make(chan result, 1)
	go func() { r, e := c.Do(ctx, req); complete <- result{r, e} }()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for {
		if _, err := os.Stat(filepath.Join(c.root, "evaluating")); err == nil {
			break
		} else if !os.IsNotExist(err) {
			t.Fatal(err)
		}
		select {
		case <-tick.C:
		case r := <-complete:
			t.Fatalf("Ark did not enter evaluation: %v %s %.500s", r.err, r.resp.Error, r.resp.Log)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	if c.ArkDirectory() == "" {
		t.Fatal("Ark not available during evaluation")
	}
	if err := token.Send(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case r := <-complete:
		if r.err != nil || !r.resp.Interrupted || r.resp.OK {
			t.Fatalf("Ark interrupt failed: %v %s %.500s", r.err, r.resp.Error, r.resp.Log)
		}
	case <-ctx.Done():
		t.Fatal("Ark did not return after interrupt")
	}
	if err := token.Send(ctx); err != nil {
		t.Fatal(err)
	}
	r, err := c.Do(ctx, Request{Op: "execute", Code: "stopifnot(identical(saved, Sys.getpid())); cat(42)"})
	if err != nil || !r.OK || strings.TrimSpace(r.Output) != "42" {
		t.Fatalf("Ark did not retain kernel after interrupt: %v %s %.500s", err, r.Error, r.Log)
	}
}
