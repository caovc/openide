package workbench

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/1lck/Lithe-IDEA/desktop/internal/core"
	"github.com/1lck/Lithe-IDEA/desktop/internal/documentio"
	"github.com/1lck/Lithe-IDEA/desktop/internal/installedpackagetest"
	"github.com/vivaui/viva/app"
)

func TestSciencePlotExportOutsideInstalledPackage(t *testing.T) {
	if !installedpackagetest.Run(t) {
		return
	}
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	source := filepath.Join(t.TempDir(), "input.png")
	writePNG(t, source, 400, 310)
	a.addSciencePlots(p, []string{source})
	a.openToolWindow(itemSciencePlots)
	h.settleChain()

	cache, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(cache, "science-test", "output.png")
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		t.Fatal(err)
	}
	expected, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	export := func() {
		t.Helper()
		if err := h.driver.QueueSaveFile(target, nil); err != nil {
			t.Fatal(err)
		}
		h.clickLabeled(h.shared("desktop.science.viewer.savePlot"))
		h.clickNamed(h.shared("desktop.science.viewer.png"))
		h.settleChain()
		data, err := os.ReadFile(target)
		if err != nil || !bytes.Equal(data, expected) {
			t.Fatalf("expected original PNG, got %d bytes, error %v, notices %v", len(data), err, noticeTexts(a))
		}
	}
	export()
	installedpackagetest.Outside(t, target)
	options, ok := h.driver.LastSaveFileRequest()
	if !ok || options.DefaultExtension != "png" || filepath.Ext(options.SuggestedName) != ".png" || len(options.Filters) != 1 || options.Filters[0].Pattern != "*.png" {
		t.Fatalf("incorrect picker settings %+v", options)
	}
	if err := os.WriteFile(target, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	export()
	before := len(a.notifications.list)
	if err := h.driver.QueueSaveFile("", app.ErrCanceled); err != nil {
		t.Fatal(err)
	}
	h.clickLabeled(h.shared("desktop.science.viewer.savePlot"))
	h.clickNamed(h.shared("desktop.science.viewer.png"))
	h.settleChain()
	if p.science.plotExport != nil || len(a.notifications.list) != before {
		t.Fatal("dismissed save left a pending operation or a notice")
	}
}

