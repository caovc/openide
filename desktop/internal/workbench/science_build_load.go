package workbench

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

// The Build tool owns the links. Run retains the original log and the R
// console owns loaded objects, diagnostics and the session lifetime.
type scienceBuildSession struct {
	failedRun                        string
	token, generation, trustRevision uint64
	partial                          bool
	source                           *datasession.CommandSource
	list                             ui.ListState
}

type scienceBuildActionID int

const (
	scienceBuildLoad scienceBuildActionID = iota
	scienceBuildChooseLog
	scienceBuildRunLog
	scienceBuildLogLimit = 256 << 10
)

var scienceBuildToken atomic.Uint64

func (v *scienceBuildSession) current(p *project) bool {
	return p.trust.allowed() && v.trustRevision == p.trust.revision &&
		v.generation == p.science.rGeneration && p.science.active() == &integrations.R &&
		p.scienceProfile() == &integrations.R
}

func (v *scienceBuildSession) failedEntry(p *project) *runEntry {
	if v.failedRun != "" {
		if op := p.runEntry(v.failedRun); op != nil && !op.running && op.outcome == runFailed {
			return op
		}
	}
	return nil
}

func (a *App) canScienceBuildSession(p *project, r *scienceBuildState) bool {
	return a.localScienceBuild(p) && r != nil && p.build.rPackage == r && r.pkg.name != "" &&
		p.build.operation == nil && !r.choosing && a.canSwitchScienceProfile(p) &&
		!p.science.rSessionDialogOpen() && p.science.active() == &integrations.R && p.scienceProfile() == &integrations.R
}

func (a *App) requestScienceBuildSession(p *project, r *scienceBuildState, action scienceBuildActionID) {
	if !a.canScienceBuildSession(p, r) {
		return
	}
	client, generation, root := p.science.client, p.science.rGeneration, p.root
	current := func() bool {
		return a.canScienceBuildSession(p, r) && p.trust.allowed() && p.root == root &&
			client == p.science.client && generation == p.science.rGeneration
	}
	a.requireProjectTrust(p, func() {
		if !current() {
			return
		}
		revision := p.trust.revision
		ready := func() bool { return current() && revision == p.trust.revision }
		switch action {
		case scienceBuildLoad:
			start := func(ok bool) {
				if ok && ready() {
					a.loadScienceBuildPackage(p, r, ready)
				}
			}
			if a.projectHasPendingWrites(p) {
				a.saveProjectDocuments(p, start)
			} else {
				start(true)
			}
		case scienceBuildChooseLog:
			a.chooseScienceBuildLog(p, r, ready)
		case scienceBuildRunLog:
			entry := r.session.failedEntry(p)
			if entry == nil {
				return
			}
			text, partial := scienceBuildLogTail(&entry.output)
			if text == "" {
				a.notifyInfo(i18n.Shared(a.language(), "desktop.science.build.none"))
				return
			}
			a.sendScienceBuildSession(p, r, datasession.Request{Op: "cmdSource", LogText: text, Silent: true}, partial)
		}
	})
}

// Recheck the same DESCRIPTION the panel displayed, after saving editors
// and before asking pkgload to run any code in the selected interpreter.
func (a *App) loadScienceBuildPackage(p *project, r *scienceBuildState, ready func() bool) {
	root, pkg := p.root, r.pkg
	r.choosing = true
	a.background(p, 10*time.Second, func(context.Context) func(*App) {
		current, err := readScienceBuildPackage(root)
		return func(a *App) {
			r.choosing = false
			if !ready() {
				return
			}
			if err != nil || current != pkg {
				if err != nil {
					a.operationFailed("science_build_description", documentLogError(err))
				} else {
					a.operationRejected("science_build_description", "changed")
				}
				p.build.rPackage = nil
				a.notifyError(i18n.Shared(a.language(), "desktop.science.build.packageChanged"))
				return
			}
			a.sendScienceBuildSession(p, r, datasession.Request{Op: "loadAll", Name: pkg.name, Load: true}, false)
		}
	})
}

