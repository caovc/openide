//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
)

func TestVisualScienceRChunks(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []struct{ theme, lang string }{{"light", "en"}, {"dark", "zh-Hans"}} {
		t.Run(mode.theme+"-"+mode.lang, func(t *testing.T) {
			h, window := scienceHarness(t, mode.theme, mode.lang)
			p, d := openSyncDocumentText(t, h, h.app.project.root, "flowers.qmd", scienceRChunkReport)
			info := &datasession.RenderEngine{Path: "flowers.qmd", Engine: "quarto", Format: "html", Quarto: true}
			if mode.theme == "dark" {
				info.Engine, info.Quarto = "", false
			}
			label := i18n.SharedFormat(h.app.language(), "desktop.science.chunk.result", map[string]string{"line": "17"})
			d.rChunks = &scienceRChunks{
				path: d.path, revision: d.view.Revision(), generation: p.science.rGeneration, engine: info,
				scienceCellOutput: scienceCellOutput{result: label + " · summary\n[1] 4\n" + i18n.SharedFormat(h.app.language(), "desktop.science.chunk.result", map[string]string{"line": "22"}) + " · check\n! missing species\n"},
				errorLine:         23,
			}
			h.redraw()
			h.settleChain()
			if _, ok := h.findPageHit(h.shared("desktop.science.chunk.jump")); !ok {
				t.Fatal("missing jump to the failed R chunk")
			}
			// Both directional buttons must stay distinct in a split workspace.
			above := h.pageHit(h.shared("desktop.science.chunk.above")).Bounds
			below := h.pageHit(h.shared("desktop.science.chunkBelow.run")).Bounds
			all := h.pageHit(h.shared("desktop.science.chunkAll.run")).Bounds
			if above.Right() > below.X || below.Width < 22 || below.Right() > all.X {
				t.Fatalf("overlapping run actions: %v %v %v", above, below, all)
			}
			if err := window.Screenshot(filepath.Join(dir, "science-r-chunks-"+mode.theme+"-"+mode.lang+".png")); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestVisualScienceRChunksSession(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" || os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR and OPENIDE_TEST_R=1 to capture a real R chunk execution")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	h, window := scienceHarness(t, "dark", "zh-Hans")
	source := strings.Replace(scienceRChunkReport, "format: html", "output: html_document", 1)
	p, d := openSyncDocumentText(t, h, h.app.project.root, "flowers.Rmd", source)
	t.Cleanup(func() { h.app.closeScience(p) })
	at := strings.Index(source, "End")
	d.view.SetSelection(at, at)
	h.redraw()
	h.clickLabeled(h.shared("desktop.science.chunk.inspect"))
	h.clickLabeled(h.shared("desktop.science.chunk.above"))
	h.settleChain()
	v := d.rChunks
	if v == nil || v.engine == nil || v.engine.Format != "html" || v.errorLine != 23 ||
		!strings.Contains(v.result, "[1] 4") || !strings.Contains(v.result, "missing species") {
		t.Fatalf("missing R Markdown results or source location: %q", p.science.console)
	}
	h.clickLabeled(h.shared("desktop.science.chunk.jump"))
	h.redraw()
	if _, caret := d.view.SelectionOffsets(); caret != strings.Index(source, "stop(") {
		t.Fatal("the R Markdown failure location is not visible")
	}
	if err := window.Screenshot(filepath.Join(dir, "science-r-chunks-live-dark-zh-Hans.png")); err != nil {
		t.Fatal(err)
	}
}
