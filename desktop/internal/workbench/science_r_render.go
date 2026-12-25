package workbench

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/caovc/openide/desktop/internal/documentio"
	"github.com/caovc/openide/desktop/internal/editor/rope"
	"github.com/caovc/openide/desktop/internal/i18n"
)

type scienceRRender struct {
	format  scienceRRenderFormat
	cancel  context.CancelFunc
	stopped bool
}

func (job *scienceRRender) stop() {
	if job != nil && !job.stopped {
		job.stopped = true
		job.cancel()
	}
}

func (v *scienceRChunks) cancelRender() {
	if v != nil {
		v.render.stop()
	}
}

// The render log can name arbitrary files. Only a closed fence in the
// original editor, with the known temporary input name, may move the caret.
var (
	rRenderLocation       = regexp.MustCompile(`^Quitting from source\.(Rmd|qmd):([0-9]+)-([0-9]+)( \[[^\r\n]*\])?$`)
	rRenderLegacyLocation = regexp.MustCompile(`^Quitting from lines ([0-9]+)-([0-9]+)( \[[^\r\n]*\])? \(source\.(Rmd|qmd)\)$`)
)

func scienceRRenderErrorLine(source rope.Rope, relative, log string) int {
	ext := filepath.Ext(relative)
	guard := newScienceRChunkGuard(source)
	for line := range strings.SplitSeq(log, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "Quitting from ") {
			continue
		}
		var first, last, kind string
		if m := rRenderLocation.FindStringSubmatch(line); m != nil {
			kind, first, last = m[1], m[2], m[3]
		} else if m := rRenderLegacyLocation.FindStringSubmatch(line); m != nil {
			kind, first, last = m[4], m[1], m[2]
		} else {
			continue
		}
		start, err := strconv.Atoi(first)
		end, endErr := strconv.Atoi(last)
		if err != nil || endErr != nil || !strings.EqualFold(ext, "."+kind) || start < 1 || end <= start ||
			guard.closed[start] != end || !scienceRChunkHeader.MatchString(strings.TrimLeft(strings.TrimSpace(source.Line(start-1)), "`")) {
			continue
		}
		for i := start; i < end-1; i++ {
			if text := strings.TrimSpace(source.Line(i)); text != "" && !strings.HasPrefix(text, "#|") {
				return i + 1
			}
		}
		return start
	}
	return 0
}

func (a *App) startScienceRRender(p *project, d *document, v *scienceRChunks, run *scienceRChunkRun) {
	s := &p.science
	client := s.client
	if client == nil || client.ArkDirectory() == "" || s.render != nil || !p.trust.allowed() {
		a.operationRejected("science_render", "session_unavailable")
		a.notify(i18n.Shared(a.language(), "desktop.science.render.busy"))
		return
	}
	revision := p.trust.revision
	req := scienceRRenderRequest{
		root: p.root, relative: run.relative, snapshot: run.snapshot, engine: v.engine.Engine, format: run.format,
		launcher: s.launcher, artifacts: client.ArkDirectory(), allowed: p.trust.allowed,
	}
	v.resetPanel()
	v.history.log, v.history.logLine = "", 0
	v.history.cursor = run.snapshot.LineOf(run.caret) + 1
	v.preview = nil
	job := &scienceRRender{format: req.format}
	s.render, v.render = job, job
	job.cancel = a.background(p, 5*time.Minute, func(ctx context.Context) func(*App) {
		child, cancel := context.WithCancel(ctx)
		defer cancel()
		detach := context.AfterFunc(client.ArtifactContext(), cancel)
		defer detach()
		result, err := req.run(child)
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		return func(a *App) {
			if s.render == job {
				s.render = nil
			}
			if v.render == job {
				v.render = nil
			}
			if a.closingProject || p.root != req.root || !p.trust.allowed() || p.trust.revision != revision ||
				p.docs.find(d.id) != d || d.rChunks != v || !v.current(p, d) || d.dirty() || d.conflicted ||
				s.client != client || client.ArtifactContext().Err() != nil || !req.snapshot.Same(d.view.TextSnapshot()) {
				a.discardScienceRPreview(result.path)
				return
			}
			if job.stopped {
				err = context.Canceled
			}
			lang := a.language()
			v.renderLog = true
			defer v.rememberRenderLog()
			omitted := i18n.Shared(lang, "desktop.science.truncated")
			scienceAppend(&v.result, result.log, omitted)
			if err != nil {
				v.logOpen = true
				a.discardScienceRPreview(result.path)
				message := req.format.failed(lang)
				switch {
				case errors.Is(err, context.Canceled):
					message = i18n.Shared(lang, "desktop.science.render.stopped")
				case errors.Is(err, context.DeadlineExceeded):
					message = i18n.Shared(lang, "desktop.science.render.timeout")
				case errors.Is(err, documentio.ErrTooLarge):
					if req.format == rRenderHTML {
						message = i18n.Shared(lang, "desktop.science.render.large")
					} else {
						message = i18n.Shared(lang, "desktop.science.render.document.large")
					}
				case errors.Is(err, errRRenderChanged):
					message = i18n.Shared(lang, "desktop.science.chunk.changed")
				case errors.Is(err, errRRenderTool), errors.Is(err, errRBuildLauncher), errors.Is(err, errRBuildRenv):
					message = i18n.Shared(lang, "desktop.science.render.tools")
				default:
					v.errorLine = scienceRRenderErrorLine(req.snapshot, req.relative, result.log)
				}
				if !errors.Is(err, context.Canceled) {
					a.operationFailed("science_render", documentLogError(err))
				}
				scienceAppend(&v.result, "! "+message, omitted)
				v.output.view.ScrollToEnd()
				return
			}
			// Keep a successful render's verbose tool output available on
			// demand without taking more space away from the source.
			v.output.view.ScrollToEnd()
			result.log = ""
			v.preview = &result
			// Binary reports are saved explicitly. Keep them separate so
			// repeated exports cannot evict the currently displayed HTML.
			if result.format != rRenderHTML {
				s.reportPaths = append(s.reportPaths, result.path)
				if len(s.reportPaths) > scienceWidgetLimit {
					a.discardScienceRPreview(s.reportPaths[0])
					s.reportPaths = s.reportPaths[1:]
				}
				return
			}
			a.setScienceWidget(p, result.path)
			s.renderPaths = append(s.renderPaths, result.path)
			if len(s.renderPaths) > scienceWidgetLimit {
				a.discardScienceRPreview(s.renderPaths[0])
				s.renderPaths = s.renderPaths[1:]
			}
			if a.selectedEditorDocument() == d && p.scienceProfile() == s.active() {
				a.selectScienceTool(p, itemScienceViewer)
			}
		}
	})
}

// Only remove the one file and empty directory which this renderer created.
func (a *App) discardScienceRPreview(path string) {
	if path == "" {
		return
	}
	a.background(nil, 0, func(ctx context.Context) func(*App) {
		for _, target := range []string{path, filepath.Dir(path)} {
			if err := os.Remove(target); err != nil && !errors.Is(err, os.ErrNotExist) {
				a.backgroundFailedIn(ctx, "science_render_cleanup", documentLogError(err))
			}
		}
		return nil
	})
}
