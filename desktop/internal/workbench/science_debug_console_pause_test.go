package workbench

import (
	"context"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/shortcuts"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
)

func TestDebugRConsolePause(t *testing.T) {
	for _, width := range []string{"wide", "narrow"} {
		t.Run(width, func(t *testing.T) {
			h, p, session, k := runningPauseFixture(t)
			a, s := h.app, &p.science
			if err := h.driver.Resize(1440, 900); err != nil {
				t.Fatal(err)
			}
			session.adapterID = integrations.R.DebugAdapterID
			a.ensureScienceLayout(p)
			a.selectScienceTool(p, itemScience)
			s.client = datasession.NewWithArk(p.ctx, p.root, "", nil)
			t.Cleanup(func() { session.pause.clear(); s.client.Close(); s.client, s.debugging, s.busy = nil, nil, false })
			s.busy, s.debugging = true, session
			session.console = &scienceDebugConsole{client: s.client, generation: s.rGeneration, trust: p.trust.revision}
			s.panels.prompt.SetText("keep <- TRUE")
			if width == "narrow" {
				dockNarrowScienceConsole(t, h)
			}
			h.redraw()
			h.settleChain()
			first := a.scienceSessionButtons(p)
			if len(first) != 2 || first[0].part != shortcuts.Pause || first[0].disabled || first[1].part != "stop-debug" {
				t.Fatalf("missing Pause and Stop in running session: %+v", first)
			}
			button := func() gfx.Point {
				t.Helper()
				hits := scienceConsoleHeaderHits(t, h)
				if width == "narrow" {
					h.click(center(hits[h.shared("desktop.science.panelOptions")].Bounds))
					return center(h.popupHit(a.text.Debug.Pause))
				}
				hit, ok := hits[a.text.Debug.Pause]
				if !ok || hit.Disabled || hit.Hint == "" {
					t.Fatal("missing active pause control")
				}
				return center(hit.Bounds)
			}
			h.click(button())
			h.settle()
			status, _ := a.scienceSessionStatus(p)
			actions := a.scienceSessionButtons(p)
			if len(k.ids) != 1 || session.pause.id == "" || !actions[0].disabled || actions[1].disabled || !strings.Contains(status, h.shared("desktop.debug.pause.pending")) || p.debug.state != "running" {
				t.Fatal("pause must remain pending with Stop available")
			}
			session.pause.fail(a, session.pause.id, context.DeadlineExceeded)
			h.redraw()
			first[0].run()
			actions = a.scienceSessionButtons(p)
			if len(k.ids) != 1 || session.pause.id != "" || actions[0].disabled || actions[1].disabled || !strings.Contains(actions[0].hint, h.shared("desktop.debug.pause.timeout")) {
				t.Fatal("missed timeout or repeated a stale request")
			}
			h.click(button())
			h.settle()
			if len(k.ids) != 2 || session.pause.id != k.ids[1] || s.panels.prompt.Text() != "keep <- TRUE" || s.debugging != session {
				t.Fatal("retry changed the shared console or failed to pause")
			}
			session.pause.clear()
			stale := a.scienceSessionButtons(p)[0]
			s.rGeneration++
			stale.run()
			if session.pause.id != "" || !a.scienceSessionButtons(p)[0].disabled {
				t.Fatal("a replacement console could target the previous debugger")
			}
		})
	}
}
