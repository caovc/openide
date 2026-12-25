//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/datasession"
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
		if step.key == "," {
			h.typeText(" ")
			check(step.active, step.draft+", ")
		}
		if err := h.driver.Key(gfx.KeyEscape, 0); err != nil {
			t.Fatal(err)
		}
	}
	// The function preview may still be pending when the selected candidate
	// inserts parentheses. The next hint must belong to the qualified call.
	assertScienceArkAnswer(t, h, "stats::medi", "median()")
	pt = center(h.popupHit("median()"))
	if err := h.driver.Click(pt.X, pt.Y); err != nil {
		t.Fatal(err)
	}
	pump()
	check("x", "stats::median()")
	if v.suggestions.open || v.suggestions.signature.candidate != "" || v.editor.Caret() != len("stats::median(") {
		t.Fatal("accepting the candidate left its preview or moved the caret outside the call")
	}
	if err := h.driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	const named = "stats::median(x, na.r"
	place(named, named)
	if err := h.driver.Key(gfx.KeySpace, gfx.ModifierControl); err != nil {
		t.Fatal(err)
	}
	awaitStateWithin(t, h, 12*time.Second, "named parameter completion", func() bool { return v.suggestions.ark == nil })
	pt = center(h.popupHit("na.rm ="))
	if err := h.driver.Click(pt.X, pt.Y); err != nil {
		t.Fatal(err)
	}
	pump()
	check("na.rm = FALSE", "stats::median(x, na.rm = ")
	h.key(gfx.KeyEscape)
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

	// Exercise a live, undocumented function whose usage line exceeds both
	// the console preview and a narrow popover. Never submit the call draft.
	if err := h.driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	const amount = "projected_net_amount_after_tax_and_quarterly_adjustments_for_the_current_year"
	params := []string{"x", amount + " = FALSE"}
	for i := range 56 {
		params = append(params, "amount_"+strconv.Itoa(i)+" = 0")
	}
	params = append(params, "净额 = FALSE")
	a.sendScience(p, datasession.Request{Op: "execute", Code: "score <- function(" + strings.Join(params, ", ") + ") x"})
	awaitStateWithin(t, h, 20*time.Second, "a long user function in the attached R session", func() bool { return !s.busy })
	if err := window.Resize(680, 560); err != nil {
		t.Fatal(err)
	}
	pump()
	pt = center(h.pageHit(h.shared("desktop.science.panels.input")).Bounds)
	if err := h.driver.Click(pt.X, pt.Y); err != nil {
		t.Fatal(err)
	}
	pump()
	history, console = len(v.history), s.console
	checkLong := func(before, active, file string) {
		t.Helper()
		call := before + "TRUE)"
		place(call, before)
		if ok, err := h.driver.ShortcutChord(primaryModifier(), 'p'); err != nil || !ok {
			t.Fatalf("parameter info shortcut for a long signature handled=%t, err=%v", ok, err)
		}
		sig := &v.suggestions.signature
		awaitStateWithin(t, h, 15*time.Second, "long Ark signature", func() bool { return sig.pending == nil })
		pump()
		if !sig.shown || !strings.HasPrefix(sig.label, "score(") || !strings.Contains(sig.label, "…") ||
			sig.highlighted != active || !h.shows(sig.highlighted) ||
			v.prompt.Text() != call || len(v.history) != history || s.client != client || s.console != console {
			t.Fatalf("long signature lost the active argument or changed the console: usage=%q active=%q", sig.label, sig.highlighted)
		}
		if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
			if err := window.Screenshot(filepath.Join(dir, file)); err != nil {
				t.Fatal(err)
			}
		}
	}
	checkLong("score('数据', ", amount+" = FALSE", "science-console-signature-long.png")
	if err := h.driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	// The last parameter is past the initial 512-character Core preview.
	checkLong("score('数据', 净额 = ", "净额 = FALSE", "science-console-signature-chinese.png")
}
