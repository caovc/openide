package workbench

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

func TestScienceGridInterruptNarrowSplit(t *testing.T) {
	f := scoreAnalysisGrid(i18n.English, true)
	a, g := f.app, &f.tab.grid
	s := &a.project.science
	g.readInterrupt = new(datasession.Interrupt)
	s.busy, s.interrupt = true, g.readInterrupt
	page := ui.NewPage(ui.PageConfig{Theme: &a.theme, View: func(c ui.C) {
		a.scienceGridPage(c, g, true, func(datasession.Request) { t.Fatal("an idle frame requested a read") })
	}})
	d, err := app.NewDriver(ui.Configure(page, app.Config{Width: 160, Height: 460}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	label := i18n.Shared(g.language, "desktop.science.interrupt")
	for _, stale := range []bool{false, true} {
		g.stale, g.auto.enabled = stale, stale
		for _, width := range []int{160, 240, 320, 540} {
			if err := d.Resize(width, 460); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
			analysisPaint(t, d)
			hit := gridScrollHit(t, d, label)
			b := hit.Bounds
			if hit.Disabled || b.Width < 16 || b.X < 0 || b.X+b.Width > float32(width) {
				t.Fatalf("interrupt clipped at width %d, stale %v: %+v", width, stale, b)
			}
		}
	}
}

func TestScienceGridInterruptControl(t *testing.T) {
	for _, mode := range []string{"manual", "automatic"} {
		t.Run(mode, func(t *testing.T) {
			h := newHarness(t, &testKernel{Client: core.NewClient()})
			h.open(t.TempDir())
			a, p := h.app, h.app.project
			s := &p.science
			s.provider = &integrations.R
			s.client = datasession.NewWithArk(p.ctx, p.root, "", func(context.Context) (string, error) {
				return "", context.Canceled
			})
			t.Cleanup(s.client.Close)
			page, req := scoreTable([]int{7, 5}, 2, 2, nil)
			page.Refreshable = true
			if !a.showScienceTable(p, nil, page, req) {
				t.Fatal("could not show table")
			}
			h.redraw()
			tab := s.tables.recent
			g := &tab.grid
			auto := mode == "automatic"
			if auto {
				g.auto.set(true)
				tab.markStale()
				a.armGridRefresh(p, s.client, s.rGeneration)
				if g.auto.pending == nil {
					t.Fatal("automatic read did not arm")
				}
				g.auto.pending.sent = true
				req = g.autoRefreshRequest(g.auto.pending.key)
			}
			s.busy = true
			handle := tab.prepareGridRead(s.client, &req)
			if handle == nil {
				t.Fatal("grid did not prepare a stop action")
			}
			s.interrupt = s.client.PrepareInterrupt(&datasession.Request{Op: "execute"})
			h.redraw()
			label := h.shared("desktop.science.interrupt")
			if h.controlNamed(label) {
				t.Fatal("the grid could interrupt another submission")
			}
			s.interrupt = handle
			h.redraw()
			h.sendClick(center(h.hitLabeled(label)))
			if !s.interrupting || !s.busy || s.interrupt != handle {
				t.Fatal("click did not request an interrupt of the current read")
			}
			s.client.Close()
			a.receiveScienceFor(p, req, datasession.Response{Interrupted: true, Table: new(datasession.Table)}, nil, tab)
			h.settleChain()
			if s.busy || s.interrupting || s.interrupt != nil || tab.page != page || g.readInterrupt != nil ||
				g.auto.pending != nil || g.stale != auto || g.auto.enabled != auto || g.refreshFailed || h.controlNamed(label) {
				t.Fatal("interrupted read changed the table, preference or busy state")
			}
		})
	}
}

func TestScienceGridInterruptRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises a live automatic read and its interrupt")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	s := &p.science
	t.Cleanup(func() { a.closeScience(p) })
	execute := func(code string) {
		a.sendScience(p, datasession.Request{Op: "execute", Code: code})
		h.settleChain()
	}
	execute("scores <- data.frame(id=1:3, value=1:3); original.pid <- Sys.getpid()")
	a.sendScience(p, datasession.Request{Op: "table", Name: "scores", Query: "1"})
	h.settleChain()
	tab := s.tables.recent
	if tab == nil || !gridRefreshable(tab.page) {
		t.Fatalf("initial table unavailable: %s", s.console)
	}
	client, page, g := s.client, tab.page, &tab.grid
	g.auto.set(true)
	a.sendScience(p, datasession.Request{Op: "execute", Code: "scores <- data.frame(id=seq_len(250000L), value=seq_len(250000L)/3)"})
	h.awaitWithin(25*time.Second, "automatic table read", func() bool {
		return s.busy && g.readInterrupt != nil && g.readInterrupt == s.interrupt
	})
	a.interruptScience(p, g.readInterrupt, surfaceButton)
	h.awaitWithin(25*time.Second, "interrupted table read", func() bool { return !s.busy })
	if !g.stale || g.refreshFailed || !g.auto.enabled || g.auto.pending != nil || s.client != client || tab.page != page || s.interrupt != nil {
		t.Fatal("interruption lost the accepted page or the R session")
	}
	g.auto.set(false)
	execute("stopifnot(original.pid == Sys.getpid(), nrow(scores)==250000L); cat(100L+23L)")
	if !strings.Contains(s.console, "123") || s.client != client {
		t.Fatal("the following submission was interrupted")
	}
}
