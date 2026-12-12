package workbench

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
)

func scienceLayoutProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "study.Rproj"), []byte("Version: 1.0\n"), 0600); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestScienceLayout(t *testing.T) {
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(scienceLayoutProject(t))
	a, p := h.app, h.app.project
	h.settleChain()
	check := func() {
		t.Helper()
		for zone, id := range map[slot]string{slotLeftTop: itemProject, slotRightTop: itemScienceVariables, slotRightBottom: itemSciencePlots, slotBottomLeft: itemScience} {
			if a.chrome.open[zone] != catalogIndex[id] {
				t.Fatalf("expected %s in slot %d, got %v", id, zone, a.chrome.open)
			}
		}
		if p.science.client != nil {
			t.Fatal("showing the analysis layout started a process")
		}
	}
	check()
	p.science.panels.prompt.SetText("unsent")
	a.reduceChrome(core.MoveChrome(itemScienceHistory, core.ZoneBottomRight, ""))
	a.selectScienceTool(p, itemScienceHistory)
	h.settleChain()
	if !a.chrome.isOpen(catalogIndex[itemScienceHistory]) || !a.chrome.isOpen(catalogIndex[itemScience]) {
		t.Fatal("could not detach history from the console")
	}
	a.restoreScienceLayout(p)
	h.settleChain()
	check()
	if p.science.panels.prompt.Text() != "unsent" {
		t.Fatal("reset layout destroyed the draft")
	}
	a.selectScienceTool(p, itemScienceHelp)
	h.settleChain()
	if !a.chrome.isOpen(catalogIndex[itemScienceHelp]) || !a.chrome.isOpen(catalogIndex[itemScienceVariables]) || !a.chrome.isOpen(catalogIndex[itemScience]) {
		t.Fatal("help replaced a panel in a different group")
	}
}

func TestScienceLayoutDefaultsBelongToProject(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	a := h.app
	root := scienceLayoutProject(t)
	h.open(root)
	h.settleChain()
	var record chromeLayoutRecord
	if found, err := h.store.Load(layoutFile, &record); err != nil || found {
		t.Fatalf("project detection wrote global layout: found=%v err=%v", found, err)
	}
	// An unrelated edit must store only the user's choices. The other panes
	// remain visible through a plugin catalog refresh in this project.
	a.hidePanel(slotLeftTop)
	if found, err := h.store.Load(layoutFile, &record); err != nil || !found || len(record.Open) != 0 || len(record.ClosedScience) != 0 {
		t.Fatalf("global layout after closing Project: open=%v closed=%v err=%v", record.Open, record.ClosedScience, err)
	}
	for _, id := range defaultScienceTools {
		if !a.chrome.isOpen(catalogIndex[id]) || !slices.Contains(a.chrome.restated().Open, id) {
			t.Fatalf("temporary panel %s dropped from the active project", id)
		}
	}
	a.openProjectWithTrust(t.TempDir(), true)
	h.settleChain()
	for _, id := range defaultScienceTools {
		if a.chrome.isOpen(catalogIndex[id]) {
			t.Fatalf("temporary panel %s carried over to an ordinary project", id)
		}
	}
	// A pre-existing ordinary layout still gets the first-use experience.
	a.loadChrome()
	a.openProjectWithTrust(root, true)
	h.settleChain()
	if a.chrome.isOpen(catalogIndex[itemProject]) {
		t.Fatal("detection reopened a manually closed project pane")
	}
	for _, id := range defaultScienceTools {
		if !a.chrome.isOpen(catalogIndex[id]) {
			t.Fatalf("an ordinary layout suppressed the default %s", id)
		}
	}
}

