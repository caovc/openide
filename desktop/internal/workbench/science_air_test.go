package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func scienceAirEditor(t *testing.T, source string) (*harness, *document) {
	t.Helper()
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	h.app.settings.DisableAutoSave = true
	d := openAgentContextFile(t, h, "分析 脚本.R", source)
	h.app.focusDocument(d.id)
	h.settleChain()
	awaitDocumentState(t, h, func() bool { return d.view.Owns(h.driver.Snapshot().Focused) })
	return h, d
}

func TestScienceAirScope(t *testing.T) {
	h, d := scienceAirEditor(t, "x=1\n")
	a, p := h.app, h.app.project
	if a.startAirFormatting(p, d, true) {
		t.Fatal("unconfigured formatter intercepted a language service operation")
	}
	a.settings.Science.AirExecutable = filepath.Join(p.root, "no-such-air")
	for _, name := range []string{"test.sas", "analysis.py", "report.Rmd", "slides.qmd"} {
		other := openAgentContextFile(t, h, name, "x=2")
		if a.startAirFormatting(p, other, true) {
			t.Fatalf("formatter intercepted %s", name)
		}
	}
	a.focusDocument(d.id)
	h.settleChain()
	p.trust.codeAllowed.Store(false)
	a.startPluginFormattingAtSelection(p, d)
	if !p.trust.asking || d.rFormat != nil || documentText(d) != "x=1\n" {
		t.Fatal("formatting should wait for project trust")
	}
}

func TestScienceAirCancellation(t *testing.T) {
	h, d := scienceAirEditor(t, "x=1\n")
	a, p := h.app, h.app.project
	a.settings.Science.AirExecutable = filepath.Join(p.root, "no-such-air")
	a.startPluginFormatting(p, d)
	if d.rFormat == nil {
		t.Fatal("local formatter not dispatched")
	}
	next := a.settings.Science
	next.AirExecutable = filepath.Join(p.root, "a-different-air")
	a.applySciencePreferences(next)
	if d.rFormat != nil {
		t.Fatal("changing Air left an old request active")
	}
	a.startPluginFormatting(p, d)
	if d.rFormat == nil {
		t.Fatal("replacement request not dispatched")
	}
	d.view.SetSelection(0, 1)
	h.typeText("new")
	h.settleChain()
	if d.rFormat != nil || documentText(d) != "new=1\n" {
		t.Fatal("stale result replaced newer input")
	}
}

func TestScienceAirShortcut(t *testing.T) {
	exe := os.Getenv("OPENIDE_TEST_AIR")
	if exe == "" {
		t.Skip("set OPENIDE_TEST_AIR to Posit Air")
	}
	const disk = "x= 2\n"
	const tail = "甲=  c(1,2)"
	const formatted = "甲 <- c(1, 2)"
	h, d := scienceAirEditor(t, disk)
	a, p := h.app, h.app.project
	a.settings.Science.AirExecutable = exe
	d.view.SetSelection(len(disk), len(disk))
	h.typeText(tail)
	if got := documentText(d); got != disk+tail {
		t.Fatalf("editor draft = %q", got)
	}
	format := func() {
		t.Helper()
		scienceConsoleChord(t, h, ui.Primary|gfx.ModifierAlt, 'l')
		h.settleUntil("Air formatted the script", func() bool { return d.rFormat == nil })
	}
	d.view.SetSelection(len(disk+tail), len(disk))
	format()
	if got := documentText(d); got != disk+formatted {
		t.Fatalf("reformat selection = %q", got)
	}
	if anchor, caret := d.view.SelectionOffsets(); anchor != len(disk+formatted) || caret != len(disk) {
		t.Fatalf("reversed selection = %d, %d", anchor, caret)
	}
	scienceConsoleChord(t, h, ui.Primary, 'z')
	if documentText(d) != disk+tail {
		t.Fatal("selection did not undo as one edit")
	}
	d.view.SetSelection(1, 1)
	format()
	if got := documentText(d); got != "x <- 2\n"+formatted+"\n" {
		t.Fatalf("whole file = %q", got)
	}
	if body, err := os.ReadFile(d.path); err != nil || string(body) != disk {
		t.Fatalf("unexpected write to script %q %v", body, err)
	}
	scienceConsoleChord(t, h, ui.Primary, 'z')
	if documentText(d) != disk+tail {
		t.Fatal("whole file did not undo as one edit")
	}
	a.startPluginFormatting(p, d)
	if d.rFormat == nil {
		t.Fatal("no request to invalidate")
	}
	d.view.SetSelection(0, 0)
	h.settleUntil("Air completed after caret moved", func() bool { return d.rFormat == nil })
	if documentText(d) != disk+tail {
		t.Fatal("formatter moved the caret after the selection changed")
	}
}
