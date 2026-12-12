package workbench

import (
	"os"
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"
)

func TestScienceRFirstExecutionWelcome(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 verifies the first command against a real R session")
	}
	for _, entry := range []string{"console", "script"} {
		t.Run(entry, func(t *testing.T) {
			h, s := scienceConsoleHarness(t)
			a, p := h.app, h.app.project
			t.Cleanup(func() { a.closeScience(p) })
			const first = "print(40 + 2)"
			if entry == "script" {
				_, d := openSyncDocumentText(t, h, p.root, "first.R", first)
				a.runScience(p, d, false)
			} else {
				h.typeText(first)
				h.key(gfx.KeyEnter)
			}
			verify := func(code, result string, welcome bool) {
				t.Helper()
				// The first command includes Ark registration and package loading.
				// Join the submitted worker and flush its greeting and response.
				h.settleChain()
				if s.busy {
					t.Fatal("R execution still pending after worker completion")
				}
				prompt := "> " + code
				start := strings.Index(s.console, prompt)
				if start < 0 || strings.Index(s.console, result) <= start || strings.Count(s.console, prompt) != 1 {
					t.Fatalf("expected one input before its result, got %q", s.console)
				}
				const banner = "The R Foundation for Statistical Computing"
				if welcome {
					if strings.Count(s.console, banner) != 1 || !strings.Contains(s.console[:start], banner) {
						t.Fatalf("expected the R welcome before the first prompt, got %q", s.console)
					}
				} else if strings.Contains(s.console, banner) || strings.Contains(s.console, first) {
					t.Fatalf("clearing the console replayed earlier output %q", s.console)
				}
				out := &s.panels.console
				out.sync(s.console, "")
				row := strings.Count(s.console[:start], "\n")
				if out.code == nil || len(out.code.lines) != 1 || row >= len(out.lines) || out.lines[row] != prompt {
					t.Fatalf("missing syntax at command row %d in %q", row, s.console)
				}
				spans := a.scienceCodeSpans(out.code, row, out.lines[row], nil)
				if len(spans) < 2 || spans[0].To != 2 || spans[0].Color != a.colors.Accent {
					t.Fatalf("welcome shifted the highlighted command from row %d: %v", row, spans)
				}
			}
			verify(first, "[1] 42", true)
			client := s.client
			h.clickLabeled(h.shared("desktop.science.panels.input"))
			scienceConsoleChord(t, h, gfx.ModifierControl, 'l')
			if s.console != "" || s.panels.console.code != nil {
				t.Fatal("clear left prior code or output visible")
			}
			const second = "print(21 + 3)"
			h.typeText(second)
			h.key(gfx.KeyEnter)
			verify(second, "[1] 24", false)
			if client == nil || s.client != client {
				t.Fatal("clearing the transcript restarted the R session")
			}
		})
	}
}
