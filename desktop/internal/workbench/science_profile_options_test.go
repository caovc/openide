package workbench

import (
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
)

func (h *harness) sciencePanelCheck(id string) gfx.Hit {
	h.t.Helper()
	index := catalogIndex[id]
	title := h.app.toolTitle(h.app.chrome.catalog[index])
	for _, hit := range h.driver.Snapshot().Hits {
		if hit.Role == gfx.RoleCheckbox && hit.Label == title && !hit.IsLabel {
			if hit.Checked == h.app.chrome.isHidden(index) {
				h.t.Fatalf("panel %q checkbox does not reflect its stripe", title)
			}
			return hit
		}
	}
	h.t.Fatalf("no checkbox for panel %q", title)
	return gfx.Hit{}
}

func TestScienceProfileOptions(t *testing.T) {
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(scienceLayoutProject(t))
	h.settleChain()
	a, p := h.app, h.app.project
	p.science.panels.prompt.SetText("draft")
	click := func(key string) {
		t.Helper()
		h.sendNamed(h.shared(key))
		h.settleChain()
	}
	toggle := func(id string) {
		t.Helper()
		before := h.sciencePanelCheck(id)
		h.sendClick(center(before.Bounds))
		h.settleChain()
		if h.sciencePanelCheck(id).Checked == before.Checked {
			t.Fatalf("panel %q didn't toggle", id)
		}
	}
	click("desktop.science.profile.options")
	for _, id := range []string{
		itemScience, itemScienceHistory, itemScienceVariables, itemSciencePackages, itemSciencePlots, itemScienceViewer, itemScienceHelp,
		itemProject, itemFind, itemStructure, itemTerminal, itemGit, itemDebug, itemAgents, itemProblems,
	} {
		h.sciencePanelCheck(id)
	}
	for _, hit := range h.driver.Snapshot().Hits {
		if hit.Role == gfx.RoleCheckbox && hit.Label == a.text.Tools.ScienceLog {
			t.Fatal("R layout picker offered a separate log")
		}
	}
	// Multiple changes and restoring a hidden panel must work without reopening.
	toggle(itemSciencePlots)
	toggle(itemFind)
	toggle(itemFind)
	click("desktop.science.profile.done")
	if p.scienceLayout.menu != "" || !a.chrome.isHidden(catalogIndex[itemSciencePlots]) {
		t.Fatal("closing the picker discarded the R change or left the popup open")
	}

	click("desktop.science.profile.layoutSAS")
	click("desktop.science.profile.options")
	if p.scienceProfile() != &integrations.SAS {
		t.Fatal("SAS layout switch failed")
	}
	h.sciencePanelCheck(itemScience)
	h.sciencePanelCheck(itemScienceLog)
	for id, key := range map[string]string{
		itemScienceVariables: "desktop.sasResults.libraries",
		itemSciencePackages:  "desktop.sasResults.tasks",
		itemScienceViewer:    "desktop.sasResults.results",
		itemScienceHelp:      "desktop.sasResults.flow",
	} {
		if got, want := h.sciencePanelCheck(id).Label, h.shared(key); got != want {
			t.Fatalf("SAS panel %q got title %q, want %q", id, got, want)
		}
	}
	for _, hit := range h.driver.Snapshot().Hits {
		if hit.Role == gfx.RoleCheckbox && (hit.Label == a.text.Tools.ScienceHistory || hit.Label == a.text.Tools.SciencePlots) {
			t.Fatalf("unexpected SAS checkbox %q", hit.Label)
		}
	}
	toggle(itemScienceViewer)
	click("desktop.science.profile.reset")
	if p.scienceProfile() != &integrations.SAS || a.chrome.isHidden(catalogIndex[itemScienceViewer]) {
		t.Fatal("reset failed to restore the current SAS layout")
	}
	click("desktop.science.profile.layoutR")
	click("desktop.science.profile.options")
	if h.sciencePanelCheck(itemSciencePlots).Checked {
		t.Fatal("resetting SAS erased the R layout")
	}
	toggle(itemSciencePlots)
	h.key(gfx.KeyEscape)
	h.settleChain()
	if p.scienceLayout.menu != "" || p.science.client != nil || p.science.panels.prompt.Text() != "draft" {
		t.Fatal("layout options failed to close or modified the session")
	}
}
