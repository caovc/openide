//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVisualScienceRScriptNarrowEditor(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR to capture the script editor")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	h, window := scienceHarness(t, "dark", "zh-Hans")
	narrowRScriptMenu(t, h)
	if err := window.Screenshot(filepath.Join(dir, "science-script-narrow-dark-zh-Hans.png")); err != nil {
		t.Fatal(err)
	}
}

func TestVisualScienceRScriptAdjacent(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR to capture the script menu")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	h, window := scienceHarness(t, "light", "en")
	_, d := openSyncDocumentText(t, h, h.app.project.root, "report.R", scienceRSectionReport)
	h.await("R section titles", func() bool { return d.folds.sections != nil })
	focusRScript(t, h, d, strings.Index(scienceRSectionReport, "score <-"))
	h.clickLabeled(h.shared("desktop.science.rSections.open"))
	h.popupClick(h.shared("desktop.science.rScriptNavigation.more"))
	h.popupHit(h.shared("desktop.science.rScriptNavigation.next"))
	if err := window.Screenshot(filepath.Join(dir, "science-r-adjacent-light-en.png")); err != nil {
		t.Fatal(err)
	}
}
