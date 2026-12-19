//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
)

func TestVisualScienceConsoleSignatureArk(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" || os.Getenv("OPENIDE_TEST_ARK_ADAPTER") == "" {
		t.Skip("set OPENIDE_TEST_R and OPENIDE_TEST_ARK_ADAPTER")
	}
	h, window := scienceArkHarness(t, true)
	a, p := h.app, h.app.project
	a.switchScienceProfile(p, &integrations.R)
	awaitStateWithin(t, h, 45*time.Second, "Ark attached to the console", func() bool {
		if failed := a.lspStatusFailedServer(); failed != nil {
			t.Fatalf("Ark startup failed: %s", failed.message)
		}
		return !p.science.busy && a.consoleArkService(p) != nil
	})
	pt := center(h.pageHit(h.shared("desktop.science.panels.input")).Bounds)
	if err := h.driver.Click(pt.X, pt.Y); err != nil {
		t.Fatal(err)
	}
	pump := func() {
		t.Helper()
		a.invalidator.Invalidate()
		if err := h.driver.Pump(); err != nil {
			t.Fatal(err)
		}
	}
	pump()
	s, v := &p.science, &p.science.panels
	history, console, client := len(v.history), s.console, s.client
	check := func(active, draft string) {
		t.Helper()
		sig := &v.suggestions.signature
		awaitStateWithin(t, h, 15*time.Second, "Ark parameter info", func() bool { return sig.pending == nil })
		pump()
		if !sig.shown || !strings.HasPrefix(sig.label, "stats::median(") || sig.highlighted != active ||
			sig.parameterDoc == "" || !h.shows(h.shared("desktop.science.console.signature.help")) ||
			v.prompt.Text() != draft || len(v.history) != history || s.client != client || s.console != console {
			t.Fatalf("unexpected Ark answer: usage=%q active=%q documented=%t visible=%t",
				sig.label, sig.highlighted, sig.parameterDoc != "", sig.shown)
		}
	}
	place := func(draft, before string) {
		t.Helper()
		v.prompt.SetText(draft)
		pump()
		caret := utf8.RuneCountInString(before)
		if err := h.driver.SelectText(caret, caret); err != nil {
			t.Fatal(err)
		}
	}
	for _, step := range []struct{ draft, key, active string }{
		{"stats::median", "(", "x"},
		{"stats::median(x", ",", "na.rm = FALSE"},
	} {
		place(step.draft, step.draft)
		if err := h.driver.Type(step.key); err != nil {
			t.Fatal(err)
		}
		pump()
		check(step.active, step.draft+step.key)
		if err := h.driver.Key(gfx.KeyEscape, 0); err != nil {
			t.Fatal(err)
		}
	}
	const prefix = "result <- stats::median(\n  c(1, NA), na.rm = "
	const draft = prefix + "TRUE)"
	place(draft, prefix)
	if ok, err := h.driver.ShortcutChord(primaryModifier(), 'p'); err != nil || !ok {
		t.Fatalf("parameter info shortcut handled=%t, err=%v", ok, err)
	}
	check("na.rm = FALSE", draft)
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "science-console-signature-ark.png")); err != nil {
			t.Fatal(err)
		}
	}
}
