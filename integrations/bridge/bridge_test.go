package bridge

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func isolate(t *testing.T) (context.Context, string) {
	t.Helper()
	cache := t.TempDir()
	switch runtime.GOOS {
	case "windows":
		t.Setenv("LocalAppData", cache)
	case "darwin":
		t.Setenv("HOME", cache)
	default:
		t.Setenv("XDG_CACHE_HOME", cache)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	t.Cleanup(cancel)
	return ctx, t.TempDir()
}

func startBridge(t *testing.T, ctx context.Context, root string, handler func(context.Context, Call) (any, error)) *Server {
	t.Helper()
	s, err := Listen(ctx, root, handler)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	return s
}

func readEndpoint(t *testing.T, s *Server) descriptor {
	t.Helper()
	raw, err := os.ReadFile(s.path)
	var d descriptor
	if err != nil || json.Unmarshal(raw, &d) != nil {
		t.Fatal("missing or malformed descriptor")
	}
	return d
}

func status() Call { return Call{"session_status", json.RawMessage("{}")} }

func TestProjectIsolationExpiryAndReplacement(t *testing.T) {
	ctx, root := isolate(t)
	var calls atomic.Int32
	handler := func(context.Context, Call) (any, error) { calls.Add(1); return "online", nil }
	first := startBridge(t, ctx, root, handler)
	d := readEndpoint(t, first)
	target, err := Discover(ctx, root)
	if err != nil || target == "" || strings.Contains(target, d.Token) || strings.Contains(target, root) {
		t.Fatal("missing or sensitive target reference")
	}
	if runtime.GOOS != "windows" {
		alias := filepath.Join(t.TempDir(), "link")
		if err := os.Symlink(root, alias); err != nil {
			t.Fatal(err)
		}
		if aliasTarget, err := Discover(ctx, alias); err != nil || aliasTarget != target {
			t.Fatal("alias resolved differently")
		}
	}
	if _, err := Discover(ctx, t.TempDir()); err != ErrUnavailable {
		t.Error("unrelated workspace matched")
	}
	d.Instance = randomHex(16)
	d.Expires = time.Now().Add(-time.Hour)
	expired, err := d.publish(root)
	if err != nil {
		t.Fatal(err)
	}
	data, err := Invoke(ctx, target, status())
	if err != nil || string(data) != `"online"` {
		t.Fatal("live endpoint blocked by stale descriptor", err)
	}
	if _, err := os.Stat(expired); !errors.Is(err, os.ErrNotExist) {
		t.Error("expired descriptor retained")
	}
	secondCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	second := startBridge(t, secondCtx, root, handler)
	if _, err := Discover(ctx, root); err != ErrUnavailable {
		t.Error("ambiguous workspace advertised")
	}
	if _, err := Invoke(ctx, target, status()); err != ErrUnavailable {
		t.Error("ambiguous invocation")
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := Invoke(ctx, target, status()); err != ErrUnavailable {
		t.Error("old chat retargeted")
	}
	if next, err := Discover(ctx, root); err != nil || next == target {
		t.Error("replacement not discoverable")
	}
	cancel()
	select {
	case <-second.Done():
	case <-ctx.Done():
		t.Fatal("revocation did not close bridge")
	}
	if _, err := os.Stat(second.path); !errors.Is(err, os.ErrNotExist) {
		t.Error("credential remained after revocation")
	}
	if calls.Load() != 1 {
		t.Errorf("received %d calls", calls.Load())
	}
}

func TestCacheOutsideProjectAndPrivate(t *testing.T) {
	ctx, root := isolate(t)
	handle := func(context.Context, Call) (any, error) { return nil, nil }
	s := startBridge(t, ctx, root, handle)
	cache, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	for _, project := range []string{cache, filepath.Join(cache, cacheName)} {
		if other, err := Listen(ctx, project, handle); err == nil {
			other.Close()
			t.Fatal("credential written into workspace")
		}
	}
	if runtime.GOOS == "windows" {
		return
	}
	for path, mode := range map[string]os.FileMode{s.path: 0600, filepath.Dir(s.path): 0700} {
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != mode {
			t.Fatal("non-private mode", err)
		}
		if err := os.Chmod(path, mode|0044); err != nil {
			t.Fatal(err)
		}
		if _, err := Discover(ctx, root); err != ErrUnavailable {
			t.Error("insecure path accepted")
		}
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
	}
	other := s.path + ".backup"
	if err := os.Rename(s.path, other); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, s.path); err != nil {
		t.Fatal(err)
	}
	if _, err := Discover(ctx, root); err != ErrUnavailable {
		t.Error("symlink descriptor accepted")
	}
}

func writeCacheEntry(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func addCandidate(t *testing.T, dir string, d descriptor) string {
	t.Helper()
	d.Instance = randomHex(16)
	data, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	return writeCacheEntry(t, dir, d.Instance+".json", data)
}

func TestDiscoverySurvivesAbandonedPublications(t *testing.T) {
	ctx, root := isolate(t)
	s := startBridge(t, ctx, root, func(context.Context, Call) (any, error) { return "live", nil })
	d := readEndpoint(t, s)
	dir := filepath.Dir(s.path)
	old := time.Now().Add(-2 * lifetime)
	d.Expires = old
	var expired, keep []string
	for i := range maxInstances + 1 {
		expired = append(expired, addCandidate(t, dir, d))
		keep = append(keep, writeCacheEntry(t, dir, publishingPrefix+strconv.Itoa(i), nil))
	}
	abandoned := writeCacheEntry(t, dir, publishingPrefix+"4294967295", nil)
	expired = append(expired, abandoned)
	unrelated := writeCacheEntry(t, dir, publishingPrefix+"notes", nil)
	keep = append(keep, unrelated, writeCacheEntry(t, dir, randomHex(16)+".json", []byte("not a descriptor")))
	for _, path := range []string{abandoned, unrelated} {
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}
	if runtime.GOOS != "windows" {
		link := filepath.Join(dir, publishingPrefix+"9999")
		if err := os.Symlink(unrelated, link); err != nil {
			t.Fatal(err)
		}
		keep = append(keep, link)
	}
	target, err := Discover(ctx, root)
	if err != nil || target != d.Workspace+"."+d.Instance {
		t.Fatal("stale files hid the live endpoint", err)
	}
	for _, path := range expired {
		if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
			t.Error("expired cache entry retained")
		}
	}
	for _, path := range keep {
		if _, err := os.Lstat(path); err != nil {
			t.Error("removed active or unrelated entry", err)
		}
	}
	data, err := Invoke(ctx, target, status())
	if err != nil || string(data) != `"live"` {
		t.Error("unrelated cache entries blocked a call", err)
	}
}

func TestDiscoveryRejectsTooManyUnexpiredCandidates(t *testing.T) {
	ctx, root := isolate(t)
	s := startBridge(t, ctx, root, func(context.Context, Call) (any, error) { return nil, nil })
	d := readEndpoint(t, s)
	dir := filepath.Dir(s.path)
	for range maxInstances - 1 {
		addCandidate(t, dir, d)
	}
	if got, err := candidates(ctx, d.Workspace); err != nil || len(got) != maxInstances {
		t.Fatal("unexpected candidate limit", len(got), err)
	}
	addCandidate(t, dir, d)
	if got, err := candidates(ctx, d.Workspace); err != ErrUnavailable || got != nil {
		t.Fatal("selected from a partial scan")
	}
}

func TestCloseCancelsOutstandingApproval(t *testing.T) {
	ctx, root := isolate(t)
	entered, done := make(chan struct{}), make(chan struct{})
	s := startBridge(t, ctx, root, func(ctx context.Context, _ Call) (any, error) {
		close(entered)
		<-ctx.Done()
		close(done)
		return "late", nil
	})
	target, err := Discover(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	go func() { _, err := Invoke(ctx, target, status()); result <- err }()
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal("no approval request")
	}
	if _, err := Invoke(ctx, target, status()); err != ErrBusy {
		t.Error("concurrent approval was not rejected", err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal("approval not cancelled")
	}
	select {
	case err := <-result:
		if err == nil {
			t.Fatal("late response accepted")
		}
	case <-ctx.Done():
		t.Fatal("blocked client")
	}
}
