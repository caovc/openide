package workbench

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/editorview"
	"github.com/caovc/openide/integrations"
)

func TestDebugRBreakpointSourceAliases(t *testing.T) {
	root := t.TempDir()
	write := func(path string) string {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("print(1)\n"), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	s := &debugSession{adapterID: integrations.R.DebugAdapterID, scienceRoot: resolveScienceDebugScript(root, write(filepath.Join(root, "caller.R")))}
	points := []core.DebugSourceBreakpoint{{Line: 1, Enabled: true}}
	dir := filepath.Join(root, "analysis")
	plain := write(filepath.Join(dir, "src name.R"))
	encoded := write(filepath.Join(dir, "src%20name.R"))
	write(filepath.Join(dir, "hash.R"))
	write(filepath.Join(dir, "hash.R#1.R"))
	write(filepath.Join(dir, "plain.R"))
	write(filepath.Join(dir, "plain.R#1"))
	write(filepath.Join(dir, "suffix.R"))
	write(filepath.Join(dir, "suffix.R#1.txt"))
	write(filepath.Join(dir, "100 done%.R"))
	write(filepath.Join(dir, "100%20done%.R"))
	write(filepath.Join(dir, "%test data.R"))
	write(filepath.Join(dir, "%test%20data.R"))
	write(filepath.Join(dir, "no extension.R"))
	write(filepath.Join(dir, "no%20extension%2ER"))
	write(filepath.Join(dir, "caps Name.R"))
	write(filepath.Join(dir, "caps%20name.R"))
	write(filepath.Join(dir, "other.R"))
	write(filepath.Join(root, "other.R#1.R"))
	if runtime.GOOS != "windows" {
		write(filepath.Join(dir, "query.R"))
		write(filepath.Join(dir, "query.R?1.R"))
		write(filepath.Join(dir, "short.R"))
		write(filepath.Join(dir, "short.R?1"))
	}
	ctx := context.Background()
	cache := scienceDebugDirectories{}
	check := func(path, want string) {
		t.Helper()
		if got := cache.conflict(ctx, s, path, points); got != want {
			t.Fatalf("alias of %q = %q, want %q", path, got, want)
		}
	}
	check(plain, "src%20name.R")
	check(encoded, "")
	check(filepath.Join(dir, "hash.R"), "hash.R#1.R")
	check(filepath.Join(dir, "plain.R"), "plain.R#1")
	check(filepath.Join(dir, "suffix.R"), "suffix.R#1.txt")
	check(filepath.Join(dir, "100 done%.R"), "100%20done%.R")
	check(filepath.Join(dir, "%test data.R"), "%test%20data.R")
	check(filepath.Join(dir, "no extension.R"), "no%20extension%2ER")
	check(filepath.Join(dir, "other.R"), "")
	if runtime.GOOS != "windows" {
		check(filepath.Join(dir, "query.R"), "query.R?1.R")
		check(filepath.Join(dir, "short.R"), "short.R?1")
	}
	// A case-insensitive volume resolves both case variants to one file.
	want := ""
	if _, err := os.Stat(filepath.Join(dir, "caps name.R")); err == nil {
		want = "caps%20name.R"
	}
	check(filepath.Join(dir, "caps Name.R"), want)
	if len(cache) != 1 {
		t.Fatal("a launch should inspect each containing directory once")
	}
	if err := os.Symlink(dir, filepath.Join(root, "link")); err == nil {
		check(filepath.Join(root, "link", "src name.R"), "")
	}
	check(write(filepath.Join(t.TempDir(), "src name.R")), "")
	s.adapterID = "other"
	check(plain, "")
	s.adapterID = integrations.R.DebugAdapterID
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if cache.conflict(canceled, s, plain, points) != "" || cache.conflict(ctx, s, plain, nil) != "" {
		t.Fatal("a canceled check or a clear kept an old conflict")
	}
	if err := os.Rename(encoded, filepath.Join(dir, "moved.R")); err != nil {
		t.Fatal(err)
	}
	check(plain, "")
	if err := os.Symlink(filepath.Join(dir, "moved.R"), encoded); err == nil {
		cache = scienceDebugDirectories{}
		check(plain, "")
	}
}

func TestDebugRBreakpointNativeNamesAndURLWhitespace(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "src.R")
	if err := os.WriteFile(target, nil, 0600); err != nil {
		t.Fatal(err)
	}
	s := &debugSession{adapterID: integrations.R.DebugAdapterID, scienceRoot: resolveScienceDebugScript(root, target)}
	points := []core.DebugSourceBreakpoint{{Line: 1, Enabled: true}}
	for _, tc := range []struct{ name, key string }{
		{"src.R#v:1", "src.R"}, {"src.R?id=19:30", "src.R"},
		{"src.R#tag\\x", "src.R"}, {"src.R#v\t1", "src.R"},
		{"src.R ", "src.R"}, {"src.R\t", "src.R"}, {"sr\tc.R", "src.R"},
		{"s\rr\nc.R\x01", "src.R"}, {"src.R%20", "src.R "},
		{" src.R", " src.R"}, {"src.R #x", "src.R "}, {"sr%09c.R", "sr\tc.R"},
	} {
		if got := scienceDebugURIName(tc.name); got != tc.key {
			t.Errorf("Ark key for %q = %q, want %q", tc.name, got, tc.key)
		}
		if runtime.GOOS == "windows" {
			continue // Native names may be reserved or normalized by Win32.
		}
		path := filepath.Join(root, tc.name)
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
		want := ""
		if tc.key == "src.R" {
			want = tc.name
		}
		if got := (scienceDebugDirectories{}).conflict(context.Background(), s, target, points); got != want {
			t.Errorf("sibling %q: conflict = %q, want %q", tc.name, got, want)
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	if text := (&App{}).ambiguousSourceMessage("src.R#\t\r\n"); strings.ContainsAny(text, "\t\r\n") ||
		!strings.Contains(text, "src.R#\\t\\r\\n") {
		t.Errorf("unescaped breakpoint diagnostic: %q", text)
	}
}

func TestDebugRSourceDirectoryWorkIsBounded(t *testing.T) {
	for _, stop := range []bool{false, true} {
		ctx, cancel := context.WithCancel(context.Background())
		read := 0
		scienceDebugSiblingNames(ctx, func(n int) ([]string, error) {
			if n > 128 || read >= scienceDebugSiblingLimit || stop && read != 0 {
				t.Fatalf("unbounded directory scan after %d names", read)
			}
			read += n
			if stop {
				cancel()
			}
			return make([]string, n), nil
		})
		cancel()
		if !stop && read != scienceDebugSiblingLimit || stop && read != 128 {
			t.Fatalf("inspected %d entries, canceled %v", read, stop)
		}
	}
}

func TestDebugRBreakpointAliasClearsOnlyTheAffectedFile(t *testing.T) {
	h, p, _ := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	file := openAgentContextFile(t, h, "src name.R", "x <- 1\n")
	file.languageID = "r"
	s := d.activeSession()
	s.adapterID = integrations.R.DebugAdapterID
	s.scienceRoot = resolveScienceDebugScript(p.root, file.path)
	s.captureDebugScripts(p)
	s.created, s.startupDone = true, make(chan struct{})
	close(s.startupDone)
	k := &recordedSourceBreakpoints{Kernel: a.kernel}
	a.kernel = k
	a.toggleBreakpointAt(p, file.path, 1)
	h.settleChain()
	other := filepath.Join(p.root, "src%20name.R")
	if err := os.WriteFile(other, []byte("print(2)\n"), 0600); err != nil {
		t.Fatal(err)
	}
	a.sendDebugBreakpoints(p, file.path)
	h.settleChain()
	point := d.breakpoints[file.path][0]
	s.reportBreakpoint(p, &core.DebugBreakpoint{SourcePath: file.path, RequestedLine: &point.line, Verified: true})
	a.applyDebugGutter(p, file)
	if len(k.calls) != 2 || len(k.calls[0].points) != 1 || len(k.calls[1].points) != 0 ||
		len(file.debugGutter.shown) != 1 || file.debugGutter.shown[0].Status != editorview.BreakpointRejected ||
		!strings.Contains(a.debugBreakpointHover(p, file, 0), filepath.Base(other)) {
		t.Fatal("an unsafe breakpoint or its late confirmation survived the conflict")
	}
	if err := os.Rename(other, filepath.Join(p.root, "renamed.R")); err != nil {
		t.Fatal(err)
	}
	a.sendDebugBreakpoints(p, file.path)
	h.settleChain()
	if len(k.calls) != 3 || len(k.calls[2].points) != 1 || s.ambiguousSource(file.path) != "" {
		t.Fatal("the saved breakpoint was not restored after resolving the collision")
	}
	if text, _ := a.breakpointStatus(p, other, point); text != h.shared("desktop.science.debug.pathPending") {
		t.Fatalf("a lone escaped name must only warn while unconfirmed: %s", text)
	}
	d.breakpoints[other] = []debugBreakpoint{point}
	s.reportBreakpoint(p, &core.DebugBreakpoint{SourcePath: other, RequestedLine: &point.line, Verified: true})
	if text, _ := a.breakpointStatus(p, other, point); text != h.shared("desktop.debug.breakpoint.verified") {
		t.Fatalf("a verified result must take precedence over the file name hint: %s", text)
	}
}
