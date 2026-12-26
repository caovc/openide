package workbench

import (
	"context"
	"time"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/desktop/internal/scienceprefs"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/ui"
)

type scienceRSetup struct {
	cancel   context.CancelFunc
	stopping bool
}

func (r *scienceRSetup) stop() {
	if r != nil && !r.stopping {
		r.stopping = true
		r.cancel()
	}
}

// A confirmation can expire between publication and applying the result
// on the window thread. Keep the restart conditional, but never offer a
// second installation of an already published package.
func (s *scienceState) finishSetup(setup *scienceRSetup, target *datasession.JSONLiteTarget, err error, current func() bool) (bool, bool) {
	if s.setup != setup {
		return false, false
	}
	s.busy, s.setup = false, nil
	valid := current()
	if rec := s.activeRRecord(); err == nil && rec.dependency == target {
		rec.dependency, rec.failure = nil, ""
	}
	return !setup.stopping, valid
}

func (a *App) scienceSetupStrip(c ui.C, p *project) {
	s, lang := &p.science, a.language()
	target := s.activeRRecord().dependency
	if target == nil || s.client != nil || !p.trust.allowed() {
		return
	}
	status := i18n.SharedFormat(lang, "desktop.science.setup.missing", map[string]string{"version": target.Version()})
	label, icon := i18n.Shared(lang, "desktop.science.setup.action"), icons.PackagePlus
	color := a.colors.Warning
	current := s.setup
	disabled := s.busy
	if current != nil {
		status = i18n.Shared(lang, "desktop.science.setup.working")
		color = a.colors.Accent
		label, icon, disabled = i18n.Shared(lang, "desktop.science.setup.cancel"), icons.Square, current.stopping
		if disabled {
			status = i18n.Shared(lang, "desktop.science.setup.stopping")
		}
	}
	ui.Container(c.Part("runtime-setup")).FillWidth().Height(logToolbarHeight).Shrink(0).Children(func() {
		ui.Row(c.Part("dependency")).Fill().PadX(8).Gap(6).Items(ui.Center).Shrink(0).Children(func() {
			ui.Text(c, status).Ellipsis().EllipsisTooltip(true).Grow(1).MinWidth(0).Color(color).FontSize(a.theme.Metrics.FontSizeS)
			button := ui.Button(c.Part("install-jsonlite"), label).Icon(icon).Shrink(0).Disabled(disabled)
			if c.AtLeast(ui.Width(318)) {
				button.Small()
			} else {
				button.IconOnly().Size(shellHideSize, shellHideSize).Tooltip(label)
			}
			if button.Clicked() {
				c.After(func() {
					if a.project != p || s.setup != current || s.activeRRecord().dependency != target {
						return
					}
					if current != nil {
						current.stop()
					} else {
						a.confirmRSetup(p, target)
					}
				})
			}
		})
	})
}

func (a *App) setupMirror() string {
	// Bootstrap uses only the primary CRAN mirror, never project settings
	// or extra repositories that have not been presented for this operation.
	repos, err := (scienceprefs.Preferences{CRANMirror: a.settings.Science.CRANMirror}).Repositories()
	if err != nil {
		return ""
	}
	if len(repos) == 0 {
		return scienceprefs.DefaultCRAN
	}
	return repos[0]
}

func (a *App) confirmRSetup(p *project, target *datasession.JSONLiteTarget) {
	if target == nil || p == nil || p != a.project || len(a.prompts.queue) != 0 {
		return
	}
	s, lang := &p.science, a.language()
	generation, revision := s.rGeneration, p.trust.revision
	mirror := a.setupMirror()
	if mirror == "" {
		a.notifyError(i18n.Shared(lang, "desktop.science.install.invalidSource"))
		return
	}
	current := func(a *App) bool {
		if a.project != p || p.standalone || p.remote != nil || a.closingProject || !p.trust.allowed() || p.trust.revision != revision ||
			s.active() != &integrations.R || s.rGeneration != generation || s.activeRRecord().dependency != target || s.busy || s.client != nil || s.rSessionDialogOpen() {
			return false
		}
		launcher := s.activeRRecord().launcher
		if s.activeRRecord().id == "" {
			launcher = a.scienceLauncher(&integrations.R)
		}
		return launcher == target.Launcher() && a.setupMirror() == mirror
	}
	changed := func(a *App) { a.notify(i18n.Shared(a.language(), "desktop.science.setup.changed")) }
	if !current(a) {
		changed(a)
		return
	}
	label := i18n.Shared(lang, "desktop.science.setup.install")
	a.prompts.queue = append(a.prompts.queue, &pluginPrompt{
		title: label,
		text: i18n.SharedFormat(lang, "desktop.science.setup.review", map[string]string{
			"version": target.Version(), "library": target.Library(), "mirror": mirror,
		}),
		// Return and Escape must both be safe on a fresh project.
		actions: []string{label, i18n.Shared(lang, "ui.cancel")},
		onAnswer: func(choice *int) {
			if choice == nil || *choice != 0 || p != a.project {
				return
			}
			if !current(a) {
				changed(a)
				return
			}
			setup := &scienceRSetup{}
			s.busy, s.setup = true, setup
			resolve := a.scienceArkResolver(p)
			setup.cancel = a.background(p, 6*time.Minute, func(ctx context.Context) func(*App) {
				err := target.Install(ctx, mirror, resolve)
				return func(a *App) {
					apply, valid := s.finishSetup(setup, target, err, func() bool { return current(a) })
					if !apply {
						return
					}
					if !valid {
						changed(a)
						return
					}
					if err != nil {
						text := i18n.Shared(a.language(), "desktop.science.setup.failed")
						scienceAppend(&s.console, "! "+text, i18n.Shared(a.language(), "desktop.science.truncated"))
						s.panels.console.view.ScrollToEnd()
						a.notifyError(text)
						return
					}
					// Never replay a failed script, workspace command, or console selection.
					a.sendScience(p, datasession.Request{Op: "start"})
				}
			})
		},
	})
}
