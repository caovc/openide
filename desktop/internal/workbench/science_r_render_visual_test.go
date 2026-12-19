//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestVisualScienceRRenderSession(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" || os.Getenv("OPENIDE_TEST_R_RENDER") != "1" {
		t.Skip("LITHE_VISUAL_OUTPUT_DIR and OPENIDE_TEST_R_RENDER=1 capture a live R render")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		ext, theme, lang string
		fail             bool
	}{
		{".Rmd", "light", "en", false},
		{".qmd", "dark", "zh-Hans", true},
	} {
		t.Run(tc.ext, func(t *testing.T) {
			h, window := scienceHarness(t, tc.theme, tc.lang)
			source := "---\ntitle: Flower measurements\noutput: html_document\n---\n\n" +
				"```{r setup}\npetals <- c(2, 4, 6)\n```\n\n" +
				"```{r summary}\nprint(mean(petals))\n```\n"
			if tc.fail {
				source = strings.Replace(source, "output: html_document", "format: html", 1) +
					"\n```{r check}\nstop('missing species')\n```\n"
			}
			p, d := openSyncDocumentText(t, h, h.app.project.root, "flowers"+tc.ext, source)
			d.rSessionMode = rDocumentUseCurrent
			t.Cleanup(func() { h.app.closeScience(p) })
			h.redraw()
			h.sendClick(center(h.hitLabeled(h.shared("desktop.science.render.preview"))))
			h.awaitWithin(120*time.Second, "HTML render", func() bool {
				return !p.science.busy && p.science.render == nil && d.rChunks != nil && d.rChunks.run == nil
			})
			h.settleChain()
			v := d.rChunks
			if v.engine == nil || v.engine.Format != "html" {
				t.Fatalf("no HTML settings: %q", p.science.console)
			}
			if tc.fail {
				if v.preview != nil || !strings.Contains(v.result, "missing species") || v.errorLine == 0 {
					t.Fatalf("missing error and source location: %q", v.result)
				}
				h.clickLabeled(h.shared("desktop.science.chunk.jump"))
				if _, caret := d.view.SelectionOffsets(); caret != strings.Index(source, "stop(") {
					t.Fatalf("render error jump landed at %d", caret)
				}
			} else if v.preview == nil || p.science.widgetPreview == nil || p.science.widgetPreview.path != v.preview.path {
				t.Fatalf("no document preview: %q", v.result)
			}
			h.redraw()
			if err := window.Screenshot(filepath.Join(dir, "science-r-render-"+tc.theme+"-"+tc.lang+".png")); err != nil {
				t.Fatal(err)
			}
		})
	}
}
