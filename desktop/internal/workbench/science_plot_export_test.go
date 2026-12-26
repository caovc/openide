package workbench

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/documentio"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/installedpackagetest"
	"github.com/caovc/openide/integrations"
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
	_, _, digest, err := decodeSciencePlot(source, viewerImageBytes, viewerImagePixels)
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
		_, err := saveSciencePlot(t.Context(), source, digest, nil, app.SaveFileOptions{DefaultExtension: "png"}, nil)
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

func TestSciencePlotExportDialogPinsPlot(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	dir := t.TempDir()
	first, second := filepath.Join(dir, "a.png"), filepath.Join(dir, "b.png")
	writePNG(t, first, 200, 140)
	writePNG(t, second, 400, 220)
	a.addSciencePlots(p, []string{first, second})
	a.openToolWindow(itemSciencePlots)
	h.settleChain()
	v := &p.science.scienceViewers
	// selectPlot drops the decoded image. The next paint starts the decode,
	// and settle alone returns before that background read finishes.
	ready := func(index, width int) {
		t.Helper()
		p.science.selectPlot(index)
		h.redraw()
		h.await("science plot to be decoded", func() bool {
			c := v.plotCanvas
			return v.plotIndex == index && c != nil && c.state == canvasReady && c.bitmap.Width == width && len(v.plotPNG) > 0
		})
	}
	ready(0, 200)
	if v.plotIndex != 0 || v.plotCanvas == nil || v.plotCanvas.bitmap.Width != 200 || len(v.plotPNG) == 0 {
		t.Fatal("first plot was not ready to export")
	}
	a.openSciencePlotExportDialog(p)
	d := v.plotDialog
	if d == nil || d.source != first || d.index != 0 || d.spec.Width != 200 || d.spec.Height != 140 || d.preview.Width != 200 {
		t.Fatalf("dialog did not pin the plot that was open: %+v", d)
	}
	pinned := append([]byte(nil), d.pinned...)
	writePNG(t, first, 6, 6)
	ready(1, 400)
	if v.plotIndex != 1 || v.plotCanvas == nil || v.plotCanvas.bitmap.Width != 400 {
		t.Fatal("viewer did not switch to the second plot")
	}
	if v.plotDialog != d || d.source != first || !bytes.Equal(d.pinned, pinned) {
		t.Fatal("switching plots retargeted the export dialog")
	}
	target := filepath.Join(t.TempDir(), "out.png")
	if err := h.driver.QueueSaveFile(target, nil); err != nil {
		t.Fatal(err)
	}
	a.commitSciencePlotExport(p)
	h.settleChain()
	if v.plotExport != nil {
		t.Fatal("export still pending")
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("export: %v, notices %v", err, noticeTexts(a))
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width != 200 || cfg.Height != 140 {
		t.Fatalf("wrote %dx%d, %v", cfg.Width, cfg.Height, err)
	}
	options, ok := h.driver.LastSaveFileRequest()
	wantName := i18n.SharedFormat(a.language(), "desktop.science.viewer.filename", map[string]string{"number": "1"}) + ".png"
	if !ok || options.DefaultExtension != "png" || options.SuggestedName != wantName || filepath.Ext(options.SuggestedName) != ".png" {
		t.Fatalf("save request %+v, want name %s", options, wantName)
	}
}

func TestSciencePlotExportSizeAspectDPI(t *testing.T) {
	spec := sciencePlotSpec{OrigW: 200, OrigH: 100, Width: 200, Height: 100, DPI: sciencePlotDefaultDPI, LockAspect: true}
	spec.setWidth(300)
	if spec.Width != 300 || spec.Height != 150 {
		t.Fatalf("locked width: %+v", spec)
	}
	spec.setHeight(50)
	if spec.Width != 100 || spec.Height != 50 {
		t.Fatalf("locked height: %+v", spec)
	}
	spec.LockAspect = false
	spec.setWidth(80)
	if spec.Width != 80 || spec.Height != 50 {
		t.Fatalf("unlocked height changed: %+v", spec)
	}
	if pw, ph := sciencePlotPreviewBox(1080, 720, 360, 200); pw != 300 || ph != 200 {
		t.Fatalf("preview box %dx%d", pw, ph)
	}
	if got, want := plotInches(1080, 120), "9.0"; got != want {
		t.Fatalf("width in inches %s", got)
	}
	if got, want := plotInches(720, 120), "6.0"; got != want {
		t.Fatalf("height in inches %s", got)
	}

	img := image.NewNRGBA(image.Rect(0, 0, 20, 10))
	img.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 128})
	img.SetNRGBA(19, 9, color.NRGBA{B: 255, A: 255})
	var raw bytes.Buffer
	if err := png.Encode(&raw, img); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(raw.Bytes())
	render := func(format sciencePlotFormat, width, height, dpi int) []byte {
		t.Helper()
		out, err := renderSciencePlot(t.Context(), sciencePlotRender{
			Format: format, Width: width, Height: height, DPI: dpi, Pinned: raw.Bytes(), Digest: digest,
		})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	pngOut := render(plotPNG, 20, 10, 144)
	decoded, err := png.Decode(bytes.NewReader(pngOut))
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Bounds().Dx() != 20 || decoded.Bounds().Dy() != 10 {
		t.Fatalf("png size %v", decoded.Bounds())
	}
	pix := color.NRGBAModel.Convert(decoded.At(0, 0)).(color.NRGBA)
	if pix.A != 128 || pix.R != 255 {
		t.Fatalf("png transparency changed: %+v", pix)
	}
	if ppm := pngPPM(pngOut); ppm != 5669 {
		t.Fatalf("png dpi metadata %d", ppm)
	}

	sized := sciencePlotSpec{OrigW: 20, OrigH: 10, Width: 20, Height: 10, DPI: 300, LockAspect: true}
	sized.setWidth(40)
	if sized.Height != 20 || sized.DPI != 300 {
		t.Fatalf("request spec %+v", sized)
	}
	jpegOut := render(plotJPEG, sized.Width, sized.Height, sized.DPI)
	cfg, codec, err := image.DecodeConfig(bytes.NewReader(jpegOut))
	if err != nil || codec != "jpeg" || cfg.Width != 40 || cfg.Height != 20 {
		t.Fatalf("jpeg request %s %dx%d %v", codec, cfg.Width, cfg.Height, err)
	}
	if dpi := jpegDPI(jpegOut); dpi != 300 {
		t.Fatalf("jpeg dpi %d", dpi)
	}
	jpegSame := render(plotJPEG, 20, 10, 300)
	// Quality-95 JPEG chroma subsampling does not preserve one translucent
	// pixel. The file only has to be an opaque JPEG; white compositing is
	// covered by the bitmap encoder tests.
	picture, format, err := image.Decode(bytes.NewReader(jpegSame))
	if err != nil || format != "jpeg" || picture == nil || picture.Bounds() != image.Rect(0, 0, 20, 10) {
		t.Fatalf("jpeg file: format %s err %v", format, err)
	}
	for y := 0; y < 10; y++ {
		for x := 0; x < 20; x++ {
			if color.NRGBAModel.Convert(picture.At(x, y)).(color.NRGBA).A != 255 {
				t.Fatalf("jpeg pixel %d,%d is not opaque", x, y)
			}
		}
	}
	path, err := plotJPEG.write(t.Context(), filepath.Join(t.TempDir(), "plot"), 1<<20, func() ([]byte, error) {
		return jpegSame, nil
	})
	if err != nil || filepath.Ext(path) != ".jpg" {
		t.Fatalf("extension %q %v", path, err)
	}
	if x, y := tiffDPI(render(plotTIFF, 20, 10, 144)); x != 144 || y != 144 {
		t.Fatalf("tiff dpi %d %d", x, y)
	}
	if ppm := bmpPPM(render(plotBMP, 20, 10, 144)); ppm != 5669 {
		t.Fatalf("bmp dpi metadata %d", ppm)
	}
}