func TestScienceLayoutReopenWithResults(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	root := scienceLayoutProject(t)
	h.open(root)
	h.settleChain()
	a := h.app
	a.openToolWindow(itemScienceViewer)
	a.openProjectWithTrust(t.TempDir(), true)
	h.settleChain()
	a.loadChrome()
	a.openProjectWithTrust(root, true)
	h.settleChain()
	for _, id := range []string{itemScienceViewer, itemScience, itemScienceVariables} {
		if !a.chrome.isOpen(catalogIndex[id]) {
			t.Fatalf("missing %s after reopening with results: %v", id, a.chrome.open)
		}
	}
	if a.chrome.isOpen(catalogIndex[itemSciencePlots]) {
		t.Fatal("plots displaced the saved results pane")
	}
}

func TestScienceLayoutRemembersExplicitClosures(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	root := scienceLayoutProject(t)
	h.open(root)
	h.settleChain()
	a := h.app
	reopen := func() {
		t.Helper()
		a.loadChrome()
		a.openProjectWithTrust(root, true)
		h.settleChain()
	}
	a.activate(catalogIndex[itemSciencePlots])
	reopen()
	if a.chrome.isOpen(catalogIndex[itemSciencePlots]) || !a.chrome.isOpen(catalogIndex[itemScienceVariables]) || !a.chrome.isOpen(catalogIndex[itemScience]) {
		t.Fatalf("closing Plots changed other defaults: %v", a.chrome.open)
	}
	a.hidePanel(slotRightTop)
	a.hidePanel(slotBottomLeft)
	reopen()
	for _, id := range scienceTools {
		if a.chrome.isOpen(catalogIndex[id]) {
			t.Fatalf("reopened manually closed panel %s", id)
		}
	}
	a.restoreScienceLayout(a.project)
	reopen()
	for _, id := range defaultScienceTools {
		if !a.chrome.isOpen(catalogIndex[id]) || a.chrome.isScienceDefault(id) {
			t.Fatalf("explicit restore did not persist %s", id)
		}
	}
}

func TestScienceLayoutMovedDefaultPersists(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(scienceLayoutProject(t))
	h.settleChain()
	a := h.app
	a.reduceChrome(core.MoveChrome(itemScienceVariables, core.ZoneBottomRight, ""))
	a.loadChrome()
	if a.chrome.open[slotBottomRight] != catalogIndex[itemScienceVariables] {
		t.Fatalf("moved panel lost its placement or open state: %v", a.chrome.open)
	}
	if a.chrome.isOpen(catalogIndex[itemSciencePlots]) || a.chrome.isOpen(catalogIndex[itemScience]) {
		t.Fatal("moving one panel also persisted unrelated defaults")
	}
}

func TestScienceLayoutRespectsExistingSlots(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	// The old layout format has no science preference. Ports belongs to
	// remote projects, so its slot looks empty while a local project is open.
	layout := defaultLayout()
	layout.Open = append(layout.Open, itemPorts)
	if err := h.store.Save(layoutFile, layout); err != nil {
		t.Fatal(err)
	}
	h.app.loadChrome()
	h.open(scienceLayoutProject(t))
	h.settleChain()
	c := h.app.chrome
	if !slices.Contains(c.layout.Open, itemPorts) || c.isOpen(catalogIndex[itemScience]) ||
		!c.isOpen(catalogIndex[itemScienceVariables]) || !c.isOpen(catalogIndex[itemSciencePlots]) {
		t.Fatalf("defaults displaced a saved panel or missed an empty slot: %v", c.layout.Open)
	}
}

func TestScienceCancelExit(t *testing.T) {
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	client := datasession.New(p.ctx, &integrations.R, p.root)
	defer client.Close()
	p.science.client = client
	closed := false
	a.requestCloseProject(func() { closed = true })
	awaitStateWithin(t, h, 10*time.Second, "the session exit question", func() bool { return len(a.prompts.queue) == 1 || closed })
	if closed || !strings.Contains(a.prompts.queue[0].text, h.format("desktop.science.exit", map[string]string{"name": integrations.R.Name})) {
		t.Fatal("no session warning")
	}
	cancel := 0
	a.answerPrompt(&cancel)
	h.settleChain()
	if closed || a.project != p || p.science.client != client {
		t.Fatal("cancel discarded the interpreter")
	}
	a.closeScience(p)
	h.settle()
}

