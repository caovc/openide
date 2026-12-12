package workbench

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
)

func TestScienceProfilePreviewKeepsSession(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("SAS is available on Windows")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(scienceLayoutProject(t))
	h.settleChain()
	a, p := h.app, h.app.project
	s := &p.science
	client := datasession.New(p.ctx, &integrations.R, p.root)
	t.Cleanup(client.Close)
	s.provider, s.client = &integrations.R, client
	s.log, s.console = "privateRlog", "privateRoutput"
	s.panels.prompt.SetText("privateRdraft")
	s.objects = []datasession.Object{{Name: "privateRobject"}}
	a.switchScienceProfile(p, &integrations.SAS)
	h.settleChain()
	for id, icon := range sasStripeIcons {
		if a.scienceToolIcon(id) != icon || a.toolTitle(a.chrome.catalog[catalogIndex[id]]) == catalog[catalogIndex[id]].label(a.text) {
			t.Errorf("preview retained the R title or icon for %q", id)
		}
	}
	back := h.shared("desktop.science.profilePreview.backToR")
	checkPreview := func() {
		t.Helper()
		if !h.showsWrapped(h.shared("desktop.science.profilePreview.windowsOnly")) || h.shows("privateR") {
			t.Fatal("expected the local SAS requirement and no R session content")
		}
		buttons := map[gfx.ID]bool{}
		for _, hit := range h.driver.Snapshot().Hits {
			if !hit.IsLabel && hit.Label == back && !hit.ID.IsZero() {
				buttons[hit.ID] = true
			}
		}
		if len(buttons) != 1 {
			t.Fatalf("found %d return actions", len(buttons))
		}
		for _, key := range []string{"desktop.science.start", "desktop.science.stop", "desktop.science.restart"} {
			if _, ok := h.findPageHit(h.shared(key)); ok {
				t.Fatalf("session control %q exposed in the preview", key)
			}
		}
	}
	checkPreview() // Default SAS layout shows Log.
	a.reduceChrome(core.MoveChrome(itemScience, core.ZoneBottomRight, ""))
	a.selectScienceTool(p, itemScience)
	h.settleChain()
	if !a.chrome.isOpen(catalogIndex[itemScienceLog]) || !a.chrome.isOpen(catalogIndex[itemScience]) {
		t.Fatal("expected detached Log and Console")
	}
	checkPreview()
	h.clickNamed(back)
	if p.scienceProfile() != &integrations.R || s.active() != &integrations.R || s.client != client ||
		s.panels.prompt.Text() != "privateRdraft" || s.console != "privateRoutput" || s.busy || len(a.prompts.queue) != 0 {
		t.Fatal("returning from the SAS preview changed the running session")
	}
}

func TestScienceProfilePreviewRechecksLayout(t *testing.T) {
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	// This client has no process. Changing layouts and answering an obsolete
	// stop confirmation must leave it untouched on every platform.
	client := datasession.New(p.ctx, &integrations.SAS, p.root)
	t.Cleanup(client.Close)
	p.science.provider, p.science.client = &integrations.SAS, client
	a.switchScienceProfile(p, &integrations.R)
	h.settleChain()
	h.clickNamed("Switch to R")
	if len(a.prompts.queue) != 1 || p.science.client != client {
		t.Fatal("expected a stop confirmation before replacing SAS")
	}
	late := a.scienceProfilePreviewAction(p, &integrations.R)
	a.switchScienceProfile(p, &integrations.SAS)
	yes := 1
	a.answerPrompt(&yes)
	late()
	if p.scienceProfile() != &integrations.SAS || p.science.active() != &integrations.SAS ||
		p.science.client != client || p.science.busy || len(a.prompts.queue) != 0 {
		t.Fatal("an obsolete click or stop confirmation replaced the session")
	}
}

func TestScienceProfilePreviewStartRequiresTrust(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	// A missing explicit launcher exercises the actual startup path without
	// running any executable or relying on an R installation.
	missing := filepath.Join(t.TempDir(), "absent-Rscript")
	prefs := a.settings.Science
	prefs.Rscript = missing
	a.setSciencePreferences(a.settings.Science, prefs)
	h.settleChain()
	p.science.provider = &integrations.SAS
	p.trust.codeAllowed.Store(false)
	a.switchScienceProfile(p, &integrations.R)
	h.settleChain()
	start := h.shared("desktop.science.start")
	h.clickNamed(start)
	if !p.trust.asking || len(a.prompts.queue) != 1 || p.science.active() != &integrations.SAS {
		t.Fatal("the preview must ask for trust before changing the session")
	}
	a.answerPrompt(nil)
	if p.science.client != nil || p.science.busy || p.science.active() != &integrations.SAS {
		t.Fatal("declining trust changed the interpreter")
	}
	p.trust.codeAllowed.Store(true)
	a.invalidator.Invalidate()
	h.settleChain()
	if a.scienceLauncher(&integrations.R) != missing {
		t.Fatal("the layout switch lost the configured R launcher")
	}
	h.clickNamed(start)
	h.await("R startup reply", func() bool { return !p.science.busy })
	if p.science.active() != &integrations.R || p.science.client != nil || p.science.launcher != missing || !strings.Contains(p.science.console, missing) {
		t.Fatalf("expected the configured R startup failure, got %s, launcher %q, console %q", p.science.active().Name, p.science.launcher, p.science.console)
	}
}
