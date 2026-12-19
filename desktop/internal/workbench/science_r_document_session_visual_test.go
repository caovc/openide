//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
)

func TestVisualScienceRDocumentSessions(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []struct{ theme, lang string }{{"light", "en"}, {"dark", "zh-Hans"}} {
		t.Run(mode.lang, func(t *testing.T) {
			h, window := scienceHarness(t, mode.theme, mode.lang)
			a := h.app
			p, d := openSyncDocumentText(t, h, a.project.root, "iris.qmd", scienceRChunkReport)
			t.Cleanup(func() { a.closeScience(p) })
			a.showScienceSessionProfile(p, &integrations.R)
			if !a.selectScienceRDocumentSession(p, d) {
				t.Fatal("could not prepare a document console")
			}
			s := &p.science
			s.client = datasession.New(p.ctx, &integrations.R, p.root)
			s.activeRRecord().version = "4.5.0"
			s.console = "> mean(iris$Sepal.Length)\n[1] 5.843333\n"
			a.openToolWindow(itemScience)
			h.settleChain()
			name := s.activeRRecord().name
			paired := h.format("desktop.science.document.paired", map[string]string{"session": name})
			current := h.format("desktop.science.document.current", map[string]string{"session": name})
			h.clickLabeled(paired)
			h.popupHit(current)
			capture := func(what string) {
				t.Helper()
				if err := window.Screenshot(filepath.Join(dir, "science-r-document-"+what+"-"+mode.lang+".png")); err != nil {
					t.Fatal(err)
				}
			}
			capture("target")
			h.popupClick(paired)
			h.settleChain()
			a.closeDocument(p, d.id)
			h.settleChain()
			if len(a.prompts.queue) != 1 {
				t.Fatal("missing paired-session close confirmation")
			}
			capture("close")
			a.answerPrompt(nil)
		})
	}
}