func TestSciencePlotExportRejectsReplacedSource(t *testing.T) {
	source := filepath.Join(t.TempDir(), "input.png")
	writePNG(t, source, 10, 8)
	_, digest, err := decodeSciencePlot(source, viewerImageBytes, viewerImagePixels)
	if err != nil {
		t.Fatal(err)
	}
	// R normally produces every chart with the same dimensions.
	var replacement bytes.Buffer
	if err := png.Encode(&replacement, image.NewNRGBA(image.Rect(0, 0, 10, 8))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(source, replacement.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	check := func() {
		t.Helper()
		_, err := saveSciencePlot(t.Context(), source, digest, app.SaveFileOptions{DefaultExtension: "png"}, nil)
		if !errors.Is(err, documentio.ErrConflict) {
			t.Fatalf("replaced plot reached the save dialog, err %v", err)
		}
	}
	check()
	writePNG(t, source, 6, 6)
	check()
}

func TestSciencePlotPickerAndRemove(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	dir := t.TempDir()
	first, middle, last := filepath.Join(dir, "a.png"), filepath.Join(dir, "b.png"), filepath.Join(dir, "c.png")
	writePNG(t, first, 200, 140)
	writePNG(t, middle, 300, 200)
	writePNG(t, last, 400, 220)
	a.addSciencePlots(p, []string{first, middle, last})
	a.openToolWindow(itemSciencePlots)
	h.settleChain()
	h.clickLabeled(h.shared("desktop.science.viewer.plotHistory"))
	h.clickNamed(h.format("desktop.science.plotPosition", map[string]string{"current": "1", "total": "3"}))
	h.settleChain()
	v := &p.science.scienceViewers
	if v.plotIndex != 0 || v.plotCanvas == nil || v.plotCanvas.bitmap.Width != 200 {
		t.Fatal("history did not jump to the first plot")
	}
	h.clickLabeled(h.shared("desktop.science.next"))
	h.settleChain()
	h.clickLabeled(h.shared("desktop.science.viewer.removePlot"))
	h.settleChain()
	if len(v.plotPaths) != 2 || v.plotPaths[v.plotIndex] != last || v.plotCanvas.bitmap.Width != 400 {
		t.Fatal("removing the middle plot did not advance to its neighbour")
	}
	if _, err := os.Stat(middle); err != nil {
		t.Fatal(err)
	}
	h.clickLabeled(h.shared("desktop.science.viewer.removePlot"))
	h.settleChain()
	if v.plotIndex != 0 || v.plotPaths[0] != first || v.plotCanvas.bitmap.Width != 200 {
		t.Fatal("removing the final plot did not select its predecessor")
	}
	h.clickLabeled(h.shared("desktop.science.viewer.removePlot"))
	h.settleChain()
	if len(v.plotPaths) != 0 || v.plotCanvas != nil || v.plotIndex != 0 {
		t.Fatal("the empty plot pane retained a selection")
	}
}

func TestSciencePlotExportMenuWithR(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 runs an actual local R session")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	defer a.closeScience(p)
	d := openAgentContextFile(t, h, "analysis.R", "plot(1:5, type = 'l')\n")
	a.runScience(p, d, true)
	h.settleChain()
	s := &p.science
	if len(s.plotPaths) == 0 || s.plotCanvas == nil || s.plotCanvas.state != canvasReady {
		t.Fatalf("plot missing: %s", s.console)
	}
	source := s.plotPaths[s.plotIndex]
	size := s.plotCanvas.zoom()
	if reason := a.sciencePlotFormatProblem(p, source, plotPDF); reason != "" {
		t.Fatalf("base plot cannot be exported: %s, available %v, reasons %v", reason, s.vectorPlots, s.vectorPlotReasons)
	}
	for _, tc := range []struct {
		key, ext, pattern, codec string
	}{
		{"desktop.science.viewer.jpeg", "jpg", "*.jpg;*.jpeg", "jpeg"},
		{"desktop.science.viewer.tiff", "tiff", "*.tiff;*.tif", "tiff"},
		{"desktop.science.viewer.bmp", "bmp", "*.bmp", "bmp"},
		{"desktop.science.viewer.pdf", "pdf", "*.pdf", "pdf"},
		{"desktop.science.viewer.svg", "svg", "*.svg", "svg"},
	} {
		if tc.ext == "svg" && !slices.Contains(s.vectorPlots[filepath.Base(source)], "svg") {
			if a.sciencePlotFormatProblem(p, source, plotSVG) == "" {
				t.Fatal("SVG enabled without device support")
			}
			continue
		}
		path := filepath.Join(t.TempDir(), "plot."+tc.ext)
		if err := h.driver.QueueSaveFile(path, nil); err != nil {
			t.Fatal(err)
		}
		h.clickLabeled(h.shared("desktop.science.viewer.savePlot"))
		h.clickNamed(h.shared(tc.key))
		h.settleChain()
		options, ok := h.driver.LastSaveFileRequest()
		if !ok || options.DefaultExtension != tc.ext || options.SuggestedName != "Plot-1."+tc.ext || len(options.Filters) != 1 || options.Filters[0].Pattern != tc.pattern {
			t.Fatalf("%s dialog: %+v", tc.ext, options)
		}
		data, err := os.ReadFile(path)
		if err != nil || s.plotExport != nil {
			t.Fatalf("%s export: %v, notices %v", tc.ext, err, noticeTexts(a))
		}
		switch tc.codec {
		case "pdf":
			if !bytes.HasPrefix(data, []byte("%PDF-")) || bytes.Contains(data, []byte("/Subtype /Image")) {
				t.Fatal("expected a vector PDF")
			}
		case "svg":
			if !bytes.Contains(data, []byte("<svg ")) || bytes.Contains(data, []byte("<image")) {
				t.Fatal("expected a vector SVG")
			}
		default:
			config, codec, err := image.DecodeConfig(bytes.NewReader(data))
			if err != nil || codec != tc.codec || config.Width != size.width || config.Height != size.height {
				t.Fatalf("%s output: %s %dx%d, %v", tc.ext, codec, config.Width, config.Height, err)
			}
		}
	}
}
