//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVisualScienceBuild(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" || os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR and OPENIDE_TEST_R=1")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ theme, lang string }{{"light", "zh-Hans"}, {"dark", "en"}} {
		t.Run(tc.theme+"-"+tc.lang, func(t *testing.T) {
			scienceBuildTestCache(t)
			h, window := scienceHarness(t, tc.theme, tc.lang)
			scienceBuildFixture(t, h.app.project.root)
			showScienceBuild(t, h)
			runScienceBuildFromPanel(t, h)
			if err := window.Screenshot(filepath.Join(dir, "science-build-"+tc.theme+"-"+tc.lang+".png")); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestVisualScienceBuildSource(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" || os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR and OPENIDE_TEST_R=1")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ theme, lang string }{{"light", "en"}, {"dark", "zh-Hans"}} {
		t.Run(tc.theme+"-"+tc.lang, func(t *testing.T) {
			h, window := scienceHarness(t, tc.theme, tc.lang)
			a, p := h.app, h.app.project
			t.Cleanup(func() { a.closeScience(p) })
			scienceBuildFixture(t, p.root)
			path := filepath.Join(p.root, "00check.log")
			if err := os.WriteFile(path, []byte("Failure (tests/verify.R:2:1)\nR/increment.R:1:13\nman/increment.Rd:2\n"), 0600); err != nil {
				t.Fatal(err)
			}
			showScienceBuild(t, h)
			if err := h.driver.QueueOpenFiles([]string{path}, nil); err != nil {
				t.Fatal(err)
			}
			h.clickLabeled(h.shared("desktop.science.build.readLog"))
			source := p.build.rPackage.session.source
			if source == nil || len(source.Locations) != 3 {
				t.Fatalf("source locations missing: %s", p.science.console)
			}
			h.clickLabeled("tests/verify.R:2:1")
			h.settleChain()
			if p.docs.byPath(filepath.Join(p.root, "tests", "verify.R")) == nil {
				t.Fatal("test source was not opened")
			}
			if err := window.Screenshot(filepath.Join(dir, "science-build-source-"+tc.theme+"-"+tc.lang+".png")); err != nil {
				t.Fatal(err)
			}
		})
	}
}
