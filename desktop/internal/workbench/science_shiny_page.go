package workbench

import (
	"context"
	"runtime"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/desktop/internal/webpreview"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

// The optional in-window page belongs to the visible execution. Closing
// this page must not interrupt runApp or affect saved widget history.
type scienceShinyPage struct {
	cancel context.CancelFunc
	entry  *previewPage
}

func (live *scienceRExecution) closeShinyPage() {
	if live == nil || live.shiny == nil || live.shiny.page == nil {
		return
	}
	slot := live.shiny.page
	live.shiny.page = nil
	slot.cancel()
	if slot.entry != nil {
		slot.entry.close()
	}
}

// The current WKWebView backend explicitly refuses mandatory SOCKS
// routing. Offer the browser directly instead of an action known to fail.
func (a *App) shinyPreviewOffered() bool {
	return runtime.GOOS != "darwin" && a.previewWeb()
}

func (a *App) shinyAvailable(p *project, run *scienceShiny) bool {
	if p == nil || a.project != p || a.closingProject || p.remote != nil || p.standalone || !p.trust.allowed() ||
		run == nil || run.trust != p.trust.revision || run.ctx == nil || run.ctx.Err() != nil || run.address == "" {
		return false
	}
	s := &p.science
	return s.active() == &integrations.R && s.client != nil && s.live != nil && s.live.shiny == run &&
		s.busy && !s.interrupting && s.interrupt != nil
}

func (a *App) openShinyPage(p *project, run *scienceShiny) {
	if !a.shinyAvailable(p, run) || !a.previewWeb() || run.page != nil {
		return
	}
	ctx, cancel := context.WithCancel(run.ctx)
	slot := &scienceShinyPage{cancel: cancel}
	run.page, run.failed = slot, false
	address, live := run.address, p.science.live
	current := func() bool {
		return run.page == slot && run.address == address && a.shinyAvailable(p, run) && a.previewWeb()
	}
	a.background(p, 0, func(context.Context) func(*App) {
		site, err := webpreview.OpenShinySite(ctx, address)
		return func(a *App) {
			if !current() {
				site.Close()
				if run.page == slot {
					live.closeShinyPage()
				}
				return
			}
			if err != nil {
				a.operationFailed("science_shiny_preview", err)
			} else {
				slot.entry = a.openPreviewPage(webpreview.Config{
					Page: webpreview.ShinyPage, Shiny: site,
					OnProcessFailed: func(failure app.WebProcessFailure) {
						if current() && isWebProcessHostGone(failure) {
							live.closeShinyPage()
							run.failed = true
						}
						a.invalidator.Invalidate()
					},
				}, current)
			}
			if slot.entry == nil {
				site.Close()
				live.closeShinyPage()
				run.failed = true
			}
		}
	})
}

func (a *App) drawShinyPage(c ui.C, p *project, hasWidget bool) bool {
	live := p.science.live
	if live == nil || live.shiny == nil {
		return false
	}
	run, lang := live.shiny, a.language()
	if !a.shinyAvailable(p, run) {
		live.closeShinyPage()
		return false
	}
	if slot := run.page; slot != nil {
		switch {
		case slot.entry == nil:
			ui.Row(c).Fill().Center().Children(func() { ui.Spinner(c) })
			return true
		case slot.entry.closed:
			live.closeShinyPage()
		default:
			a.showSiteBody(c, slot.entry, live.closeShinyPage)
			return true
		}
	}
	if hasWidget && !run.failed {
		return false
	}
	ui.Column(c.Part("shiny-ready")).Fill().Center().PadX(shellContentPad).Gap(8).Children(func() {
		if !a.shinyPreviewOffered() || run.failed {
			ui.Paragraph(c, i18n.Shared(lang, "desktop.science.shiny.external"), 3).FillWidth().TextCenter().Color(a.colors.Subtle)
			if ui.Button(c, i18n.Shared(lang, "desktop.science.shiny.browser")).Icon(icons.ExternalLink).Clicked() {
				c.After(func() {
					if a.shinyAvailable(p, run) {
						a.launchWidgetBrowser(run.address)
					}
				})
			}
		} else {
			ui.Paragraph(c, i18n.Shared(lang, "desktop.science.shiny.running"), 3).FillWidth().TextCenter().Color(a.colors.Subtle)
			if ui.Button(c, i18n.Shared(lang, "desktop.science.shiny.show")).Icon(icons.Monitor).Clicked() {
				c.After(func() { a.openShinyPage(p, run) })
			}
		}
	})
	return true
}
