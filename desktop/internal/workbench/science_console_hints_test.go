package workbench

import (
	"testing"

	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
)

func TestScienceConsoleSessionIndex(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	v := &s.panels
	index := &integrations.ConsoleIndex{
		Packages: []integrations.ConsolePackage{{Name: "models", Attached: true, Exports: []string{"zebra", "zeppelin"}}},
		Members:  []integrations.ConsoleMember{{Name: "cities", Fields: []string{"station id"}}},
	}
	receive := func(next *integrations.ConsoleIndex) {
		h.app.receiveScience(h.app.project, datasession.Request{Op: "objects", Silent: true}, datasession.Response{OK: true, ConsoleIndex: next}, nil)
	}
	receive(index)
	h.typeText("cities$")
	h.popupHit("station id")
	h.key(gfx.KeyTab)
	if got := v.prompt.Text(); got != "cities$`station id`" {
		t.Fatalf("completion should work without a View page: %s", got)
	}
	receive(&integrations.ConsoleIndex{Members: []integrations.ConsoleMember{{Name: "forecast", Arguments: []string{"days"}}}})
	if len(s.consoleIndex.Members) != 1 || s.consoleIndex.Members[0].Name != "forecast" || len(s.consoleIndex.Packages) != 1 {
		t.Fatal("members-only updates must preserve namespace exports")
	}
	h.typeText(" + forecast(da")
	h.popupHit("days =")
	h.key(gfx.KeyTab)
	h.typeText("5) + models::ze")
	h.popupHit("zebra")
	h.key(gfx.KeyDown)
	h.key(gfx.KeyEnter)
	if got := v.prompt.Text(); got != "cities$`station id` + forecast(days = 5) + models::zeppelin" || len(v.history) != 0 || s.client != nil {
		t.Fatalf("wrong argument or qualified completion: %s", got)
	}
	h.typeText(" + ze")
	h.popupHit("zebra")
	receive(&integrations.ConsoleIndex{Packages: []integrations.ConsolePackage{}})
	if v.suggestions.open || len(s.consoleIndex.Packages) != 0 {
		t.Fatal("detaching a package kept a stale menu")
	}
}

func TestScienceConsoleManualTabAndButton(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	v := &s.panels
	s.objects = []datasession.Object{{Name: "zebra"}, {Name: "zeppelin"}}
	h.typeText("z")
	if v.suggestions.open {
		t.Fatal("a one-letter prefix should wait for a manual request")
	}
	h.key(gfx.KeyTab)
	h.popupHit("zebra")
	if !v.suggestions.acceptEnter {
		t.Fatal("manual Tab should activate the selected candidate")
	}
	h.key(gfx.KeyEscape)
	h.clickLabeled(h.shared("desktop.science.console.hintButton"))
	h.settleChain()
	h.popupHit("zeppelin")
	h.key(gfx.KeyEnter)
	if got := v.prompt.Text(); got != "zebra" || s.client != nil {
		t.Fatalf("button did not refocus the prompt and insert: %q", got)
	}
	h.typeText(" + ze")
	h.popupHit("zeppelin")
	if v.suggestions.acceptEnter {
		t.Fatal("automatic suggestions must leave Enter to evaluation")
	}
	// Busy submission dismisses suggestions without executing the draft.
	s.busy = true
	h.key(gfx.KeyEnter)
	s.busy = false
	if got := v.prompt.Text(); got != "zebra + ze" || v.suggestions.open || s.client != nil {
		t.Fatalf("Enter inserted an unsolicited completion: %q", got)
	}
}

func TestScienceConsoleNativeCommands(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	v := &s.panels
	s.objects = []datasession.Object{{Name: "zebra"}}
	h.typeText("  ")
	if h.app.scienceConsoleKey(gfx.KeyEvent{Target: v.fieldID, Key: gfx.KeyTab}).Handled {
		t.Fatal("Tab intercepted indentation")
	}
	input := h.app.scienceConsoleInput(v.fieldID, &app.TextInput{Editor: v.editor})
	if input.OnEvent == nil {
		t.Fatal("no native prompt input handler")
	}
	command := func(event app.TextEvent) {
		t.Helper()
		if _, err := input.OnEvent(event); err != nil {
			t.Fatal(err)
		}
		h.redraw()
	}
	tab := app.TextEvent{Kind: app.TextCommandEvent, Command: app.TextInsertTab}
	enter := app.TextEvent{Kind: app.TextCommandEvent, Command: app.TextInsertNewline}
	command(tab)
	if v.prompt.Text() != "  \t" {
		t.Fatalf("indentation changed: %q", v.prompt.Text())
	}
	command(app.TextEvent{Kind: app.TextInsert, Text: "z"})
	command(tab)
	h.popupHit("zebra")
	command(enter)
	if got := v.prompt.Text(); got != "  \tzebra" || s.client != nil {
		t.Fatalf("native Tab and Return failed: %q", got)
	}
	command(app.TextEvent{Kind: app.TextInsert, Text: " + ze"})
	s.busy = true
	command(enter)
	s.busy = false
	if v.suggestions.open || v.prompt.Text() != "  \tzebra + ze" {
		t.Fatal("native Return should leave the automatically selected suggestion alone")
	}
}
