package workbench

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/caovc/openide/desktop/internal/editor/syntax"
	"github.com/caovc/openide/desktop/internal/editorview"
	"github.com/caovc/openide/integrations"
)

// Capture the user's place before requesting the stack. Neither a late
// stack nor a late file read should take the user back after a navigation.
type scienceDebugSource struct {
	session    *debugSession
	root       string
	trust      uint64
	foreground sciencePlotForeground
	cancel     context.CancelFunc
}

func (a *App) captureScienceDebugSource(p *project) *scienceDebugSource {
	s := p.debug.activeSession()
	if s == nil || s.adapterID != integrations.R.DebugAdapterID || !a.localScienceBuild(p) || !p.trust.allowed() {
		return nil
	}
	return &scienceDebugSource{session: s, root: p.root, trust: p.trust.revision, foreground: currentSciencePlotForeground(p)}
}

func (v *debugVariables) cancelSource() {
	if v.source != nil {
		v.source.cancel()
		v.source = nil
	}
}

func (r *scienceDebugSource) current(a *App, p *project) bool {
	return a.localScienceBuild(p) && p.root == r.root && p.trust.allowed() && p.trust.revision == r.trust &&
		p.debug.activeSession() == r.session && p.debug.generation == r.session.generation &&
		p.debug.state == "paused" && !r.session.stopped.Load() &&
		!r.foreground.composing && currentSciencePlotForeground(p) == r.foreground
}

func (r *scienceDebugSource) follow(a *App, p *project) {
	if r == nil || len(p.debug.frames) == 0 {
		return
	}
	// bindSession temporarily shows even a background session while its
	// update is applied. Check the actual visible session after it returns.
	selection := p.debug.vars.selection
	a.post(func(a *App) {
		if r.current(a, p) && p.debug.vars.selection == selection {
			r.open(a, p)
		}
	})
}

func (r *scienceDebugSource) open(a *App, p *project) {
	d := &p.debug
	if d.vars.frame < 0 || d.vars.frame >= len(d.frames) {
		return
	}
	frame := d.frames[d.vars.frame]
	path := frame.SourcePath
	relative, local := projectRelative(r.root, path)
	if frame.SourceReference != nil || frame.IsFiltered || frame.Line <= 0 || !local ||
		!filepath.IsAbs(path) || filepath.Clean(path) != path || integrations.ForSource(path) != &integrations.R ||
		strings.ContainsAny(relative, "\\:") || strings.IndexFunc(relative, unicode.IsControl) >= 0 {
		return
	}
	tab := p.docs.byPath(path)
	line, column := int(frame.Line-1), max(0, int(frame.Column)-1)
	available := func() bool {
		return !p.docs.opening[path] && p.docs.byPath(path) == tab && !r.session.sourcePathEdited(p, path) &&
			(tab == nil || !tab.virtual && !tab.large && !tab.scratch && !tab.dirty() && !tab.saving &&
				!tab.conflicted && !tab.conflictMissing && !tab.editorComposing() && frame.Line <= int64(tab.view.TextSnapshot().LineCount()))
	}
	if !available() {
		return
	}
	registry, recovery := a.syntaxRegistry(), a.recovery
	codec, _ := a.kernel.(editorKernel)
	var read documentRead
	var content editorview.Content
	var grammar *syntax.Syntax
	var language string
	prepare := func(ctx context.Context) (bool, error) {
		if tab != nil {
			// Stepping through a file already open needs no second copy.
			_, ok := scienceBuildProjectFile(r.root, relative)
			return ok, ctx.Err()
		}
		// Let the normal open action handle a recoverable editor draft.
		if recovery != nil {
			if _, draft, err := recovery.store.Load(r.root, path); err != nil || draft {
				return false, err
			}
		}
		if err := ctx.Err(); err != nil {
			return false, err
		}
		var err error
		read, err = readDocumentEncoded(ctx, codec, func(_ context.Context, _ string, limit int64) ([]byte, error) {
			return readScienceRRenderFile(r.root, relative, limit)
		}, path)
		if err != nil {
			return false, err
		}
		if err := ctx.Err(); err != nil {
			return false, err
		}
		content = editorview.Prepare(read.text)
		if frame.Line > int64(content.Snapshot().LineCount()) {
			return false, nil
		}
		language, grammar = a.resolveDocumentLanguage(ctx, registry, path, content.Snapshot())
		return true, ctx.Err()
	}
	d.vars.source = r
	r.cancel = a.background(p, debugOperationTimeout, func(ctx context.Context) func(*App) {
		ok, err := prepare(ctx)
		return func(a *App) {
			if d.vars.source != r {
				return
			}
			d.vars.source = nil
			if !r.current(a, p) || !available() {
				return
			}
			if !ok || err != nil {
				// log-exempt: 预期的缺失：调试器的临时源文件可能已删除。
				if err != nil && !errors.Is(err, os.ErrNotExist) && !errors.Is(err, context.Canceled) {
					a.backgroundFailed("debug_source", documentLogError(err))
				}
				return
			}
			// Use the verified bytes directly. Reopening the path could
			// follow a replaced link or commit a result after resume.
			focus := a.focus
			defer func() { a.focus = focus }()
			// Preserve the caller for Back without filling the history with
			// every step made inside the same script.
			if tab == nil || tab != a.selectedEditorDocument() {
				a.recordNavigationJump(p, path, line, column)
			}
			if tab == nil {
				a.placeDocument(p, path, filepath.Base(path), content, grammar, language)
				tab = p.docs.byPath(path)
				if tab == nil {
					return
				}
				tab.encoding, tab.hasBOM, tab.diskBytes = read.encoding, read.hasBOM, read.disk
				if language != "" {
					a.startPluginServer(language)
				}
			} else if tab != a.selectedEditorDocument() {
				a.selectDocument(p, tab.id)
			}
			if tab == a.selectedEditorDocument() {
				tab.view.GoToNavigation(line, column, false)
			}
		}
	})
}
