package workbench

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/caovc/openide/desktop/internal/buildprocess"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/store"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
)

type scienceBuildState struct {
	pkg              scienceBuildPackage
	folded, choosing bool
	output           string
	session          scienceBuildSession
}

func (a *App) localScienceBuild(p *project) bool {
	return p != nil && p == a.project && !a.documentOnly && !a.closingProject &&
		!p.standalone && p.remote == nil && p.ctx != nil && p.ctx.Err() == nil && filepath.IsAbs(p.root)
}

// A negative probe is cached too. Reload and a save of DESCRIPTION
// invalidate it. In-flight reads cannot replace a newer detection.
func (a *App) ensureScienceBuild(p *project) {
	if !a.localScienceBuild(p) || p.build.rPackage != nil {
		return
	}
	state, root := &scienceBuildState{}, p.root
	p.build.rPackage = state
	a.background(p, 10*time.Second, func(ctx context.Context) func(*App) {
		pkg, err := readScienceBuildPackage(root)
		return func(a *App) {
			if p.build.rPackage != state {
				return
			}
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				a.backgroundFailed("science_build_detection", documentLogError(err))
			}
			state.pkg = pkg
		}
	})
}

// Read the console's selected executable without starting a session or
// accepting paths returned by a kernel. An unnamed, idle console follows
// preferences until it starts.
func (a *App) scienceBuildLauncher(s *scienceState) string {
	if s.active() == &integrations.R && (s.client != nil || s.activeRRecord().id != "") {
		return s.launcher
	}
	return a.scienceLauncher(&integrations.R)
}

// Reruns must respect the same in-progress picker and console request as
// the Build rows and script menu. Otherwise a new run could lose a pending
// load_all or failure-location reply.
func (a *App) scienceBuildBusy(p *project) bool {
	r := p.build.rPackage
	return p.build.operation != nil || p.trust.asking || a.closingProject ||
		r != nil && (r.choosing || r.session.token != 0 && r.session.current(p) && p.science.busy)
}

func (a *App) requestScienceBuild(p *project, pkg scienceBuildPackage, task scienceBuildTask) {
	a.requestScienceBuildTarget(p, pkg, task, scienceBuildFile{}, nil)
}

func (a *App) requestScienceBuildTarget(p *project, pkg scienceBuildPackage, task scienceBuildTask, file scienceBuildFile, current func() bool) {
	if !a.localScienceBuild(p) || a.scienceBuildBusy(p) || pkg.name == "" || current != nil && !current() {
		return
	}
	root, generation := p.root, p.science.rGeneration
	launcher := a.scienceBuildLauncher(&p.science)
	sameTarget := func() bool {
		return a.localScienceBuild(p) && p.root == root && p.science.rGeneration == generation &&
			a.scienceBuildLauncher(&p.science) == launcher
	}
	if !p.trust.allowed() {
		a.requireProjectTrust(p, func() {
			if sameTarget() {
				a.requestScienceBuildTarget(p, pkg, task, file, current)
			}
		})
		return
	}
	revision := p.trust.revision
	request := scienceBuildRequest{pkg: pkg, task: task, file: file, root: root, launcher: launcher}
	request.allowed = p.trust.allowed
	ready := func() bool {
		return sameTarget() && p.trust.allowed() && p.trust.revision == revision &&
			!a.scienceBuildBusy(p) && (current == nil || current())
	}
	start := func() {
		if !ready() {
			return
		}
		if a.projectHasPendingWrites(p) {
			a.saveProjectDocuments(p, func(ok bool) {
				if ok && ready() {
					a.startScienceBuild(p, request)
				}
			})
			return
		}
		a.startScienceBuild(p, request)
	}
	switch task {
	case rBuildInstall:
		state := p.build.rPackage
		if state == nil || state.choosing {
			return
		}
		state.choosing = true
		title := i18n.Shared(a.language(), "desktop.science.build.library")
		a.background(p, 0, func(context.Context) func(*App) {
			library, err := app.OpenDirectory(app.OpenDirectoryOptions{Title: title})
			if err == nil && filepath.IsAbs(library) {
				candidate := request
				candidate.library = library
				library, err = candidate.installLibrary()
			}
			return func(a *App) {
				state.choosing = false
				if !ready() || errors.Is(err, app.ErrCanceled) {
					return
				}
				if err != nil {
					a.operationFailed("science_build_library_picker", documentLogError(err))
					if errors.Is(err, errRBuildLibrary) {
						a.notifyError(i18n.Shared(a.language(), "desktop.science.build.unsafeLibrary"))
						return
					}
					a.notifyError(i18n.Shared(a.language(), "desktop.newProject.chooseFailed"))
					return
				}
				if filepath.IsAbs(library) {
					request.library = library
					a.confirmScienceBuild(request, start)
				}
			}
		})
	case rBuildDocument:
		a.confirmScienceBuild(request, start)
	default:
		start()
	}
}