func TestSciencePlotExportUnavailableExplains(t *testing.T) {
	for _, key := range []string{
		"desktop.science.viewer.exportSize",
		"desktop.science.viewer.exportWidth",
		"desktop.science.viewer.exportHeight",
		"desktop.science.viewer.exportDPI",
		"desktop.science.viewer.exportAspect",
		"desktop.science.viewer.exportAspectHelp",
		"desktop.science.viewer.exportDPIHelp",
		"desktop.science.viewer.exportPreview",
		"desktop.science.viewer.exportSizeInvalid",
		"desktop.science.viewer.vectorPage",
		"desktop.science.viewer.vectorSVGOnly",
		"desktop.science.viewer.sourceKept",
	} {
		en := sciencePlotFeatureText(t, "en-US", key)
		zh := sciencePlotFeatureText(t, "zh-CN", key)
		if en == "" || zh == "" || (en == zh && strings.Contains(en, " ")) {
			t.Fatalf("%s translations: %q %q", key, en, zh)
		}
	}
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	defer func() { p.science.client = nil }()
	p.trust.codeAllowed.Store(true)
	p.science.provider = &integrations.R
	p.science.client = &datasession.Client{}
	source := filepath.Join(t.TempDir(), "plot.png")
	name := filepath.Base(source)
	spec := sciencePlotSpec{OrigW: 100, OrigH: 50, Width: 100, Height: 50, DPI: sciencePlotDefaultDPI, LockAspect: true}
	p.science.vectorPlotReasons = map[string]string{name: "raster"}
	if got, want := a.sciencePlotSizeProblem(p, source, plotPDF, spec), i18n.Shared(a.language(), "desktop.science.viewer.vectorRaster"); got != want || want == "" {
		t.Fatalf("raster: got %q want %q", got, want)
	}
	p.science.vectorPlotReasons[name] = "unsupported"
	if got, want := a.sciencePlotSizeProblem(p, source, plotSVG, spec), i18n.Shared(a.language(), "desktop.science.viewer.vectorUnavailable"); got != want || want == "" {
		t.Fatalf("grid or ggplot: got %q want %q", got, want)
	}
	p.science.vectorPlotReasons = nil
	p.science.vectorPlots = map[string][]string{name: {"svg"}}
	if got, want := a.sciencePlotSizeProblem(p, source, plotPDF, spec), i18n.Shared(a.language(), "desktop.science.viewer.vectorSVGOnly"); got != want || want == "" {
		t.Fatalf("PDF on an SVG-only page: got %q want %q", got, want)
	}
	if got := a.sciencePlotSizeProblem(p, source, plotSVG, spec); got != "" {
		t.Fatalf("available SVG rejected: %q", got)
	}
	p.science.vectorPlots[name] = []string{"pdf", "svg"}
	spec.Width, spec.Height, spec.DPI = 480, 360, 120
	if got := a.sciencePlotSizeProblem(p, source, plotPDF, spec); got != "" {
		t.Fatalf("custom vector page rejected: %q", got)
	}
	spec.Width, spec.Height, spec.DPI = 1080, 720, 300
	if got := a.sciencePlotSizeProblem(p, source, plotSVG, spec); got != "" {
		t.Fatalf("dpi changes the vector page: %q", got)
	}
	spec.Width, spec.Height, spec.DPI = 1, 720, 120
	if got, want := a.sciencePlotSizeProblem(p, source, plotPDF, spec), i18n.Shared(a.language(), "desktop.science.viewer.vectorPage"); got != want {
		t.Fatalf("vector page: got %q want %q", got, want)
	}
	spec = sciencePlotSpec{OrigW: 5000, OrigH: 5000, Width: 5000, Height: 5000, DPI: 300, LockAspect: true}
	if got, want := a.sciencePlotSizeProblem(p, source, plotJPEG, spec), i18n.Shared(a.language(), "desktop.science.viewer.conversionLimit"); got != want || want == "" {
		t.Fatalf("conversion: got %q want %q", got, want)
	}
	if got, want := a.sciencePlotSizeProblem(p, source, plotPNG, sciencePlotSpec{DPI: 0}), i18n.Shared(a.language(), "desktop.science.viewer.exportSizeInvalid"); got != want {
		t.Fatalf("invalid size: got %q want %q", got, want)
	}
}

