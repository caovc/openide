// Package rformat invokes the optional Posit Air command on an editor
// snapshot. It never asks Air to write, print, or evaluate project files.
package rformat

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/buildprocess"
	"github.com/caovc/openide/desktop/internal/scienceprefs"
)

const (
	MaxInput  = 4 << 20
	maxResult = 8 << 20
)

// Return only stable errors. A diagnostic on stderr may contain R source,
// a user's home directory, credentials or arbitrary control characters.
var (
	ErrUnavailable = errors.New("air: executable unavailable")
	ErrScope       = errors.New("air: expected a local project script")
	ErrTooLarge    = errors.New("air: size limit exceeded")
	ErrFormat      = errors.New("air: formatting failed")
	ErrSelection   = errors.New("air: select complete code lines")
	ErrDirective   = errors.New("air: selection affected by a formatting directive")
)

// Request is immutable except for Trusted, a thread-safe authorization
// check made before each command. Only an explicit application preference
// chooses the executable. Searching PATH for "air" could launch the
// unrelated Go development server with the same executable name.
type Request struct {
	Executable, Root, Path string
	Trusted                func() bool
}

func (r Request) script() (string, string, error) {
	if !filepath.IsAbs(r.Root) || !filepath.IsAbs(r.Path) {
		return "", "", ErrScope
	}
	root, err := filepath.EvalSymlinks(r.Root)
	if err != nil {
		return "", "", ErrScope
	}
	path, err := filepath.EvalSymlinks(r.Path)
	if err != nil {
		return "", "", ErrScope
	}
	rel, err := filepath.Rel(root, path)
	if err != nil || !filepath.IsLocal(rel) {
		return "", "", ErrScope
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".r", ".rscript":
	default:
		return "", "", ErrScope
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return "", "", ErrScope
	}
	return root, path, nil
}

// Format sends the current buffer over stdin, including unsaved edits.
// --stdin-file-path associates it with Air's project-specific settings.
func (r Request) Format(ctx context.Context, text string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if r.Trusted == nil || !r.Trusted() {
		return "", ErrScope
	}
	if len(text) > MaxInput {
		return "", ErrTooLarge
	}
	if !validText(text) {
		return "", ErrFormat
	}
	if r.Executable == "" || scienceprefs.ValidateExecutable(r.Executable) != nil {
		return "", ErrUnavailable
	}
	root, path, err := r.script()
	if err != nil {
		return "", err
	}
	version, err := r.call(ctx, root, "", 4096, "--version")
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if errors.Is(err, ErrScope) {
			return "", err
		}
		return "", ErrUnavailable
	}
	fields := strings.Fields(version)
	if len(fields) < 2 || fields[0] != "air" || fields[1][0] < '0' || fields[1][0] > '9' {
		return "", ErrUnavailable
	}
	args := []string{"format", "--no-color", "--stdin-file-path", path}
	// Explicitly selected .Rscript files are R in OpenIDE, although Air
	// does not include this extension in its default discovery rules.
	if strings.EqualFold(filepath.Ext(path), ".Rscript") {
		args = append(args, "--force")
	}
	out, err := r.call(ctx, root, text, maxResult, args...)
	if err != nil {
		return "", err
	}
	if !validText(out) || strings.TrimSpace(text) != "" && strings.TrimSpace(out) == "" {
		return "", ErrFormat
	}
	return strings.ReplaceAll(out, "\r\n", "\n"), nil
}

func validText(s string) bool { return utf8.ValidString(s) && strings.IndexByte(s, 0) < 0 }

func (r Request) call(parent context.Context, dir, input string, limit int, args ...string) (string, error) {
	if err := parent.Err(); err != nil {
		return "", err
	}
	if !r.Trusted() {
		return "", ErrScope
	}
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	var out strings.Builder
	overflow := false
	child, err := buildprocess.Start(ctx, buildprocess.Spec{
		Executable: r.Executable, Arguments: args, WorkingDirectory: dir, Stdin: strings.NewReader(input),
	}, func(stream buildprocess.Stream, chunk string) {
		if stream != buildprocess.Stdout || overflow {
			return
		}
		if len(chunk) > limit-out.Len() {
			overflow = true
			cancel()
			return
		}
		out.WriteString(chunk)
	})
	if err != nil {
		return "", ErrUnavailable
	}
	err = child.Wait()
	if parent.Err() != nil {
		return "", parent.Err()
	}
	if overflow {
		return "", ErrTooLarge
	}
	if err != nil {
		return "", ErrFormat
	}
	if !r.Trusted() {
		return "", ErrScope
	}
	return out.String(), nil
}
