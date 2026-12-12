package workbench

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/pluginservice"
	"github.com/caovc/openide/integrations"
)

func TestScienceProfileKeepsSessionAndRememberedPanes(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	root := scienceLayoutProject(t)
	h.open(root)
	h.settleChain()
	a, p := h.app, h.app.project
	s := &p.science
	client := datasession.New(p.ctx, &integrations.R, p.root)
	t.Cleanup(client.Close)
	s.provider, s.client = &integrations.R, client
	s.panels.prompt.SetText("draft <- 42")
	s.console = "previous result"
	a.switchScienceProfile(p, &integrations.R)
	a.setScienceProfileTool(p, itemScienceHelp, false)
	a.setScienceProfileTool(p, itemTerminal, false)
	a.reduceChrome(core.MoveChrome(itemScienceLog, core.ZoneBottomRight, ""))
	a.selectScienceTool(p, itemScienceLog)
	a.layout.right = 389
	p.scienceLayout.expanded = itemScienceLog
	a.switchScienceProfile(p, &integrations.SAS)
	if p.scienceLayout.expanded != "" || a.chrome.isHidden(catalogIndex[itemTerminal]) {
		t.Fatal("expanded view or R tool selection leaked to SAS")
	}
	for slot, id := range map[slot]string{slotLeftTop: itemProject, slotLeftBottom: itemScienceVariables, slotRightTop: itemScienceHelp, slotRightBottom: itemScienceViewer, slotBottomLeft: itemScienceLog} {
		if a.chrome.open[slot] != catalogIndex[id] {
			t.Fatalf("SAS slot %d lacks %s in %v", slot, id, a.chrome.open)
		}
	}
	// Tasks shares the Packages ID but must not query the hidden R session.
	a.selectScienceTool(p, itemSciencePackages)
	if s.busy || s.client != client || s.active() != &integrations.R || len(a.prompts.queue) != 0 {
		t.Fatal("choosing SAS tasks sent a request to the R client")
	}
	a.setScienceProfileTool(p, itemScienceViewer, false)
	a.layout.right = 318
	a.switchScienceProfile(p, &integrations.R)
	if a.layout.right != 389 || !a.chrome.isHidden(catalogIndex[itemScienceHelp]) || !a.chrome.isHidden(catalogIndex[itemTerminal]) ||
		a.chrome.isHidden(catalogIndex[itemScienceViewer]) || a.chrome.open[slotBottomRight] != catalogIndex[itemScienceLog] ||
		s.panels.prompt.Text() != "draft <- 42" || s.console != "previous result" || s.client != client {
		t.Fatal("returning to R did not restore the exact panel layout and session")
	}
	a.switchScienceProfile(p, &integrations.SAS)
	if a.layout.right != 318 || !a.chrome.isHidden(catalogIndex[itemScienceViewer]) {
		t.Fatal("SAS changes did not survive switching")
	}
	a.closeScience(p)
	a.openProjectWithTrust(t.TempDir(), true)
	h.settleChain()
	if a.project.scienceLayout.initialized || a.chrome.sasProfile || a.chrome.isHidden(catalogIndex[itemTerminal]) ||
		a.chrome.isOpen(catalogIndex[itemSciencePackages]) || a.layout.right != shellRightDefault {
		t.Fatal("profile escaped into the next ordinary project")
	}
	a.openProjectWithTrust(root, true)
	h.settleChain()
	if a.project.scienceProfile() != &integrations.SAS || !a.chrome.isHidden(catalogIndex[itemScienceViewer]) || a.layout.right != 318 {
		t.Fatal("project did not reopen with its manually chosen SAS layout")
	}
	var global chromeLayoutRecord
	if found, err := h.store.Load(layoutFile, &global); err != nil || found {
		t.Fatal("changing a profile wrote the ordinary workspace layout")
	}
}

func TestScienceProfileEmptyProjectAndDraft(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "study.sas"), []byte("* sample;"), 0600); err != nil {
		t.Fatal(err)
	}
	h.open(root)
	h.settleChain()
	a, p := h.app, h.app.project
	if p.scienceProfile() != &integrations.SAS || p.science.client != nil || a.preferredScienceProfile(p) != nil {
		t.Fatal("a SAS-only directory must preview the layout without a preference or process")
	}
	a.switchScienceProfile(p, &integrations.R)
	p.science.panels.prompt.SetText("draft")
	ran := false
	a.changeScience(p, &integrations.SAS, func() { ran = true })
	if len(a.prompts.queue) != 1 {
		t.Fatal("interpreter change discarded an unsent draft without asking")
	}
	p.science.panels.prompt.SetText("edited")
	yes := 1
	a.answerPrompt(&yes)
	if ran || p.science.panels.prompt.Text() != "edited" {
		t.Fatal("stale switch accepted a different draft")
	}
}

func TestScienceProfileRetainsLiveR(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 requires an installed R")
	}
	h, s := scienceConsoleHarness(t)
	p, a := h.app.project, h.app
	t.Cleanup(func() { a.closeScience(p) })
	a.sendScience(p, datasession.Request{Op: "execute", Code: "x <- 21"})
	h.settleChain()
	client := s.client
	if client == nil {
		t.Fatalf("R startup: %s", s.console)
	}
	s.panels.prompt.SetText("x + 1")
	a.switchScienceProfile(p, &integrations.SAS)
	h.settleChain()
	a.selectScienceTool(p, itemSciencePackages)
	h.settleChain()
	if p.scienceProfile() != &integrations.SAS || s.busy || s.client != client || s.active() != &integrations.R || s.panels.prompt.Text() != "x + 1" {
		t.Fatal("SAS preview changed the live session")
	}
	a.switchScienceProfile(p, &integrations.R)
	h.settleChain()
	a.sendScience(p, datasession.Request{Op: "execute", Code: "print(2 * x)"})
	h.settleChain()
	if p.scienceProfile() != &integrations.R || s.client != client || !strings.Contains(s.console, "[1] 42") || s.panels.prompt.Text() != "x + 1" {
		t.Fatalf("R object or pending text lost after restoring layout: %s", s.console)
	}
}

func TestScienceProfileProtectsPendingInputAndNewPlugins(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	if !p.science.unused() {
		t.Fatal("fresh console is in use")
	}
	p.science.panels.prompt.SetText("unsent <- 1")
	if p.science.unused() {
		t.Fatal("pending R draft would be assigned a different language")
	}
	a.switchScienceProfile(p, &integrations.SAS)
	if p.science.active() != &integrations.R {
		t.Fatal("pending input changed interpreter")
	}
	window := pluginservice.ToolWindow{PluginID: "org.example.notes", ID: "org.example.notes.panel", Title: "Notes"}
	a.setPluginTools([]pluginservice.ToolWindow{window}, nil)
	a.leaveScienceProfile(p)
	if i, ok := a.chrome.index[pluginItemPrefix+window.ID]; !ok || !slices.Contains(a.chrome.items[a.chrome.zoneOf(i)], i) {
		t.Fatal("leaving a layout dropped a newly installed tool")
	}
}
