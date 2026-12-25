package workbench

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
)

// Ark 0.1.252's hooks_source.R reads the real file but passes a raw
// "file://" + path to ps_annotate_source. Url::parse and to_file_path
// then match the breakpoint table by the decoded path. DAP registered
// native paths. Only use this comparison to reject a proven collision,
// never to redirect a source, a breakpoint or an editor read.
func scienceDebugURIName(name string) string {
	// The raw name follows the last slash of a file: URL. The URL
	// parser trims trailing C0 and spaces, and removes ASCII tabs and
	// newlines anywhere, before parsing the fragment or decoding %HH.
	name = strings.TrimRightFunc(name, func(r rune) bool { return r <= ' ' })
	if strings.ContainsAny(name, "\t\r\n") {
		name = strings.Map(func(r rune) rune {
			switch r {
			case '\t', '\r', '\n':
				return -1
			}
			return r
		}, name)
	}
	name, _, _ = strings.Cut(name, "#")
	name, _, _ = strings.Cut(name, "?")
	if !strings.Contains(name, "%") {
		return name
	}
	// Rust's URL decoder consumes each valid %HH on its own. A bare
	// percent elsewhere in the name does not cancel earlier escapes.
	var out strings.Builder
	for i := 0; i < len(name); i++ {
		if name[i] == '%' && i+2 < len(name) {
			if value, err := strconv.ParseUint(name[i+1:i+3], 16, 8); err == nil {
				out.WriteByte(byte(value))
				i += 2
				continue
			}
		}
		out.WriteByte(name[i])
	}
	if !utf8.ValidString(out.String()) {
		return name
	}
	return out.String()
}

type scienceDebugAlias struct {
	key, other string
	target     os.FileInfo
}

// Share the directory pass across a single launch. Later replacements
// must see renames and removals, so each starts with an empty cache.
type scienceDebugDirectories map[string][]scienceDebugAlias

func (cache scienceDebugDirectories) conflict(ctx context.Context, s *debugSession, path string, points []core.DebugSourceBreakpoint) string {
	root := s.scienceRoot
	if root == nil || s.adapterID != integrations.R.DebugAdapterID || ctx.Err() != nil ||
		integrations.ForSource(path) != &integrations.R ||
		!slices.ContainsFunc(points, func(point core.DebugSourceBreakpoint) bool { return point.Enabled }) {
		return ""
	}
	relative, ok := debugScriptRelative(root.path, path)
	if !ok {
		return ""
	}
	parent, name := filepath.Split(filepath.FromSlash(relative))
	parent = filepath.Clean(parent)
	aliases, seen := cache[parent]
	if !seen {
		aliases = root.sourceAliases(ctx, parent)
		cache[parent] = aliases
	}
	for _, alias := range aliases {
		if !strings.EqualFold(name, alias.key) {
			continue
		}
		// Case folding alone cannot prove the host resolves both spellings
		// to the same file. Recheck the actual target, including its root.
		info, ok := scienceBuildProjectFile(root.resolved, relative)
		if !ok || !os.SameFile(info, alias.target) {
			continue
		}
		sibling := filepath.ToSlash(filepath.Join(parent, alias.other))
		if second, ok := scienceBuildProjectFile(root.resolved, sibling); ok &&
			!os.SameFile(info, second) && root.unchanged(root.path) && ctx.Err() == nil {
			return alias.other
		}
	}
	return ""
}

// Inspect only siblings of files with enabled breakpoints, in bounded
// batches off the window thread. Never traverse into child directories or
// read file contents. On a partial listing only observed pairs count.
const scienceDebugSiblingLimit = 8192

