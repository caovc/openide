package workbench

import (
	"strconv"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/vivaui/viva/gfx"
)

// Window buttons have a higher hit layer than page menus. Check the full
// row, not just a corner that might happen to accept a click on one OS.
func TestDebugRConsolePopupBounds(t *testing.T) {
	for _, language := range []string{"en-US", "zh-Hans"} {
		t.Run(language, func(t *testing.T) {
			h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{language})
			h.open(t.TempDir())
			a, p := h.app, h.app.project
			d, s := &p.debug, &p.science
			a.ensureScienceLayout(p)
			doc := openDebugRLocalScript(t, h, "score.R", "localA\n")
			session := pausedConsoleDebugger(t, h)
			debugLocalFixture(d)
			thread := int64(7)
			d.pausedThread, d.selectedThread = &thread, thread
			s.client = datasession.NewWithArk(p.ctx, p.root, "", nil)
			t.Cleanup(func() { s.client.Close(); s.client, s.debugging, s.busy, s.rSessions = nil, nil, false, nil })
			s.busy, s.debugging = true, session
			session.console = &scienceDebugConsole{client: s.client, generation: s.rGeneration, trust: p.trust.revision}
			for i := 0; i < rSessionLimit; i++ {
				id := strconv.Itoa(i + 1)
				rec := rSessionRecord{id: id, name: "R " + id, version: "4.6.2", launcher: "/opt/R/4.6.2/bin/Rscript"}
				if i > 0 {
					rec.away = &rSessionAway{}
				}
				s.rSessions = append(s.rSessions, rec)
			}
			doc.view.SetSelection(0, 6)
			dockNarrowScienceConsole(t, h)
			for _, size := range [][2]int{{minWindowWidth, minWindowHeight}, {1280, 720}, {1440, 900}, {1680, 1050}} {
				if err := h.driver.Resize(size[0], size[1]); err != nil {
					t.Fatal(err)
				}
				h.settleChain()
				h.click(center(scienceConsoleHeaderHits(t, h)[h.shared("desktop.science.panelOptions")].Bounds))
				check := func(label string) gfx.Rect {
					t.Helper()
					row := h.popupHit(label)
					if row.Y < titleBarHeight || row.X < 0 || row.Bottom() > float32(size[1]) || row.Right() > float32(size[0]) {
						t.Fatalf("%v: %q is clipped or under the window controls: %+v", size, label, row)
					}
					return row
				}
				for _, button := range a.scienceSessionButtons(p) {
					check(button.label)
				}
				check(h.shared("desktop.science.install"))
				h.click(center(check(h.shared("desktop.science.session.menu"))))
				for _, rec := range s.rSessions {
					title, _, _ := rec.menuText(a.language(), s)
					check(title)
				}
				h.key(gfx.KeyEscape)
				if p.scienceLayout.menu == itemScience {
					h.key(gfx.KeyEscape)
				}
				h.settleChain()
			}
		})
	}
}
