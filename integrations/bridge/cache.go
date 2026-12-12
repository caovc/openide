package bridge

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	lifetime         = 24 * time.Hour
	cacheName        = "openide-bridge-v1"
	maxInstances     = 64
	publishingPrefix = ".publishing-"
)

// The descriptor stays in the OS user's cache. ACP sees only the workspace
// digest and a random, non-secret instance ID. Bind both to the file so an
// old session never silently switches to another window of the same project.
type descriptor struct {
	Workspace   string
	Instance    string
	Port        int
	Token       string
	Certificate []byte
	Expires     time.Time
}

func randomHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func validHex(s string, size int) bool {
	if len(s) != size*2 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil && s == strings.ToLower(s)
}

func canonical(path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", ErrUnavailable
	}
	path, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", ErrUnavailable
	}
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return "", ErrUnavailable
	}
	if runtime.GOOS == "windows" {
		path = strings.ToLower(path)
	}
	return filepath.Clean(path), nil
}

func workspaceID(root string) (string, error) {
	path, err := canonical(root)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(path))
	return hex.EncodeToString(sum[:]), nil
}

func directory(workspace, root string) (string, error) {
	if !validHex(workspace, sha256.Size) {
		return "", ErrUnavailable
	}
	cache, err := os.UserCacheDir()
	if err != nil || !filepath.IsAbs(cache) {
		return "", ErrUnavailable
	}
	create := root != ""
	if create {
		if os.MkdirAll(cache, 0700) != nil {
			return "", ErrUnavailable
		}
	}
	cache, err = canonical(cache)
	if err != nil {
		return "", err
	}
	var project os.FileInfo
	if create {
		// Even when a workspace contains the user's cache (e.g. HOME), never
		// put a credential in a path visible as part of the project tree.
		project, err = os.Stat(root)
		if err != nil {
			return "", ErrUnavailable
		}
		for path := cache; ; path = filepath.Dir(path) {
			info, err := os.Stat(path)
			if err != nil || os.SameFile(project, info) {
				return "", ErrUnavailable
			}
			if filepath.Dir(path) == path {
				break
			}
		}
	}
	for _, part := range []string{cacheName, workspace} {
		cache = filepath.Join(cache, part)
		if create {
			if err := makeDir(cache); err != nil && !errors.Is(err, os.ErrExist) {
				return "", ErrUnavailable
			}
		}
		info, err := os.Lstat(cache)
		if err != nil || !info.IsDir() || (project != nil && os.SameFile(project, info)) || !private(cache, info) {
			return "", ErrUnavailable
		}
	}
	return cache, nil
}

func (d *descriptor) publish(root string) (string, error) {
	dir, err := directory(d.Workspace, root)
	if err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, publishingPrefix+"*")
	if err != nil {
		return "", ErrUnavailable
	}
	defer os.Remove(f.Name())
	if info, err := f.Stat(); err != nil || !private(f.Name(), info) {
		f.Close()
		return "", ErrUnavailable
	}
	err = json.NewEncoder(f).Encode(d)
	path := filepath.Join(dir, d.Instance+".json")
	if f.Close() != nil || err != nil || os.Rename(f.Name(), path) != nil {
		return "", ErrUnavailable
	}
	return path, nil
}

// Count only valid, unexpired candidates. A crash can leave both expired
// descriptors and unfinished publishes. Bound memory and honor the discovery
// deadline even in a large cache, and never select from a partial scan.
func candidates(ctx context.Context, workspace string) ([]descriptor, error) {
	dir, err := directory(workspace, "")
	if err != nil {
		return nil, err
	}
	f, err := os.Open(dir)
	if err != nil {
		return nil, ErrUnavailable
	}
	defer f.Close()
	var result []descriptor
	for ctx.Err() == nil {
		names, err := f.Readdirnames(maxInstances)
		if err != nil && err != io.EOF {
			return nil, ErrUnavailable
		}
		for _, name := range names {
			if ctx.Err() != nil {
				return nil, ErrUnavailable
			}
			instance, ok := strings.CutSuffix(name, ".json")
			if !ok || !validHex(instance, 16) {
				removeAbandonedPublish(dir, name)
				continue
			}
			d, ok := readDescriptor(dir, workspace, instance)
			if !ok {
				continue
			}
			if len(result) == maxInstances {
				return nil, ErrUnavailable
			}
			result = append(result, d)
		}
		if err == io.EOF {
			return result, nil
		}
	}
	return nil, ErrUnavailable
}

func removeAbandonedPublish(dir, name string) {
	suffix, ok := strings.CutPrefix(name, publishingPrefix)
	if !ok {
		return
	}
	// Only reclaim our numeric os.CreateTemp names after a full bridge
	// lifetime. Never follow a symlink or disturb a current publication.
	if _, err := strconv.ParseUint(suffix, 10, 32); err != nil {
		return
	}
	path := filepath.Join(dir, name)
	info, err := os.Lstat(path)
	if err == nil && info.Mode().IsRegular() && private(path, info) && time.Since(info.ModTime()) > lifetime {
		_ = os.Remove(path)
	}
}

func readDescriptor(dir, workspace, instance string) (descriptor, bool) {
	var d descriptor
	path := filepath.Join(dir, instance+".json")
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 8192 || !private(path, info) {
		return d, false
	}
	f, err := os.Open(path)
	if err != nil {
		return d, false
	}
	if got, err := f.Stat(); err != nil || !os.SameFile(info, got) {
		f.Close()
		return d, false
	}
	b, err := io.ReadAll(io.LimitReader(f, 8193))
	f.Close()
	if err != nil || len(b) > 8192 || json.Unmarshal(b, &d) != nil {
		return d, false
	}
	if d.Workspace != workspace || d.Instance != instance || !validHex(d.Token, 32) ||
		d.Port < 1 || d.Port > 65535 || d.Expires.IsZero() || d.Expires.After(time.Now().Add(lifetime)) {
		return d, false
	}
	if !time.Now().Before(d.Expires) {
		if current, err := os.Lstat(path); err == nil && os.SameFile(info, current) {
			_ = os.Remove(path)
		}
		return d, false
	}
	return d, true
}
