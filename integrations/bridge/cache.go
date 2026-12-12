package bridge

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	lifetime     = 24 * time.Hour
	cacheName    = "openide-bridge-v1"
	maxInstances = 64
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
	f, err := os.CreateTemp(dir, ".publishing-*")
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
	defer f.Close()
	if got, err := f.Stat(); err != nil || !os.SameFile(info, got) {
		return d, false
	}
	b, err := io.ReadAll(io.LimitReader(f, 8193))
	if err != nil || len(b) > 8192 || json.Unmarshal(b, &d) != nil {
		return d, false
	}
	return d, d.Workspace == workspace && d.Instance == instance && validHex(d.Token, 32) &&
		d.Port > 0 && d.Port <= 65535 && !d.Expires.After(time.Now().Add(lifetime))
}