// Inspect the tail on demand without copying the entire output buffer.
// Keep only whole lines within the same byte limits as the R parser.
func scienceBuildLogTail(b *outputBuffer) (string, bool) {
	total := b.count()
	lines := make([]string, 0, min(total, 4096))
	partial := b.start > 0 || total > 4096
	remaining := scienceBuildLogLimit
	for i := total - 1; i >= max(0, total-4096); i-- {
		text := b.row(i).text
		if len(text) > 4096 || !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
			partial = true
			continue
		}
		if text == "" {
			continue
		}
		if len(text)+1 > remaining {
			partial = true
			break
		}
		remaining -= len(text) + 1
		lines = append(lines, text)
	}
	slices.Reverse(lines)
	return strings.Join(lines, "\n"), partial
}

func (a *App) chooseScienceBuildLog(p *project, r *scienceBuildState, ready func() bool) {
	title := i18n.Shared(a.language(), "desktop.science.build.readLog")
	options := app.OpenFileOptions{Title: title, Filters: []app.FileFilter{{Name: title, Pattern: "*.log;*.Rout;*.Rout.fail;*.txt"}}}
	r.choosing = true
	root := p.root
	a.background(p, 0, func(context.Context) func(*App) {
		paths, err := app.OpenFiles(options)
		relative := ""
		if err == nil && len(paths) == 1 {
			if path, inside := projectRelative(root, paths[0]); inside {
				lower := strings.ToLower(path)
				if strings.HasSuffix(lower, ".log") || strings.HasSuffix(lower, ".rout") ||
					strings.HasSuffix(lower, ".rout.fail") || strings.HasSuffix(lower, ".txt") {
					if info, ok := scienceBuildProjectFile(root, path); ok && info.Size() <= scienceBuildLogLimit {
						relative = path
					}
				}
			}
		}
		return func(a *App) {
			r.choosing = false
			if !ready() || errors.Is(err, app.ErrCanceled) || errors.Is(err, context.Canceled) || err == nil && len(paths) == 0 {
				return
			}
			if err != nil || relative == "" {
				if err != nil {
					a.operationFailed("science_build_log", documentLogError(err))
				} else {
					a.operationRejected("science_build_log", "invalid_file")
				}
				a.notifyError(i18n.Shared(a.language(), "desktop.science.build.invalidLog"))
				return
			}
			a.sendScienceBuildSession(p, r, datasession.Request{Op: "cmdSource", Path: relative, Silent: true}, false)
		}
	})
}

func (a *App) sendScienceBuildSession(p *project, r *scienceBuildState, req datasession.Request, partial bool) {
	req.BuildToken = scienceBuildToken.Add(1)
	r.session = scienceBuildSession{
		failedRun: r.session.failedRun, token: req.BuildToken, partial: partial,
		generation: p.science.rGeneration, trustRevision: p.trust.revision,
	}
	if req.Op == "loadAll" {
		p.science.tables.markStale()
		a.openToolWindow(itemScience)
		p.science.panels.console.view.ScrollToEnd()
	}
	a.sendScience(p, req)
}

