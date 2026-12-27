package workbench

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/gfx"
)

func TestDebugRConsoleLocation(t *testing.T) {
	for _, language := range []string{"en-US", "zh-Hans"} {
		t.Run(language, func(t *testing.T) {
			h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{language})
			if err := h.driver.Resize(1600, 920); err != nil {
				t.Fatal(err)
			}
			h.open(t.TempDir())
			a, p := h.app, h.app.project
			a.ensureScienceLayout(p)
			a.selectScienceTool(p, itemScience)
			session := pausedConsoleDebugger(t, h)
			s, d := &p.science, &p.debug
			s.client = datasession.NewWithArk(p.ctx, p.root, "", nil)
			t.Cleanup(func() { s.client.Close(); s.client, s.debugging, s.busy = nil, nil, false })
			s.busy, s.debugging = true, session
			session.console = &scienceDebugConsole{client: s.client, generation: s.rGeneration, trust: p.trust.revision}
			d.frames[0].SourcePath, d.frames[0].Line = filepath.Join(p.root, "src", "fit.R"), 11
			d.frames[1].SourcePath, d.frames[1].Line = filepath.Join(p.root, "test", "fit.R"), 22
			d.frameFiles = debugRFrameFiles(p.root, d.frames)
			d.frameShort = debugShortSourcePaths(d.frameFiles)
			h.redraw()
			h.settleChain()
			caller := i18n.SharedFormat(a.language(), "desktop.science.debug.session.frameButton", map[string]string{"number": "2"})
			if !h.shows(caller+" · test/fit.R:22") || !strings.Contains(a.pausedRDebuggerButton(p).hint, "test/fit.R:22") {
				t.Fatal("missing the caller's disambiguated file or line")
			}
			d.vars.frame = 0
			d.vars.selection++
			h.redraw()
			if !h.shows(a.text.Debug.Paused+" · src/fit.R:11") || h.shows("test/fit.R:22") {
				t.Fatal("switching back did not reveal the stop")
			}
			dockNarrowScienceConsole(t, h)
			state, _ := a.scienceSessionStatus(p)
			hit := func() gfx.Hit { return scienceConsoleHeaderHits(t, h)[state] }
			if hit().Role != gfx.RoleStatus || !strings.Contains(hit().Hint, "src/fit.R:11") {
				t.Fatalf("missing narrow status: %+v", hit())
			}
			menu := h.shared("desktop.science.panelOptions")
			before := scienceConsoleHeaderHits(t, h)[menu].Bounds
			session.bindings.scripts = map[string]debugScriptVersion{d.frames[0].SourcePath: {edited: true}}
			h.redraw()
			warning := h.shared("desktop.debug.breakpoint.changed")
			picker := i18n.SharedFormat(a.language(), "desktop.science.debug.session.selectFrame", map[string]string{"number": "1"})
			for _, hint := range []string{hit().Hint, h.pageHit(picker).Hint, a.pausedRDebuggerButton(p).hint} {
				if !strings.Contains(hint, warning) || strings.Contains(hint, "fit.R:11") {
					t.Fatalf("stale location: %s", hint)
				}
			}
			if before != scienceConsoleHeaderHits(t, h)[menu].Bounds {
				t.Fatal("a longer source warning displaced the menu")
			}
			d.state = "running"
			h.redraw()
			if strings.Contains(hit().Hint, warning) || strings.Contains(hit().Hint, "fit.R:") {
				t.Fatal("resuming kept a stale location")
			}
		})
	}
}
