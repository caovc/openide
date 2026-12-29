package workbench

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/editor/syntax"
	"github.com/caovc/openide/desktop/internal/editorview"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
)

type debugSourceIntent uint8

const (
	debugSourceAutomatic  debugSourceIntent = iota
	debugSourceFrameClick                   // A direct row click may recover a draft.
	debugSourceReturn                       // Move editor focus only to a verified source line.
)

// Capture the user's place before requesting the stack. Neither a late
// stack nor a late file read should take the user back after a navigation.
type scienceDebugSource struct {
	session    *debugSession
	root       string
	trust      uint64
	foreground sciencePlotForeground
	intent     debugSourceIntent
	cancel     context.CancelFunc
}

func (a *App) captureScienceDebugSource(p *project) *scienceDebugSource {
	s := p.debug.activeSession()
	if s == nil || s.adapterID != integrations.R.DebugAdapterID || !a.localScienceBuild(p) || !p.trust.allowed() {
		return nil
	}
	return &scienceDebugSource{session: s, root: p.root, trust: p.trust.revision, foreground: currentSciencePlotForeground(p)}
}

// Normalize Ark's physical paths before selecting a project frame, so the
// stack, variables, gutter and editor all refer to the same document. This
// step is lexical only. File access still verifies the directory and each
// path component off the window thread.
func (r *scienceDebugSource) projectFrames(frames []core.DebugStackFrame) []core.DebugStackFrame {
	if r == nil {
		return frames
	}
	root := r.session.scienceRoot
	if root == nil || root.path != r.root || root.path == root.resolved {
		return frames
	}
	frames = slices.Clone(frames)
	for i, frame := range frames {
		path := frame.SourcePath
		if frame.SourceReference != nil || frame.Line <= 0 || !filepath.IsAbs(path) || filepath.Clean(path) != path ||
			integrations.ForSource(path) != &integrations.R {
			continue
		}
		// The launch script already uses the editor's spelling. The link
		// itself may even live inside the resolved directory.
		if _, local := projectRelative(root.path, path); local {
			continue
		}
		if relative, ok := debugScriptRelative(root.resolved, path); ok {
			frames[i].SourcePath = filepath.Join(root.path, filepath.FromSlash(relative))
		}
	}
	return frames
}

func debugScriptRelative(root, path string) (string, bool) {
	relative, local := projectRelative(root, path)
	return relative, local && filepath.IsLocal(relative) && !strings.ContainsAny(relative, "\\:") &&
		strings.IndexFunc(relative, unicode.IsControl) < 0
}