func TestSciencePlotVectorRequestCarriesPageSize(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	var raw bytes.Buffer
	if err := png.Encode(&raw, img); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(t.TempDir(), "plot-recorded.png")
	if err := os.WriteFile(source, raw.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	_, _, digest, err := decodeSciencePlot(source, viewerImageBytes, viewerImagePixels)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		format        sciencePlotFormat
		width, height int
		dpi           int
		wantW, wantH  float64
	}{
		{plotPDF, 480, 360, 120, 4, 3},
		{plotSVG, 1080, 720, 240, 4.5, 3},
	}
	for _, tc := range cases {
		var gotFormat string
		var gotW, gotH float64
		_, err = renderSciencePlot(t.Context(), sciencePlotRender{
			Source: source, Digest: digest, Format: tc.format,
			Width: tc.width, Height: tc.height, DPI: tc.dpi,
			Replay: func(_ context.Context, format string, widthIn, heightIn float64) ([]byte, error) {
				gotFormat, gotW, gotH = format, widthIn, heightIn
				return []byte("vector"), nil
			},
		})
		if err != nil || gotFormat != string(tc.format) || gotW != tc.wantW || gotH != tc.wantH {
			t.Fatalf("%s request %s %.4f x %.4f err %v", tc.format, gotFormat, gotW, gotH, err)
		}
	}
	called := false
	var gotW, gotH float64
	_, err = renderSciencePlot(t.Context(), sciencePlotRender{
		Source: source, Digest: digest, Format: plotPDF,
		Replay: func(_ context.Context, _ string, widthIn, heightIn float64) ([]byte, error) {
			called = true
			gotW, gotH = widthIn, heightIn
			return []byte("vector"), nil
		},
	})
	if err != nil || !called || gotW != 0 || gotH != 0 {
		t.Fatalf("recorded page request %.4f x %.4f called %v err %v", gotW, gotH, called, err)
	}
}

