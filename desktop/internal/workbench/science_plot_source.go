package workbench

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/editor/rope"
	"github.com/caovc/openide/desktop/internal/editor/syntax"
	"github.com/caovc/openide/desktop/internal/editorview"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
)

func validSciencePlotLocation(loc datasession.PlotSource) bool {
	path := loc.Path
	return loc.Line >= 1 && loc.Line <= 10000000 && len(path) <= 4096 && utf8.ValidString(path) &&
		!strings.ContainsAny(path, "\\:") && strings.IndexFunc(path, unicode.IsControl) < 0 &&
		filepath.IsLocal(path) && filepath.ToSlash(filepath.Clean(path)) == path && strings.EqualFold(filepath.Ext(path), ".r")
}

func sciencePlotLocation(p *project, d *document, line int) *datasession.PlotSource {
	if p == nil || p.standalone || p.remote != nil || !p.trust.allowed() || !filepath.IsAbs(p.root) ||
		d == nil || d.view == nil || d.scratch || d.virtual || d.large || d.saving || d.conflicted ||
		d.conflictMissing || d.dirty() || d.view.IsComposing() || p.docs.find(d.id) != d {
		return nil
	}
	path, ok := projectRelative(p.root, d.path)
	loc := datasession.PlotSource{Path: path, Line: line}
	if !ok || !validSciencePlotLocation(loc) || line > d.view.TextSnapshot().LineCount() {
		return nil
	}
	return &loc
}

// Capture immutable saved text on the window thread. Neither disk access nor
// hashing should delay a frame. A changed file simply omits plot metadata.
type sciencePlotSnapshot struct {
	root  string
	loc   datasession.PlotSource
	saved rope.Rope
	disk  []byte
}

func captureSciencePlotSource(p *project, loc *datasession.PlotSource) *sciencePlotSnapshot {
	if loc == nil || !validSciencePlotLocation(*loc) {
		return nil
	}
	d := p.docs.byPath(filepath.Join(p.root, filepath.FromSlash(loc.Path)))
	if saved := sciencePlotLocation(p, d, loc.Line); saved == nil || saved.Path != loc.Path {
		return nil
	}
	return &sciencePlotSnapshot{root: p.root, loc: *loc, saved: d.view.SavedSnapshot(), disk: d.diskBytes}
}

func (s *sciencePlotSnapshot) matches(raw []byte) bool {
	if s.disk != nil {
		return bytes.Equal(raw, s.disk)
	}
	return s.saved.EqualBytes(raw)
}

func (s *sciencePlotSnapshot) confirm() *datasession.PlotSource {
	if s == nil {
		return nil
	}
	raw := readSciencePlotSource(s.root, s.loc)
	if raw == nil || !s.matches(raw) {
		return nil
	}
	loc := s.loc
	loc.Version = sciencePlotSourceVersion(raw)
	return &loc
}

func sciencePlotSourceVersion(raw []byte) string {
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}

// Validate every component and constrain the actual read to the root even if
// a directory is replaced after validation. Never reopen by an unverified name.
func readSciencePlotSource(root string, loc datasession.PlotSource) []byte {
	const limit = 16 << 20
	if !validSciencePlotLocation(loc) {
		return nil
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil
	}
	defer dir.Close()
	info, ok := scienceBuildProjectFile(root, loc.Path)
	if !ok || info.Size() <= 0 || info.Size() > limit {
		return nil
	}
	file, err := dir.Open(filepath.FromSlash(loc.Path))
	if err != nil {
		return nil
	}
	defer file.Close()
	actual, err := file.Stat()
	if err != nil || !os.SameFile(info, actual) {
		return nil
	}
	raw, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil || int64(len(raw)) != info.Size() {
		return nil
	}
	return raw
}

func (v *scienceViewers) selectedPlotSource(png string) *datasession.PlotSource {
	i := v.plotIndex
	if i < 0 || i >= len(v.plotPaths) || i >= len(v.plotSources) || v.plotPaths[i] != png {
		return nil
	}
	return v.plotSources[i]
}

func (a *App) sciencePlotSourceMissing() {
	a.operationRejected("science_plot_source", "source_unavailable")
	a.notifyInfo(i18n.Shared(a.language(), "desktop.science.plotSource.unavailable"))
}

// Several editor tabs (tables, output, terminals) have no document. Track
// their member as well, so a delayed reply cannot overtake a later navigation.
type sciencePlotForeground struct {
	group, member           string
	doc                     *document
	revision, anchor, caret int
	cell                    int
	composing               bool
}