func scienceDebugSiblingNames(ctx context.Context, read func(int) ([]string, error)) []string {
	var candidates []string
	for n := 0; n < scienceDebugSiblingLimit && ctx.Err() == nil; {
		names, err := read(min(128, scienceDebugSiblingLimit-n))
		n += len(names)
		for _, name := range names {
			// source() accepts any suffix, including a bare fragment
			// after an R file name. Only its decoded target must be R.
			// Keep native names as read. A colon or backslash after a
			// fragment marker can be a legal part of a Unix basename.
			if len(name) > 0 && (name[len(name)-1] <= ' ' || strings.ContainsAny(name, "%#?\t\r\n")) &&
				utf8.ValidString(name) && filepath.IsLocal(name) && filepath.Base(name) == name {
				candidates = append(candidates, name)
			}
		}
		if err != nil || len(names) == 0 {
			break
		}
	}
	slices.Sort(candidates)
	return candidates
}

func (root *scienceDebugRoot) sourceAliases(ctx context.Context, parent string) []scienceDebugAlias {
	if !filepath.IsLocal(parent) || filepath.Clean(parent) != parent || ctx.Err() != nil {
		return nil
	}
	dir := filepath.Join(root.resolved, parent) + string(filepath.Separator)
	if scienceDebugURIName(dir) != dir || !root.unchanged(root.path) {
		return nil
	}
	base, err := os.OpenRoot(root.resolved)
	if err != nil {
		return nil
	}
	defer base.Close()
	if info, err := base.Stat("."); err != nil || !os.SameFile(root.info, info) {
		return nil
	}
	for folder := parent; folder != "."; folder = filepath.Dir(folder) {
		if info, err := base.Lstat(folder); err != nil || !info.IsDir() {
			return nil
		}
	}
	file, err := base.Open(parent)
	if err != nil {
		return nil
	}
	defer file.Close()
	var aliases []scienceDebugAlias
	for _, name := range scienceDebugSiblingNames(ctx, file.Readdirnames) {
		if ctx.Err() != nil {
			return nil
		}
		key := scienceDebugURIName(name)
		if key == name || !filepath.IsLocal(key) || strings.ContainsAny(key, "/\\:") ||
			strings.IndexFunc(key, unicode.IsControl) >= 0 || integrations.ForSource(key) != &integrations.R {
			continue
		}
		target, err := base.Lstat(filepath.Join(parent, key))
		if err != nil || !target.Mode().IsRegular() {
			continue
		}
		other, err := base.Lstat(filepath.Join(parent, name))
		if err == nil && other.Mode().IsRegular() && !os.SameFile(target, other) {
			aliases = append(aliases, scienceDebugAlias{key, name, target})
		}
	}
	return aliases
}

func (s *debugSession) ambiguousSource(path string) string {
	if s == nil || s.scienceRoot == nil {
		return ""
	}
	other, _ := s.ambiguousSources.Load(path)
	name, _ := other.(string)
	return name
}

func (a *App) ambiguousSourceMessage(other string) string {
	if strings.IndexFunc(other, unicode.IsControl) >= 0 {
		quoted := strconv.Quote(other)
		other = quoted[1 : len(quoted)-1]
	}
	return i18n.SharedFormat(a.language(), "desktop.science.debug.ambiguousSource", map[string]string{"file": other})
}

// Publish the result in transport order under operationMu. A collision
// replaces any installed breakpoints with an empty set, but leaves their
// conditions, log messages and requested positions in the project.
func (a *App) checkedScienceBreakpoints(p *project, s *debugSession, path, other string, points []core.DebugSourceBreakpoint) []core.DebugSourceBreakpoint {
	if s.scienceRoot == nil {
		return points
	}
	if other == "" {
		s.ambiguousSources.Delete(path)
		return points
	}
	if previous, _ := s.ambiguousSources.Swap(path, other); previous != other {
		// A short script can exit before the user opens the dialog.
		a.post(func(a *App) {
			if a.project != p || !p.debug.hasSession(s) || p.debug.generation != s.generation ||
				s.ambiguousSource(path) != other || len(p.debug.breakpoints[path]) == 0 {
				return
			}
			defer p.debug.bindSession(s)()
			p.debug.addOutput(p.debugBreakpointFile(path, nil) + "  " + a.ambiguousSourceMessage(other))
		})
	}
	// Core expects a JSON array even for a clear, not null.
	return []core.DebugSourceBreakpoint{}
}