func TestSciencePlotMissingSourceKeepsImage(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	red := color.NRGBA{R: 255, A: 200}
	img.SetNRGBA(1, 1, red)
	var raw bytes.Buffer
	if err := png.Encode(&raw, img); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(t.TempDir(), "plot.png")
	if err := os.WriteFile(source, raw.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	kept, pinned, digest, err := decodeSciencePlot(source, viewerImageBytes, viewerImagePixels)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(source); err != nil {
		t.Fatal(err)
	}
	replayed := false
	replay := func(context.Context, string, float64, float64) ([]byte, error) {
		replayed = true
		return nil, errors.New("reran plotting code")
	}
	out, err := renderSciencePlot(t.Context(), sciencePlotRender{
		Source: source, Digest: digest, Format: plotPNG, Width: 4, Height: 4, DPI: 120,
		Pinned: pinned, Replay: replay,
	})
	if err != nil || replayed {
		t.Fatalf("pinned export err %v replayed %v", err, replayed)
	}
	got, err := png.Decode(bytes.NewReader(out))
	if err != nil || color.NRGBAModel.Convert(got.At(1, 1)) != red {
		t.Fatalf("pinned image: %v", err)
	}
	_, err = renderSciencePlot(t.Context(), sciencePlotRender{
		Source: source, Digest: digest, Format: plotPDF, Kept: kept, Replay: replay,
	})
	if err == nil || !errors.Is(err, os.ErrNotExist) || replayed {
		t.Fatalf("missing source err %v replayed %v", err, replayed)
	}
	if color.NRGBAModel.Convert(kept.At(1, 1)) != red {
		t.Fatal("kept image changed")
	}
	out, err = renderSciencePlot(t.Context(), sciencePlotRender{
		Source: source, Digest: digest, Format: plotPNG, Width: 4, Height: 4, DPI: 96,
		Kept: kept, Replay: replay,
	})
	if err != nil || replayed {
		t.Fatalf("kept export err %v replayed %v", err, replayed)
	}
	got, err = png.Decode(bytes.NewReader(out))
	if err != nil || color.NRGBAModel.Convert(got.At(1, 1)) != red {
		t.Fatal("kept image was not written")
	}
}

func sciencePlotFeatureText(t *testing.T, locale, key string) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("caller")
	}
	data, err := os.ReadFile(filepath.Join(filepath.Dir(file), "..", "..", "..", "shared", "i18n", "features", "science-plots-help.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Locales map[string]map[string]string `json:"locales"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	return doc.Locales[locale][key]
}

func pngPPM(data []byte) uint32 {
	rest := data
	if len(rest) < 8 {
		return 0
	}
	rest = rest[8:]
	for len(rest) >= 12 {
		n := int(binary.BigEndian.Uint32(rest[:4]))
		if n < 0 || n > len(rest)-12 {
			return 0
		}
		if string(rest[4:8]) == "pHYs" && n >= 9 {
			return binary.BigEndian.Uint32(rest[8:12])
		}
		if string(rest[4:8]) == "IEND" {
			return 0
		}
		rest = rest[12+n:]
	}
	return 0
}

func jpegDPI(data []byte) int {
	if len(data) < 18 || data[0] != 0xff || data[1] != 0xd8 || data[2] != 0xff || data[3] != 0xe0 || string(data[6:11]) != "JFIF\x00" || data[13] != 1 {
		return 0
	}
	return int(data[14])<<8 | int(data[15])
}

func tiffDPI(data []byte) (int, int) {
	if len(data) < 8 || string(data[:2]) != "II" || binary.LittleEndian.Uint16(data[2:4]) != 42 {
		return 0, 0
	}
	ifd := int(binary.LittleEndian.Uint32(data[4:8]))
	if ifd < 0 || ifd+2 > len(data) {
		return 0, 0
	}
	count := int(binary.LittleEndian.Uint16(data[ifd : ifd+2]))
	var x, y int
	for i := 0; i < count; i++ {
		off := ifd + 2 + i*12
		if off+12 > len(data) {
			return 0, 0
		}
		tag := binary.LittleEndian.Uint16(data[off : off+2])
		pos := int(binary.LittleEndian.Uint32(data[off+8 : off+12]))
		if (tag != 282 && tag != 283) || pos < 0 || pos+8 > len(data) {
			continue
		}
		num := binary.LittleEndian.Uint32(data[pos : pos+4])
		den := binary.LittleEndian.Uint32(data[pos+4 : pos+8])
		if den == 0 {
			return 0, 0
		}
		if tag == 282 {
			x = int(num / den)
		} else {
			y = int(num / den)
		}
	}
	return x, y
}

func bmpPPM(data []byte) uint32 {
	if len(data) < 46 {
		return 0
	}
	return binary.LittleEndian.Uint32(data[38:42])
}

func TestSciencePlotPDFCaption(t *testing.T) {
	const name = "plot-vectors.png"
	v := &scienceViewers{}
	v.updatePlotVectors(&datasession.Response{
		VectorPlots:    map[string][]string{name: {"svg", "pdf"}, "base.png": {"svg", "pdf"}},
		WholePointPDFs: []string{name},
	})
	for _, lang := range i18n.Languages {
		d := &sciencePlotDialog{source: filepath.Join("plots", name), format: plotPDF,
			spec: sciencePlotSpec{Width: 827, Height: 1169, DPI: 100}}
		for _, tc := range []struct {
			width, height, dpi int
			w, h               string
		}{
			{827, 1169, 100, "595", "842"},
			{1080, 720, 120, "648", "432"},
			{5, 9, 144, "3", "5"},
		} {
			d.spec.Width, d.spec.Height, d.spec.DPI = tc.width, tc.height, tc.dpi
			want := i18n.SharedFormat(lang, "desktop.science.viewer.wholePointPDF", map[string]string{"width": tc.w, "height": tc.h})
			if got := v.plotExportCaption(lang, d); got != want || got == "" {
				t.Fatalf("whole-point preview got %q, want %q", got, want)
			}
		}
		d.format = plotSVG
		normal := v.plotExportCaption(lang, d)
		d.format, d.source = plotPDF, "base.png"
		if got := v.plotExportCaption(lang, d); got != normal || !strings.Contains(got, "144") {
			t.Fatalf("base PDF and SVG must keep the exact-page preview: %q vs %q", got, normal)
		}
	}
	v.updatePlotVectors(&datasession.Response{OK: true})
	if len(v.wholePointPDFs) != 1 {
		t.Fatal("unrelated replies must not clear the converter flag")
	}
	v.updatePlotVectors(&datasession.Response{VectorPlots: map[string][]string{}})
	if len(v.wholePointPDFs) != 0 {
		t.Fatal("a new empty snapshot retained old converter flags")
	}
}

func TestSciencePlotPreviewPaper(t *testing.T) {
	v := &scienceViewers{}
	v.updatePlotVectors(&datasession.Response{
		VectorPlots:    map[string][]string{"plot.png": {"svg", "pdf"}, "legacy.png": {"svg"}, "base.png": {"pdf", "svg"}},
		WholePointPDFs: []string{"plot.png"},
	})
	for _, tc := range []struct {
		file   string
		format sciencePlotFormat
		fit    bool
	}{
		{"plot.png", plotPDF, true}, {"plot.png", plotSVG, true}, {"legacy.png", plotSVG, true},
		{"plot.png", plotJPEG, false}, {"base.png", plotPDF, false}, {"base.png", plotSVG, false},
	} {
		d := &sciencePlotDialog{source: tc.file, format: tc.format, spec: sciencePlotSpec{
			OrigW: 1080, OrigH: 720, Width: 827, Height: 1169, DPI: 100,
		}}
		pw, ph, iw, ih := v.plotPreviewFrame(d)
		if pw != 141 || ph != 200 || iw != pw || tc.fit && ih != 94 || !tc.fit && ih != ph {
			t.Fatalf("%s as %s: paper %dx%d, image %dx%d", tc.file, tc.format, pw, ph, iw, ih)
		}
	}
}

func TestSciencePlotGGPlotDialogWithR(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("set OPENIDE_TEST_R=1 to export a ggplot2 PDF")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"zh-CN"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	defer a.closeScience(p)
	d := openAgentContextFile(t, h, "scatter.R", `if (isTRUE(capabilities("cairo")) && all(vapply(c("ggplot2","png","Cairo","rsvg"),
  function(x) length(find.package(x, quiet = TRUE)) == 1L, logical(1L)))) {
    library(ggplot2)
    print(ggplot(mtcars, aes(wt, mpg)) + geom_point())
} else cat("ggplot2", "dependencies unavailable", sep = ": ")`)
	a.runScience(p, d, true)
	h.settleChain()
	s := &p.science
	if len(s.plotPaths) == 0 && strings.Contains(s.console, "ggplot2: dependencies unavailable") {
		t.Skip("optional R graphics packages unavailable")
	}
	a.openSciencePlotExportDialog(p)
	dialog := s.plotDialog
	if dialog == nil || a.sciencePlotFormatProblem(p, dialog.source, plotPDF) != "" {
		t.Fatalf("no ggplot PDF export in the dialog: %v, %.500s", s.vectorPlots, s.console)
	}
	h.redraw()
	h.clickNamed(h.shared("desktop.science.viewer.pdf"))
	if dialog.format != plotPDF || !strings.Contains(s.plotExportCaption(a.language(), dialog), "648 × 432") {
		t.Fatal("clicking PDF did not select the recorded whole-point page")
	}
	target := filepath.Join(t.TempDir(), "散点图.pdf")
	if err := h.driver.QueueSaveFile(target, nil); err != nil {
		t.Fatal(err)
	}
	h.clickNamed(h.shared("ui.save"))
	h.settleChain()
	pdf, err := os.ReadFile(target)
	if err != nil || !bytes.HasPrefix(pdf, []byte("%PDF-")) || bytes.Contains(pdf, []byte("/Subtype /Image")) || s.plotExport != nil {
		t.Fatalf("failed to save a vector PDF: %v, %d bytes, %v", err, len(pdf), noticeTexts(a))
	}
}
