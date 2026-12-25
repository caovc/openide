package workbench

import (
	"context"
	"errors"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/webpreview"
	"github.com/caovc/openide/integrations"
)

func TestScienceShinyPageLifecycle(t *testing.T) {
	for _, action := range []string{"close viewer", "finished", "switch away", "trust revoked", "close project", "cancel opening", "no proxy"} {
		t.Run(action, func(t *testing.T) {
			h := newHarness(t, &testKernel{Client: core.NewClient()})
			pages := fakePreviews(h)
			h.open(t.TempDir())
			a, p := h.app, h.app.project
			s := &p.science
			defer a.closeScience(p)
			p.trust.codeAllowed.Store(true)
			s.provider = &integrations.R
			s.client = datasession.NewWithArk(p.ctx, p.root, "", nil)
			s.busy = true
			s.interrupt = &datasession.Interrupt{}
			run := &scienceShiny{path: "app.R", address: "http://127.0.0.1:5678/", trust: p.trust.revision}
			run.ctx, run.end = context.WithCancel(p.ctx)
			defer run.end()
			live := &scienceRExecution{shiny: run}
			s.live = live
			if action == "no proxy" {
				a.previews.open = func(webpreview.Config) (previewView, error) { return nil, errors.New("no proxy support") }
			}
			a.openShinyPage(p, run)
			if run.page == nil {
				t.Fatal("trusted running app could not start a preview")
			}
			if action == "cancel opening" {
				live.closeShinyPage()
			}
			h.settleChain()
			if action == "cancel opening" || action == "no proxy" {
				if run.page != nil || len(*pages) != 0 || a.previews.failed || a.previews.siteFailed ||
					run.failed != (action == "no proxy") || !a.shinyAvailable(p, run) {
					t.Fatal("a missing or cancelled preview affected browser access or another preview")
				}
				return
			}
			if len(*pages) != 1 {
				t.Fatal("missing Shiny page")
			}
			page := (*pages)[0]
			if page.closed || page.config.Page != webpreview.ShinyPage || page.config.Shiny == nil ||
				page.config.Address != "" || page.config.Request != nil || page.config.Follow != nil || page.config.OnMessage != nil {
				t.Fatal("the live page was not isolated")
			}
			switch action {
			case "close viewer":
				live.closeShinyPage()
				if !a.shinyAvailable(p, run) {
					t.Fatal("closing the viewer stopped the app")
				}
			case "finished":
				run.end()
				if a.shinyAvailable(p, run) {
					t.Fatal("worker finished before the UI received its result")
				}
				live.finish("", false)
				if a.shinyAvailable(p, run) {
					t.Fatal("finished app could still be opened")
				}
			case "switch away":
				s.rSessions = []rSessionRecord{{id: "first", name: "First"}}
				a.parkActiveRSession(p)
				s.clearShownRSession()
				a.openShinyPage(p, run)
			case "trust revoked":
				a.applyProjectTrust(p, false)
				a.openShinyPage(p, run)
			case "close project":
				a.closeScience(p)
				a.openShinyPage(p, run)
			}
			if run.page != nil || !page.closed || len(*pages) != 1 {
				t.Fatal("stale app retained a preview")
			}
		})
	}
}
