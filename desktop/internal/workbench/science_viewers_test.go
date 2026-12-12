package workbench

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/webpreview"
)

func TestScienceViewersPlotLimit(t *testing.T) {
	a, p := &App{}, &project{}
	paths := make([]string, sciencePlotLimit+10)
	for i := range paths {
		paths[i] = strconv.Itoa(i) + ".png"
	}
	a.addSciencePlots(p, paths)
	if !slices.Equal(p.science.plotPaths, paths[10:]) {
		t.Fatal("lost recent plots from a long batch")
	}
	a.addSciencePlots(p, []string{"a.png", "b.png"})
	v := &p.science.scienceViewers
	if len(v.plotPaths) != sciencePlotLimit || v.plotPaths[0] != paths[12] || v.plotPaths[v.plotIndex] != "b.png" || v.plotCanvas != nil {
		t.Fatal("expected a bounded path history with the newest plot selected and no decoding offscreen")
	}
}

func TestScienceViewersPlotNavigation(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	output := t.TempDir()
	first, last := filepath.Join(output, "first.png"), filepath.Join(output, "last.png")
	writePNG(t, first, 500, 260)
	writePNG(t, last, 680, 340)
	p := h.app.project

	h.app.addSciencePlots(p, []string{first, last})
	h.app.openToolWindow(itemSciencePlots)
	v := &p.science.scienceViewers
	expect := func(width int) *imageCanvas {
		t.Helper()
		h.settleChain()
		h.await("science plot to be decoded", func() bool { return v.plotCanvas != nil && v.plotCanvas.state != canvasDecoding })
		h.settle()
		n := v.plotCanvas
		if n.state != canvasReady || n.bitmap.Width != width || n.view.Width <= 0 {
			t.Fatalf("expected width %d, got %d in %+v (state %d)", width, n.bitmap.Width, n.view, n.state)
		}
		return n
	}
	lastPlot := expect(680)
	initial := lastPlot.current()
	h.clickLabeled(h.shared("desktop.viewer.zoomIn"))
	if lastPlot.current() <= initial {
		t.Fatal("zoom did not increase the image scale")
	}
	h.clickLabeled(h.shared("desktop.science.previous"))
	firstPlot := expect(500)
	if firstPlot.scale != 0 || firstPlot.bitmap.Version == lastPlot.bitmap.Version {
		t.Fatal("a new plot must fit the available space and refresh its texture")
	}
	h.clickLabeled(h.shared("desktop.science.next"))
	expect(680)
	h.clickLabeled(h.shared("desktop.science.openPlot"))
	h.settleChain()
	if p.viewers.byPath(last) == nil {
		t.Fatal("did not open the selected plot in an editor tab")
	}
	h.clickLabeled(h.shared("desktop.science.discard"))
	if len(v.plotPaths) > 0 || v.plotCanvas != nil || p.viewers.byPath(last) == nil {
		t.Fatal("plot history and editor tabs should be independent")
	}
	if _, err := os.Stat(last); err != nil {
		t.Fatal(err)
	}
}

func scienceWidgetFixture(t *testing.T, root, name string) string {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Join(dir, "index_files"), 0700); err != nil {
		t.Fatal(err)
	}
	for file, text := range map[string]string{
		"index.html":           "<!doctype html><script src='index_files/chart.js'></script>",
		"index_files/chart.js": "window.chart = true",
	} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return filepath.Join(dir, "index.html")
}

func TestScienceViewersWidgetSite(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	pages := fakePreviews(h)
	root := t.TempDir()
	first := scienceWidgetFixture(t, root, "widget-1")
	next := scienceWidgetFixture(t, root, "widget-2")
	h.open(root)
	p := h.app.project

	h.app.setScienceWidget(p, first)
	h.app.openToolWindow(itemScienceViewer)
	h.settleChain()
	if len(*pages) != 1 {
		t.Fatalf("opened %d pages for one widget", len(*pages))
	}
	page := (*pages)[0]
	if page.config.Page != webpreview.SitePage || page.config.Address != "index.html" || page.config.Request == nil {
		t.Fatalf("wrong widget site %q: %q", page.config.Page, page.config.Address)
	}
	expected, err := os.ReadFile(first)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.documents) != 1 || string(page.documents[0]) != string(expected) || page.mimes[0] != "text/html; charset=utf-8" {
		t.Fatal("widget HTML did not reach the site document")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	for route, kind := range map[string]string{"index.html": "document", "index_files/chart.js": "file", "widget-2/index.html": "none"} {
		resource, err := page.config.Request(ctx, route)
		if err != nil || resource.Kind != kind {
			t.Fatalf("%s yielded %s (%v); expected %s", route, resource.Kind, err, kind)
		}
	}
	h.clickLabeled(h.shared("desktop.htmlPreview.reload"))
	if page.reloads != 1 {
		t.Fatal("reload was not delivered to the active widget")
	}
	h.app.setScienceWidget(p, next)
	h.app.invalidator.Invalidate()
	h.settleChain()
	if len(*pages) != 2 || !page.closed || (*pages)[1].closed {
		t.Fatal("replacing the widget must retire the first page")
	}
	h.app.closeScience(p)
	h.app.invalidator.Invalidate()
	h.settleChain()
	if !(*pages)[1].closed {
		t.Fatal("widget page survived a cleared session")
	}
}

func TestScienceViewersSASBrowser(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	path := scienceWidgetFixture(t, t.TempDir(), "widget")
	p := h.app.project

	seedSASLibrary(&p.science)
	h.app.ensureScienceLayout(p)
	h.app.receiveScience(p, datasession.Request{Op: "execute", Code: "proc print; run;"},
		datasession.Response{OK: true, Widget: path}, nil)
	h.settleChain()
	h.clickLabeled(h.shared("desktop.science.browser"))
	h.await("widget file sent to browser", func() bool {
		_, ok := h.driver.LastOpenedInBrowser()
		return ok || len(h.app.notifications.list) > 0
	})
	if got, ok := h.driver.LastOpenedInBrowser(); !ok || got != path {
		t.Fatalf("opened %q, expected %q, notices %v", got, path, noticeTexts(h.app))
	}
}

func TestScienceViewersLargeWidget(t *testing.T) {
	path := scienceWidgetFixture(t, t.TempDir(), "large")
	if err := os.Truncate(path, htmlPreviewMaxBytes+1); err != nil {
		t.Fatal(err)
	}
	data, large, err := readScienceWidget(path)
	if err != nil || !large || data != nil {
		t.Fatalf("embedded oversized HTML: %d bytes, large %v, error %v", len(data), large, err)
	}
}
