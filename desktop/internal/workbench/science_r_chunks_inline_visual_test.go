//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestVisualScienceRChunkInline(t *testing.T) {
	out := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if out == "" || os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR and OPENIDE_TEST_R=1 to capture live R chunk summaries")
	}
	if err := os.MkdirAll(out, 0755); err != nil {
		t.Fatal(err)
	}
	h, window := scienceHarness(t, "light", "en")
	const report = "# Rainfall\n\n" +
		"```{r observations}\nmm <- c(4, 8, 12, 16)\n```\n\n" +
		"```{r average}\nprint(mean(mm))\n```\n\n" +
		"```{r trend}\nplot(mm, type = 'b')\n```\n\n" +
		"```{r validate}\nstop('Missing station code')\n```\n"
	p, d := openSyncDocumentText(t, h, h.app.project.root, "rainfall.qmd", report)
	t.Cleanup(func() { h.app.closeScience(p) })
	at := strings.Index(report, "Rainfall")
	focusRScript(t, h, d, at)
	scienceConsoleChord(t, h, ui.Primary|gfx.ModifierAlt, 'r')
	h.redraw()
	v := d.rChunks
	if v == nil || v.run != nil || len(v.history.items) != 4 || h.app.scienceRChunkAnnotations(p, d) == nil {
		t.Fatalf("expected four inline results, console %q", p.science.console)
	}
	items := v.history.items
	if items[1].summary != "[1] 10" || len(items[2].plots) != 1 || !strings.Contains(items[3].summary, "Missing station code") {
		t.Fatalf("unexpected summaries: mean=%q plots=%d error=%q", items[1].summary, len(items[2].plots), items[3].summary)
	}
	if _, caret := d.view.SelectionOffsets(); caret != at || d.dirty() || !d.view.Owns(h.driver.Snapshot().Focused) {
		t.Fatal("a result moved the caret, focus or revision")
	}
	if err := window.Screenshot(filepath.Join(out, "science-r-inline-live-light-en.png")); err != nil {
		t.Fatal(err)
	}
	h.clickLabeled(h.shared("desktop.science.cell.collapse"))
	h.settleChain()
	if !v.folded || h.app.scienceRChunkAnnotations(p, d) == nil || !d.view.Owns(h.driver.Snapshot().Focused) {
		t.Fatal("collapsing the full transcript hid the inline summaries or stole focus")
	}
	if err := window.Screenshot(filepath.Join(out, "science-r-inline-folded-light-en.png")); err != nil {
		t.Fatal(err)
	}
}