func (root *scienceDebugRoot) unchanged(path string) bool {
	if root == nil {
		return true
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || path != root.path || resolved != root.resolved {
		return false
	}
	info, err := os.Lstat(resolved)
	return err == nil && info.IsDir() && os.SameFile(root.info, info)
}

func (v *debugVariables) cancelSource() {
	v.sourceSerial++
	if v.source != nil {
		v.source.cancel()
		v.source = nil
	}
}

// A click can also open a filtered frame or recover a draft. Keep those
// options tied to the exact frame whose source the user requested.
func (a *App) openScienceDebugFrame(p *project, session *debugSession, frame core.DebugStackFrame) bool {
	if session.adapterID != integrations.R.DebugAdapterID || p.remote != nil || p.standalone ||
		frame.SourceReference != nil || frame.Line <= 0 || integrations.ForSource(frame.SourcePath) != &integrations.R {
		return false
	}
	if _, local := projectRelative(p.root, frame.SourcePath); !local {
		return false
	}
	if r := a.captureScienceDebugSource(p); r != nil && r.current(a, p) {
		r.intent = debugSourceFrameClick
		r.open(a, p)
	}
	return true
}

// Use the editor's own encoding detection. A lossy or binary result cannot
// be used to position an execution marker, even when an adapter supplied a
// valid file name and line number.
type debugSourceDecoder struct{ editorKernel }

func (d debugSourceDecoder) DecodeFileBytes(ctx context.Context, raw []byte, encoding string) (core.DecodedFile, error) {
	if d.editorKernel == nil {
		return core.DecodedFile{}, errUnsupportedEncoding
	}
	decoded, err := d.editorKernel.DecodeFileBytes(ctx, raw, encoding)
	if err != nil {
		return core.DecodedFile{}, err
	}
	if decoded.Lossy {
		return core.DecodedFile{}, errLossyDecode
	}
	kind, err := core.ClassifyDocumentString(decoded.Text)
	if err != nil {
		return core.DecodedFile{}, err
	}
	if kind != core.DocumentPlainText {
		return core.DecodedFile{}, errNotText
	}
	return decoded, nil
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
	selection, serial := p.debug.vars.selection, p.debug.vars.sourceSerial
	a.post(func(a *App) {
		if r.current(a, p) && p.debug.vars.selection == selection && p.debug.vars.sourceSerial == serial {
			r.open(a, p)
		}
	})
}

func (r *scienceDebugSource) location(frame core.DebugStackFrame) (string, bool) {
	path := frame.SourcePath
	relative, local := debugScriptRelative(r.root, path)
	return relative, local && frame.SourceReference == nil && (!frame.IsFiltered || r.intent != debugSourceAutomatic) &&
		frame.Line > 0 && filepath.IsAbs(path) && filepath.Clean(path) == path && integrations.ForSource(path) == &integrations.R
}

func (r *scienceDebugSource) available(p *project, frame core.DebugStackFrame, tab *document) bool {
	path := frame.SourcePath
	if r.intent == debugSourceReturn {
		d := &p.debug
		if !d.currentRFrame() || d.busyRLocals() || p.trust.asking || d.frames[d.vars.frame] != frame ||
			r.session.ambiguousSource(path) != "" || tab != nil && (tab.checking || tab.checkFailed || tab.checkPending) {
			return false
		}
	}
	return r.session.availableSourceLine(p, path, frame.Line, tab)
}

func (s *debugSession) availableSourceLine(p *project, path string, line int64, tab *document) bool {
	return !p.docs.opening[path] && p.docs.byPath(path) == tab && !s.sourcePathEdited(p, path) &&
		(tab == nil || !tab.virtual && !tab.large && !tab.scratch && !tab.dirty() && !tab.saving &&
			!tab.conflicted && !tab.conflictMissing && !tab.editorComposing() && line <= int64(tab.view.TextSnapshot().LineCount()))
}

func (r *scienceDebugSource) open(a *App, p *project) {
	d := &p.debug
	if d.vars.frame < 0 || d.vars.frame >= len(d.frames) {
		return
	}
	frame := d.frames[d.vars.frame]
	path := frame.SourcePath
	relative, local := r.location(frame)
	if !local {
		return
	}
	tab := p.docs.byPath(path)
	closed := r.session.bindings.scripts[path].closed
	expanded := p.scienceLayout.expanded
	line, column := int(frame.Line-1), int(max(1, frame.Column)-1)
	available := func() bool {
		return r.available(p, frame, tab) && r.session.bindings.scripts[path].closed == closed &&
			(r.intent != debugSourceReturn || p.scienceLayout.expanded == expanded)
	}
	if !available() {
		return
	}
	registry, recovery := a.syntaxRegistry(), a.recovery
	codec, _ := a.kernel.(editorKernel)
	var read documentRead
	var changed bool
	var restored recoveredDocument
	var content editorview.Content
	var grammar *syntax.Syntax
	var language string
	root := r.session.scienceRoot
	prepare := func(ctx context.Context) (bool, error) {
		base := r.root
		if root != nil {
			if !root.unchanged(r.root) {
				return false, nil
			}
			base = root.resolved
		}
		if tab != nil {
			// Stepping through a file already open needs no second copy.
			_, ok := scienceBuildProjectFile(base, relative)
			return ok, ctx.Err()
		}
		// Let the normal open action handle a recoverable editor draft.
		if r.intent != debugSourceFrameClick && recovery != nil {
			if _, draft, err := recovery.store.Load(r.root, path); err != nil || draft {
				return false, err
			}
		}
		if err := ctx.Err(); err != nil {
			return false, err
		}
		var err error
		read, err = readDocumentEncoded(ctx, debugSourceDecoder{codec}, func(_ context.Context, _ string, limit int64) ([]byte, error) {
			return readScienceProjectFile(base, relative, limit)
		}, path)
		if err != nil {
			return false, err
		}
		if err := ctx.Err(); err != nil {
			return false, err
		}
		if r.intent == debugSourceFrameClick {
			restored = a.prepareRecoveredDocument(ctx, p, path, read.text, nil)
			if restored.err != nil {
				return false, restored.err
			}
		}
		if restored.found {
			content = restored.disk
		} else {
			content = editorview.Prepare(read.text)
		}
		if closed != nil && !restored.found {
			same, err := closed.matches(ctx, content.Snapshot())
			if !same || err != nil {
				changed = err == nil
				return false, err
			}
		}
		if !restored.found && frame.Line > int64(content.Snapshot().LineCount()) {
			return false, nil
		}
		language, grammar = a.resolveDocumentLanguage(ctx, registry, path, content.Snapshot())
		return true, ctx.Err()
	}
	d.vars.source = r
	r.cancel = a.background(p, debugOperationTimeout, func(ctx context.Context) func(*App) {
		ok, err := prepare(ctx)
		if (ok || changed) && !root.unchanged(r.root) {
			ok, changed = false, false
		}
		return func(a *App) {
			if d.vars.source != r {
				return
			}
			d.vars.source = nil
			if !r.current(a, p) || !available() {
				return
			}
			if r.intent == debugSourceReturn && !ok && err == nil {
				a.notify(i18n.Shared(a.language(), "desktop.science.debug.sourceUnavailable"))
			}
			if changed {
				a.invalidateSessionScript(p, r.session, path)
				return
			}
			if !ok || err != nil {
				if r.intent != debugSourceAutomatic && err != nil && !errors.Is(err, context.Canceled) {
					a.notifyError(a.text.Editor.OpenFailed(filepath.Base(path), a.documentReason(err)))
				}
				// log-exempt: 预期的缺失：调试器的临时源文件可能已删除。
				if err != nil && !errors.Is(err, os.ErrNotExist) && !errors.Is(err, context.Canceled) {
					a.backgroundFailed("debug_source", documentLogError(err))
				}
				return
			}
			// Use the verified bytes directly. Reopening the path could
			// follow a replaced link or commit a result after resume.
			if r.intent != debugSourceReturn {
				focus := a.focus
				defer func() { a.focus = focus }()
			}
			// Preserve the caller for Back without filling the history with
			// every step made inside the same script.
			if r.intent != debugSourceAutomatic || tab == nil || tab != a.selectedEditorDocument() {
				a.recordNavigationJump(p, path, line, column)
			}
			if tab == nil {
				a.placeDocument(p, path, filepath.Base(path), content, grammar, language)
				tab = p.docs.byPath(path)
				if tab == nil {
					return
				}
				tab.encoding, tab.hasBOM, tab.diskBytes = read.encoding, read.hasBOM, read.disk
				if closed != nil && !restored.found {
					a.bindReopenedDebugScript(p, r.session, tab)
				}
				a.applyRecoveredDocument(p, tab, restored)
				if language != "" {
					a.startPluginServer(language)
				}
			} else if tab != a.selectedEditorDocument() {
				a.selectDocument(p, tab.id)
			}
			if !restored.found && tab == a.selectedEditorDocument() {
				tab.view.GoToNavigation(line, column, false)
				if r.intent == debugSourceReturn {
					p.scienceLayout.expanded = ""
					a.focusDocument(tab.id)
				}
			}
		}
	})
}