func TestScienceLayoutLegacyLogBecomesRConsole(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	a := h.app
	legacy := defaultLayout()
	legacy.Open = []string{itemScienceLog}
	legacy.Hidden = append(legacy.Hidden, itemScienceLog)
	if err := h.store.Save(layoutFile, chromeLayoutRecord{chromeLayoutFields: chromeLayoutFields(legacy)}); err != nil {
		t.Fatal(err)
	}
	a.loadChrome()
	h.open(t.TempDir())
	h.settleChain()
	p := a.project
	log, console := catalogIndex[itemScienceLog], catalogIndex[itemScience]
	checkR := func() {
		t.Helper()
		if a.chrome.present(log) || a.chrome.allowed(log, zoneBottomRight) || a.chrome.isOpen(log) ||
			slices.Contains(a.chrome.hidden, log) || slices.Contains(a.chrome.layout.Open, itemScienceLog) ||
			!a.chrome.isOpen(console) {
			t.Fatalf("retired R log still visible or console missing: open=%v hidden=%v", a.chrome.layout.Open, a.chrome.hidden)
		}
		for _, zone := range a.chrome.items {
			if slices.Contains(zone, log) {
				t.Fatal("R log still on a tool stripe")
			}
		}
		for _, menu := range a.desktopMenus() {
			for _, cmd := range menu.items {
				if cmd.id == toolCommandPrefix+itemScienceLog {
					t.Fatal("R log still in the desktop menu")
				}
			}
		}
	}
	checkR()
	legacy.Hidden = slices.DeleteFunc(legacy.Hidden, func(id string) bool { return id == itemScienceLog })
	record := scienceProfileRecord{Layout: chromeLayoutFields(legacy)}
	if err := h.store.Save(scienceProfileFile("r"), record); err != nil {
		t.Fatal(err)
	}
	a.switchScienceProfile(p, &integrations.R)
	if p.scienceLayout.profile != &integrations.R {
		t.Fatal("did not load the saved R profile")
	}
	checkR()
	a.switchScienceProfile(p, &integrations.SAS)
	if !a.chrome.present(log) || !a.chrome.isOpen(log) || !a.chrome.allowed(log, zoneBottomRight) {
		t.Fatal("SAS lost its independent log")
	}
	a.selectScienceTool(p, itemScience)
	late := desktopMenuCommand(t, a, toolCommandPrefix+itemScienceLog)
	if !late.runnable() {
		t.Fatal("SAS log did not become available after selecting the console")
	}
	a.switchScienceProfile(p, &integrations.R)
	a.runCommand(late, surfaceMenu)
	a.openToolWindow(itemScienceLog)
	a.setScienceProfileTool(p, itemScienceLog, true)
	checkR()
	if p.science.client != nil || p.science.busy {
		t.Fatal("layout migration started a session")
	}
}

func TestScienceLayoutRestoreRConsolePreservesChoices(t *testing.T) {
	for _, tc := range []struct{ open, want []string }{
		{[]string{}, []string{}},
		{[]string{itemTerminal}, []string{itemTerminal}},
		{[]string{itemScienceLog}, []string{itemScience}},
		{[]string{itemScienceLog, itemScience, itemProject}, []string{itemScience, itemProject}},
		{[]string{itemScienceLog, itemTerminal}, []string{itemTerminal, itemScience}},
	} {
		input := core.ChromeLayout{Open: slices.Clone(tc.open)}
		got := restoreRConsole(input)
		if !slices.Equal(got.Open, tc.want) || !slices.Equal(input.Open, tc.open) {
			t.Fatalf("restoring %v produced %v, original now %v", tc.open, got.Open, input.Open)
		}
	}
}