func currentSciencePlotForeground(p *project) sciencePlotForeground {
	f := sciencePlotForeground{group: p.docs.group, doc: p.selectedDocument(p.docs.group)}
	if g := p.terms.bench.Group(f.group); g != nil {
		f.member = g.Selected
	}
	if f.doc != nil {
		f.revision = f.doc.view.Revision()
		f.anchor, f.caret = f.doc.view.SelectionOffsets()
		f.composing = f.doc.editorComposing()
		if notebook := f.doc.visibleNotebook(p); notebook != nil {
			sel := notebook.editor.GetEditor().Selection()
			f.cell, f.anchor, f.caret = notebook.index+1, sel.Start, sel.End
		}
	}
	return f
}

// A historical plot cannot authorize a file open. The session must still know
// this PNG and the file must match both the original script and any open tab.
func (a *App) openSciencePlotSource(p *project, png string) {
	if !a.localScienceBuild(p) || !p.trust.allowed() {
		return
	}
	s := &p.science
	source := s.selectedPlotSource(png)
	if source == nil || s.plotLookup != nil || s.client == nil || s.busy || s.active() != &integrations.R {
		return
	}
	loc := *source
	if !validSciencePlotLocation(loc) || loc.Version == "" {
		a.sciencePlotSourceMissing()
		return
	}
	root, client, generation, trust := p.root, s.client, s.rGeneration, p.trust.revision
	path := filepath.Join(root, filepath.FromSlash(loc.Path))
	d := p.docs.byPath(path)
	open := captureSciencePlotSource(p, source)
	var revision int
	if d != nil {
		if open == nil {
			a.sciencePlotSourceMissing()
			return
		}
		revision = d.view.Revision()
	}
	foreground := currentSciencePlotForeground(p)
	if foreground.composing {
		return
	}
	s.plotLookup = &loc
	registry, recovery := a.syntaxRegistry(), a.recovery
	codec, _ := a.kernel.(editorKernel)
	a.background(p, 10*time.Second, func(ctx context.Context) func(*App) {
		var read documentRead
		var content editorview.Content
		var grammar *syntax.Syntax
		var language string
		ok := client.MatchPlotSource(ctx, png, loc)
		if ok {
			raw := readSciencePlotSource(root, loc)
			ok = raw != nil && sciencePlotSourceVersion(raw) == loc.Version
			if ok && open != nil {
				ok = open.matches(raw)
			} else if ok {
				// Use the verified bytes directly. A second open by pathname could
				// follow a replaced symlink or read a different file revision.
				if recovery != nil {
					// A pending editor draft belongs to the normal recovery flow.
					_, draft, err := recovery.store.Load(root, path)
					ok = err == nil && !draft
				}
				if ok {
					var err error
					read, err = readDocumentEncoded(ctx, codec, func(context.Context, string, int64) ([]byte, error) { return raw, nil }, path)
					ok = err == nil
				}
				if ok {
					content = editorview.Prepare(read.text)
					ok = loc.Line <= content.Snapshot().LineCount()
					language, grammar = a.resolveDocumentLanguage(ctx, registry, path, content.Snapshot())
				}
			}
		}
		ok = ok && ctx.Err() == nil
		return func(a *App) {
			if s.plotLookup != &loc {
				return
			}
			s.plotLookup = nil
			if !a.localScienceBuild(p) || !p.trust.allowed() || p.trust.revision != trust || p.root != root || currentSciencePlotForeground(p) != foreground ||
				s.client != client || s.rGeneration != generation || s.selectedPlotSource(png) != source || s.active() != &integrations.R {
				return
			}
			if !ok || p.docs.byPath(path) != d || p.docs.opening[path] ||
				d != nil && (d.view.Revision() != revision || sciencePlotLocation(p, d, loc.Line) == nil || !d.view.HasSavedSnapshot(open.saved)) {
				a.sciencePlotSourceMissing()
				return
			}
			if d != nil {
				a.openFileAtPosition(p, path, loc.Line-1, 0)
				return
			}
			a.recordNavigationJump(p, path, loc.Line-1, 0)
			a.placeDocument(p, path, filepath.Base(path), content, grammar, language)
			if doc := p.docs.byPath(path); doc != nil {
				doc.encoding, doc.hasBOM, doc.diskBytes = read.encoding, read.hasBOM, read.disk
				doc.view.GoToNavigation(loc.Line-1, 0, false)
				if language != "" {
					a.startPluginServer(language)
				}
			}
		}
	})
}
