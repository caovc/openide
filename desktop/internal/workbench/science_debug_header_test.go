package workbench

import (
	"runtime"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
)

// Several panes have an options button. Check each action against the
// console's own header so neither a stripe nor an editor button can match.
func scienceConsoleHeaderHits(t *testing.T, h *harness) map[string]gfx.Hit {
	t.Helper()
	title := h.app.toolTitle(catalog[catalogIndex[itemScience]])
	hits := h.driver.Snapshot().Hits
	var header gfx.Rect
	for _, hit := range hits {
		if hit.Label == h.shared("desktop.panel.header") && hit.Value == title {
			header = hit.Bounds
			break
		}
	}
	if header.Width == 0 {
		t.Fatalf("no header for %q", title)
	}
	out := make(map[string]gfx.Hit)
	for _, hit := range hits {
		pt := center(hit.Bounds)
		if hit.IsLabel || hit.ID.IsZero() || pt.X < header.X || pt.X >= header.Right() || pt.Y < header.Y || pt.Y >= header.Bottom() {
			continue
		}
		out[hit.Label] = hit
	}
	return out
}

func scienceConsoleActions(t *testing.T, h *harness, keys ...string) {
	t.Helper()
	hits := scienceConsoleHeaderHits(t, h)
	var end float32
	for _, key := range keys {
		hit, ok := hits[h.shared("desktop.science."+key)]
		if !ok || hit.Disabled || hit.Bounds.Width != shellHideSize || hit.Bounds.X < end {
			t.Fatalf("missing, clipped or overlapping console control %s at %+v", key, hit.Bounds)
		}
		end = hit.Bounds.Right()
	}
}

func scienceCompactConsolePicker(t *testing.T, h *harness, hits map[string]gfx.Hit) gfx.Rect {
	t.Helper()
	title := h.app.toolTitle(catalog[catalogIndex[itemScience]])
	var picker, status gfx.Rect
	for _, hit := range hits {
		if hit.Role == gfx.RoleCombobox && hit.Value == title {
			picker = hit.Bounds
		}
		if hit.Role == gfx.RoleStatus && hit.Label != "" {
			status = hit.Bounds
		}
	}
	menu := hits[h.shared("desktop.science.panelOptions")].Bounds
	if picker.Width < 56 || status.Width < 13 || picker.Right() > status.X || status.Right() > menu.X {
		t.Fatalf("unusable console picker %+v, status %+v or menu %+v", picker, status, menu)
	}
	return picker
}

// Moving a pane directly does not wake the test window. Post the change
// so the narrow header is laid out even when the project is otherwise idle.
func dockNarrowScienceConsole(t *testing.T, h *harness) {
	t.Helper()
	h.app.post(func(a *App) {
		a.layout.right = shellPanelMin
		a.reduceChrome(core.MoveChrome(itemScience, core.ZoneRightBottom, ""))
		a.selectScienceTool(a.project, itemScience)
	})
	h.settleChain()
	if h.app.chrome.zoneOf(catalogIndex[itemScience]) != zoneRightBottom || h.app.layout.right != shellPanelMin {
		t.Fatal("the console did not move to the minimum-width right dock")
	}
}

func TestScienceDebugConsoleButtonsAndNarrowMenu(t *testing.T) {
	for _, tc := range []struct {
		provider   *integrations.Provider
		file, code string
	}{{&integrations.R, "fit.R", "round(3.5)\n"}, {&integrations.SAS, "fit.sas", "proc print; run;\n"}} {
		t.Run(tc.provider.Name, func(t *testing.T) {
			h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
			h.open(t.TempDir())
			a, p := h.app, h.app.project
			if err := h.driver.Resize(1440, 900); err != nil {
				t.Fatal(err)
			}
			a.switchScienceProfile(p, tc.provider)
			if p.science.active() != tc.provider {
				a.changeScience(p, tc.provider, nil)
			}
			a.selectScienceTool(p, itemScience)
			h.settleChain()
			scienceConsoleActions(t, h, "start", "panelOptions")
			empty := scienceConsoleHeaderHits(t, h)
			for _, key := range []string{"runFile", "debug"} {
				if _, ok := empty[h.shared("desktop.science."+key)]; ok {
					t.Fatal("an empty editor offered a file action")
				}
			}
			openAgentContextFile(t, h, tc.file, tc.code)
			a.selectScienceTool(p, itemScience)
			h.settleChain()
			action := "start"
			if tc.provider == &integrations.R {
				scienceConsoleActions(t, h, "runFile", "debug", "start", "panelOptions")
				action = "debug"
			} else {
				// The SAS console has a preview layout on every platform.
				// Only Windows registers its source runner.
				hits := scienceConsoleHeaderHits(t, h)
				if runtime.GOOS == "windows" {
					scienceConsoleActions(t, h, "runFile", "start", "panelOptions")
					action = "runFile"
				} else {
					scienceConsoleActions(t, h, "start", "panelOptions")
					if _, ok := hits[h.shared("desktop.science.runFile")]; ok {
						t.Fatal("the SAS preview offered an unavailable file action")
					}
				}
				if _, ok := hits[h.shared("desktop.science.debug")]; ok {
					t.Fatal("the SAS header offered the R debugger")
				}
			}
			a.applyProjectTrust(p, false)
			h.redraw()
			label := h.shared("desktop.science." + action)
			refuse := func() {
				t.Helper()
				h.settleChain()
				if !p.trust.asking || p.science.client != nil || p.debug.activeSession() != nil {
					t.Fatal("the console action must ask for trust before starting")
				}
				h.clickShared("desktop.trust.stayInSafeMode")
				h.settleChain()
				if p.trust.asking || p.science.client != nil || p.debug.activeSession() != nil {
					t.Fatal("declining trust started a session")
				}
			}
			h.click(center(scienceConsoleHeaderHits(t, h)[label].Bounds))
			refuse()
			dockNarrowScienceConsole(t, h)
			narrow := scienceConsoleHeaderHits(t, h)
			if _, ok := narrow[label]; ok {
				t.Fatal("the action should move into the narrow console menu")
			}
			scienceConsoleActions(t, h, "panelOptions")
			scienceCompactConsolePicker(t, h, narrow)
			h.click(center(narrow[h.shared("desktop.science.panelOptions")].Bounds))
			h.popupClick(label)
			refuse()
			if tc.provider == &integrations.R {
				h.click(center(scienceCompactConsolePicker(t, h, scienceConsoleHeaderHits(t, h))))
				h.settleChain()
				for _, hit := range h.driver.Snapshot().Hits {
					if hit.Role == gfx.RoleOption && hit.Label == a.text.Tools.ScienceHelp {
						h.click(center(hit.Bounds))
						h.settleChain()
						break
					}
				}
				if !a.chrome.isOpen(catalogIndex[itemScienceHelp]) || p.science.client != nil {
					t.Fatal("the compact console picker did not open Help independently of R")
				}
			}
		})
	}
}
