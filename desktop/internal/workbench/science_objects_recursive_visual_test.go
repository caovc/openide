//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
)

func TestVisualScienceObjectFindRecursive(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		lang  i18n.Language
		width int
	}{{i18n.English, 420}, {i18n.Chinese, 222}, {i18n.Chinese, 420}, {i18n.English, shellPanelMin}} {
		name := "science-descendants-" + tc.lang.Code() + "-" + strconv.Itoa(tc.width)
		t.Run(name, func(t *testing.T) {
			a, page := scienceCatalogPage(tc.lang, tc.lang == i18n.Chinese, tc.width, itemScienceVariables)
			s := &a.project.science
			prepareScienceRecursive(t, s)
			window, err := headless.Open(ui.Configure(page, app.Config{Width: tc.width, Height: 600}), nil, headless.Options{})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(window.Close)
			if err := window.Driver().Pump(); err != nil {
				t.Fatal(err)
			}
			if err := window.Screenshot(filepath.Join(dir, name+".png")); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestVisualScienceObjectFindRecursivePreview(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" || os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR and OPENIDE_TEST_R=1")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	h, window := scienceHarness(t, "light", "zh-Hans")
	target := openScienceRecursivePreview(t, h, true)
	h.app.openToolWindow(itemScienceVariables)
	h.redraw()
	h.settleChain()
	if !target.current(h.app.project) {
		t.Fatal("opening the table dismissed the search results")
	}
	if err := window.Screenshot(filepath.Join(dir, "science-descendants-preview-zh-Hans.png")); err != nil {
		t.Fatal(err)
	}
}
