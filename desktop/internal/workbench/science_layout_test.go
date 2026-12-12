package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/1lck/Lithe-IDEA/desktop/internal/core"
	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
)

func TestScienceLayout(t *testing.T) {
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "study.Rproj"), []byte("Version: 1.0\n"), 0600); err != nil {
		t.Fatal(err)
	}
	h.open(root)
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
	a.reduceChrome(core.MoveChrome(itemScienceLog, core.ZoneBottomRight, ""))
	a.selectScienceTool(p, itemScienceLog)
	h.settleChain()
	if !a.chrome.isOpen(catalogIndex[itemScienceLog]) || !a.chrome.isOpen(catalogIndex[itemScience]) {
		t.Fatal("could not detach the log from console")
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
