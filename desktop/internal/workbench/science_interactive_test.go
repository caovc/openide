package workbench

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/vivaui/viva/gfx"
)

func TestScienceInteractiveArk(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") == "" || (os.Getenv("OPENIDE_TEST_ARK_ADAPTER") == "" && os.Getenv("OPENIDE_TEST_R_PLUGIN") == "") {
		t.Skip("set OPENIDE_TEST_R and OPENIDE_TEST_ARK_ADAPTER or OPENIDE_TEST_R_PLUGIN")
	}
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	a.sendScience(p, datasession.Request{Op: "start"})
	awaitStateWithin(t, h, 30*time.Second, "Ark startup", func() bool { return !s.busy })
	exerciseScienceInteractiveArk(t, h, func(string) {})
}

// Drive the actual input field, including focus transfers between successive
// prompts. The command and (in visual tests) the LSP stay live while we type.
func exerciseScienceInteractiveArk(t *testing.T, h *harness, capture func(string)) {
	t.Helper()
	a, p := h.app, h.app.project
	s := &p.science
	client := s.client
	if !s.rStarted || client == nil || client.ArkDirectory() == "" {
		t.Fatalf("no running Ark kernel: %s", s.console)
	}
	const draft = "summary(iris)"
	s.panels.prompt.SetText(draft)
	history := slices.Clone(s.panels.history)
	paint := func() {
		t.Helper()
		a.invalidator.Invalidate()
		if err := h.driver.Pump(); err != nil {
			t.Fatal(err)
		}
	}
	run := func(code string) {
		t.Helper()
		a.sendScience(p, datasession.Request{Op: "execute", Code: code})
		if !s.busy || s.live == nil {
			t.Fatal("the console did not start an interactive execution")
		}
		history = append(history, code)
	}
	waitInput := func(prompt, preview string, password bool) {
		t.Helper()
		awaitStateWithin(t, h, 30*time.Second, "input and live output for "+prompt, func() bool {
			if !s.busy || s.live == nil {
				t.Fatalf("execution ended before %s", prompt)
			}
			in := s.live.input
			return in != nil && strings.TrimSpace(in.request.Prompt) == prompt && strings.Contains(s.displayConsole(), preview)
		})
		paint()
		if in := s.live.input; in.request.Password != password || in.field.Text() != "" {
			t.Fatalf("wrong input mode or stale answer for %s", prompt)
		}
		if preview != "" && strings.Count(s.panels.console.source, preview) != 1 {
			t.Fatalf("expected the live output once before %s", prompt)
		}
	}
	waitDone := func(want string) {
		t.Helper()
		awaitStateWithin(t, h, 30*time.Second, "completed command", func() bool { return !s.busy })
		paint()
		if s.live != nil || s.interrupt != nil || s.interrupting || s.client != client || !s.rStarted {
			t.Fatal("the command left a pending input or lost the running kernel")
		}
		if !strings.Contains(s.console, want) || s.panels.console.source != s.console {
			t.Fatalf("expected %q in the final transcript", want)
		}
		if s.panels.prompt.Text() != draft || !slices.Equal(s.panels.history, history) {
			t.Fatal("answer changed the console draft or command history")
		}
	}

	// Split the strings in the script so the echoed code cannot satisfy the
	// output assertions. Enter on a fresh second field sends an empty line.
	const first, second = "Reading 3 samples", "Ready for Ada 陈"
	run(`cat("Reading ", 3L, " samples\n", sep = "")
name <- readline("Name: ")
cat("Ready for ", name, "\n", sep = "")
second <- readline("Optional: ")
print(paste(name, second, sep = "/"))`)
	waitInput("Name:", first, false)
	h.typeText("Ada 陈")
	capture("input")
	s.clearConsole()
	paint()
	if s.displayConsole() != "" || s.panels.console.source != "" || s.live.input.field.Text() != "Ada 陈" {
		t.Fatal("clearing the preview replayed output or discarded the unfinished answer")
	}
	h.key(gfx.KeyEnter)
	waitInput("Optional:", second, false)
	if strings.Contains(s.displayConsole(), first) {
		t.Fatal("the second cumulative preview replayed cleared output")
	}
	h.key(gfx.KeyEnter)
	waitDone(`[1] "Ada 陈/"`)
	if strings.Contains(s.console, first) || strings.Count(s.console, second) != 1 {
		t.Fatal("the final reply replayed cleared or already displayed output")
	}
	capture("result")

	// Test a nonempty answer without printing or binding the password in R.
	const secret = "masked-value"
	checkSecret := func() {
		t.Helper()
		if h.shows(secret) || strings.Contains(s.displayConsole(), secret) || strings.Contains(s.log, secret) ||
			!slices.Equal(s.panels.history, history) || s.panels.prompt.Text() != draft {
			t.Fatal("password leaked into the UI, transcript, log, draft or history")
		}
		for _, hit := range h.driver.Snapshot().Hits {
			if strings.Contains(hit.Value, secret) || strings.Contains(hit.Label, secret) || strings.Contains(hit.Hint, secret) {
				t.Fatal("password leaked into accessibility metadata")
			}
		}
	}
	run(`stopifnot(nchar(getOption("askpass")("Password: ")) == 12L)
cat("Password ", "accepted\n", sep = "")`)
	waitInput("Password:", "", true)
	h.typeText(secret)
	if s.live.input.field.Text() != secret {
		t.Fatal("the password field did not receive keyboard input")
	}
	checkSecret()
	capture("password")
	h.key(gfx.KeyEnter)
	waitDone("Password accepted")
	checkSecret()
	if !s.panels.objects.workspaceBlocked {
		t.Fatal("password entry did not block a full workspace save")
	}

	// A delayed prompt must remain reachable even when a different
	// science panel is maximized while the calculation runs.
	run(`cancelled <- readline("Cancel: ")`)
	p.scienceLayout.expanded = itemScienceVariables
	waitInput("Cancel:", "", false)
	if p.scienceLayout.expanded != itemScience {
		t.Fatal("the maximized pane concealed the pending prompt")
	}
	p.scienceLayout.expanded = ""
	paint()
	h.typeText("discard this answer")
	h.key(gfx.KeyEscape)
	waitDone(h.shared("desktop.science.interrupted"))
	if strings.Contains(s.console, "discard this answer") {
		t.Fatal("Escape echoed the discarded answer")
	}
	capture("interrupted")
	run(`stopifnot(!exists("cancelled", inherits = FALSE), identical(second, ""))
print(paste(name, "resumed"))`)
	waitDone(`[1] "Ada 陈 resumed"`)
	checkSecret()
}