// Continue normal console, environment and completion publication. The
// first request can also carry the implicit R startup response.
func (a *App) receiveScienceBuildSession(p *project, req datasession.Request, reply *datasession.Response, err error) {
	r := p.build.rPackage
	if req.BuildToken == 0 || r == nil || r.session.token != req.BuildToken || !r.session.current(p) {
		return
	}
	lang := a.language()
	v := &r.session
	v.token = 0
	if err != nil {
		if req.Silent {
			a.notifyError(scienceSessionError(lang, p.science.active(), p.science.launcher, *reply, err))
		}
		return
	}
	if req.Op == "loadAll" {
		p.science.packages = nil
		if reply.Interrupted {
			// The console reports the interruption once, as for user code.
			return
		}
		info := reply.PackageLoad
		valid := info != nil && info.Name == r.pkg.name && info.Version == r.pkg.version &&
			info.Root == "" && info.Session && info.PID > 0
		if reply.OK && valid && info.Loaded {
			message := i18n.SharedFormat(lang, "desktop.science.build.loaded", map[string]string{
				"package": info.Name, "pid": strconv.Itoa(info.PID),
			})
			if reply.Output != "" && !strings.HasSuffix(reply.Output, "\n") {
				reply.Output += "\n"
			}
			reply.Output += message + "\n"
			a.notifyInfo(message)
			return
		}
		a.operationRejected("science_build_load", "session_rejected")
		message := i18n.Shared(lang, "desktop.science.build.loadProblem")
		if reply.ErrorCode == "packageLoaderMissing" {
			message = i18n.Shared(lang, "desktop.science.build.loaderMissing")
			reply.Error = message
		}
		if reply.OK || reply.Error == "" {
			reply.OK, reply.Error = false, message
		}
		a.notifyError(message)
		if !valid {
			return
		}
	} else if req.Op != "cmdSource" || !reply.OK || reply.CmdSource == nil {
		a.operationRejected("science_build_log", "session_rejected")
		a.notifyError(i18n.Shared(lang, "desktop.science.build.invalidLog"))
		return
	}
	source := reply.CmdSource
	if source == nil || source.Package != "" || source.Path != req.Path || len(source.Locations) > 32 {
		return
	}
	for _, loc := range source.Locations {
		if !scienceBuildLocationValid(loc) {
			a.operationRejected("science_build_log", "invalid_location")
			a.notifyError(i18n.Shared(lang, "desktop.science.build.sourceMissing"))
			return
		}
	}
	if len(source.Locations) == 0 {
		if req.Op == "cmdSource" {
			a.notifyInfo(i18n.Shared(lang, "desktop.science.build.none"))
		}
		return
	}
	v.source, v.partial = source, v.partial || source.Truncated
}

func scienceBuildLocationValid(loc datasession.CommandLocation) bool {
	switch strings.ToLower(filepath.Ext(loc.Path)) {
	case ".r", ".rd", ".rmd", ".qmd":
	default:
		return false
	}
	return loc.Line > 0 && loc.Line <= 10000000 && loc.Column >= 0 && loc.Column <= 1000000 &&
		len(loc.Path) <= 4096 && utf8.ValidString(loc.Path) && !strings.ContainsAny(loc.Path, "\\:\r\n\x00") &&
		filepath.IsLocal(loc.Path) && filepath.ToSlash(filepath.Clean(loc.Path)) == loc.Path
}

// Both the picker and source clicks are checked off the UI thread. A
// link might have replaced the file since R resolved the original path.
func scienceBuildProjectFile(root, relative string) (os.FileInfo, bool) {
	if !filepath.IsLocal(relative) || filepath.ToSlash(filepath.Clean(relative)) != relative {
		return nil, false
	}
	base, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, false
	}
	path := filepath.Join(base, filepath.FromSlash(relative))
	real, err := filepath.EvalSymlinks(path)
	if err != nil || path != real {
		return nil, false
	}
	info, err := os.Lstat(path)
	return info, err == nil && info.Mode().IsRegular()
}

func (a *App) openScienceBuildSource(p *project, r *scienceBuildState, source *datasession.CommandSource, index int) {
	current := func() bool {
		return a.localScienceBuild(p) && p.build.rPackage == r && r.session.current(p) && r.session.source == source
	}
	if !current() || source == nil || index < 0 || index >= len(source.Locations) {
		return
	}
	loc, root := source.Locations[index], p.root
	if !scienceBuildLocationValid(loc) {
		return
	}
	a.background(p, 10*time.Second, func(context.Context) func(*App) {
		_, ok := scienceBuildProjectFile(root, loc.Path)
		return func(a *App) {
			if !current() || p.root != root {
				return
			}
			if !ok {
				a.operationRejected("science_build_source", "invalid_file")
				a.notifyError(i18n.Shared(a.language(), "desktop.science.build.sourceMissing"))
				return
			}
			a.openFileAtPosition(p, filepath.Join(root, filepath.FromSlash(loc.Path)), zeroBased(loc.Line), zeroBased(loc.Column))
		}
	})
}