// The last action receives focus, so Return cancels. Rerun always goes
// through the picker and confirmation again, including on a restored tab.
func (a *App) confirmScienceBuild(request scienceBuildRequest, start func()) {
	lang := a.language()
	identity := request.pkg.name + " " + request.pkg.version
	confirm := i18n.Shared(lang, "desktop.science.build.acceptDocument")
	message := i18n.SharedFormat(lang, "desktop.science.build.confirmDocument", map[string]string{"package": identity})
	if request.task == rBuildInstall {
		confirm = i18n.Shared(lang, "desktop.science.build.acceptInstall")
		message = i18n.SharedFormat(lang, "desktop.science.build.confirmInstall", map[string]string{"package": identity, "path": request.library})
	}
	a.prompts.queue = append(a.prompts.queue, &pluginPrompt{
		title: confirm, text: message,
		actions: []string{confirm, i18n.Shared(lang, "ui.cancel")},
		onAnswer: func(choice *int) {
			if choice != nil && *choice == 0 {
				start()
			}
		},
	})
}

func (a *App) cancelScienceBuild(p *project) {
	if op := p.build.operation; op != nil && op.scienceBuild && !op.cancelled {
		a.stopOperation(p, op)
	}
}

func (a *App) startScienceBuild(p *project, request scienceBuildRequest) {
	pkg, task := request.pkg, request.task
	if state := p.build.rPackage; state != nil && state.pkg == pkg {
		state.session = scienceBuildSession{}
	}
	label := pkg.name + " · " + request.taskTitle(a.language())
	file, root := request.file, request.root
	op := a.beginBuildOperation(p, "build", label, "", func(a *App, p *project) {
		// Rerun the original target, even after the editor changes.
		if p.root == root {
			a.requestScienceBuildTarget(p, pkg, task, file, nil)
		}
	})
	op.scienceBuild = true
	a.showBuildConsole(p)
	logs := a.logSink
	lang := a.language()
	request.language = lang
	a.background(p, buildRequestTimeout, func(ctx context.Context) func(*App) {
		prepare, release := op.bind(ctx)
		defer release()
		cache, err := os.UserCacheDir()
		if err != nil {
			return func(a *App) { a.finishBuildError(p, op, err) }
		}
		request.outputBase = filepath.Join(cache, store.Directory, "R-builds")
		reportedLibrary := false
		out, err := request.run(prepare, func(spec buildprocess.Spec) error {
			if !p.trust.allowed() || op.isStopped() || ctx.Err() != nil {
				return context.Canceled
			}
			if lib := spec.Environment["R_LIBS"]; lib != "" && !reportedLibrary {
				reportedLibrary = true
				a.streamBuildOutput(p, op, i18n.SharedFormat(lang, "desktop.science.build.renvLibrary", map[string]string{"path": lib})+"\n")
			}
			// Only the console renders the argument list. The process receives
			// the original executable and argv, with no shell interpretation.
			var line strings.Builder
			line.WriteString(strconv.Quote(spec.Executable))
			if task == rBuildTest || task == rBuildDocument {
				// The script reports the actual entry point it selected.
				line.WriteString(" --vanilla · " + request.taskTitle(lang))
			} else {
				for _, arg := range spec.Arguments {
					line.WriteString(" " + strconv.Quote(arg))
				}
			}
			a.streamBuildOutput(p, op, line.String()+"\n")
			span := startRunProcessSpan(ctx, logs, spec.Executable)
			process, err := buildprocess.Start(ctx, spec, func(_ buildprocess.Stream, text string) {
				a.streamBuildOutput(p, op, text)
			})
			if err != nil {
				span.finishStartError(ctx, op, err, documentLogError(err))
				return err
			}
			a.post(func(a *App) { a.attachProcess(p, op, process) })
			err = process.Wait()
			span.finishExit(ctx, op, err, documentLogError(err))
			return err
		})
		return func(a *App) {
			if !p.build.owns(op) {
				return
			}
			lang := a.language()
			if state := p.build.rPackage; state != nil && state.pkg == pkg && err != nil && !op.cancelled && op.session != nil {
				state.session.failedRun = op.session.id
			}
			if out != "" {
				if state := p.build.rPackage; state != nil && state.pkg == pkg {
					state.output = out
				}
				a.writeBuildOutputNow(p, op, "\n"+i18n.SharedFormat(lang, "desktop.science.build.outputPath", map[string]string{"path": out})+"\n")
			}
			var exit *exec.ExitError
			switch {
			case op.cancelled || err == nil || errors.As(err, &exit):
				a.finishBuildRun(p, op, err)
				return
			case errors.Is(err, errRBuildChanged):
				p.build.rPackage = nil
				err = errors.New(i18n.Shared(lang, "desktop.science.build.packageChanged"))
			case errors.Is(err, errRBuildTestFile):
				err = errors.New(scienceBuildFileUnavailable(lang, request.file.test))
			case errors.Is(err, errRBuildLauncher):
				err = errors.New(i18n.Shared(lang, "desktop.science.build.launcher"))
			case errors.Is(err, errRBuildArchive):
				err = errors.New(i18n.Shared(lang, "desktop.science.build.missingArchive"))
			case errors.Is(err, errRBuildLibrary):
				err = errors.New(i18n.Shared(lang, "desktop.science.build.unsafeLibrary"))
			case errors.Is(err, errRBuildRenv):
				err = errors.New(i18n.Shared(lang, "desktop.science.build.renvUnavailable"))
			}
			a.finishBuildError(p, op, err)
		}
	})
}