func TestScienceInteractiveNarrow(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	a.reduceChrome(core.MoveChrome(itemScience, core.ZoneRightBottom, ""))
	a.selectScienceTool(p, itemScience)
	a.layout.right = shellPanelMin
	in := &scienceRInput{
		request: &datasession.InputRequest{Prompt: strings.Repeat("Password: ", 80), Password: true},
		focus:   true,
	}
	s.busy, s.live = true, &scienceRExecution{input: in}
	h.redraw()
	h.settleChain()
	field := h.hitLabeled(h.shared("desktop.science.input.password"))
	send := h.hitLabeled(h.shared("desktop.science.input.answer"))
	if field.Width < 72 || send.Width != shellHideSize || field.Right() > send.X {
		t.Fatalf("input squeezed out of narrow console: field %+v, send %+v", field, send)
	}
	h.typeText("temporary")
	// The pending answer belongs to this session only.
	a.closeScience(p)
	if in.field.Text() != "" || s.live != nil {
		t.Fatal("closing the project kept an unfinished answer")
	}
}

func TestScienceInteractivePreview(t *testing.T) {
	s := &scienceState{console: "earlier\n", live: &scienceRExecution{}}
	live := s.live
	live.show(s, "first", "…")
	live.show(s, "first 中文\n", "…")
	if got := s.displayConsole(); got != "earlier\nfirst 中文\n" || s.console != "earlier\n" {
		t.Fatalf("unexpected preview %q and transcript %q", got, s.console)
	}
	s.clearConsole()
	live.show(s, "first 中文\nnew", "…")
	if s.displayConsole() != "new\n" || live.finish("", true) != "new" || live.finish("first 中文\nnew line", false) != "new line" {
		t.Fatal("cleared or interrupted output was lost or replayed")
	}
	s.clearConsole()
	if live.finish("first 中文\nnew", false) != "" || s.displayConsole() != "" {
		t.Fatal("second clear did not include the latest snapshot")
	}
}
