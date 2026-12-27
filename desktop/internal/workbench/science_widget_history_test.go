package workbench

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
)

func TestScienceWidgetConsoleRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("requires a real R session")
	}
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	fakePreviews(h)
	opened := replaceOpenURL(t)
	scienceHelpBrowserConsole(t, h, "cat('dt-support=',requireNamespace('DT',quietly=TRUE),';',sep='')")
	if !strings.Contains(s.console, "dt-support=TRUE;") {
		t.Skip("requires R package DT")
	}
	// Nested promises finish in evaluation order. A later visible value
	// should be the only selected page, with both earlier views reachable.
	scienceHelpBrowserConsole(t, h, "showTable <- function(key) DT::datatable(data.frame(k=key)); View({View(showTable('first-key')); showTable('second-key')}); showTable('last-key')")
	if len(s.widgetPaths) != 3 || s.widgetIndex != 2 || s.widgetPreview == nil || s.widgetPreview.path != s.widgetPaths[2] || !a.chrome.isOpen(catalogIndex[itemScienceViewer]) {
		t.Fatalf("expected three console widgets and last selected, got %d at %d, output %.280s", len(s.widgetPaths), s.widgetIndex, s.console)
	}
	for i, key := range []string{"first-key", "second-key", "last-key"} {
		data, large, err := readScienceWidget(s.widgetPaths[i])
		if err != nil || large || !bytes.Contains(data, []byte(key)) {
			t.Fatalf("invalid widget %d for %q: %v", i, key, err)
		}
	}
	h.clickLabeled(h.shared("desktop.science.viewer.previousWidget"))
	h.settleChain()
	if s.widgetIndex != 1 || s.widgetPreview.path != s.widgetPaths[1] || len(*opened) != 0 || len(s.widgetBrowsers) != 0 {
		t.Fatal("previous page should stay in the viewer")
	}
}

func TestScienceWidgetBatchHistory(t *testing.T) {
	var parked scienceViewers
	parked.recordWidgets([]string{"one", "two"}, "three", false)
	if parked.widgetPreview != nil || parked.widgetIndex != 2 {
		t.Fatal("an empty parked viewer must restore at the last page without loading it")
	}
	var v scienceViewers
	v.recordWidgets([]string{"one", "two"}, "three", true)
	if v.widgetIndex != 2 || len(v.widgetPaths) != 3 || v.widgetPreview == nil || v.widgetPreview.path != "three" {
		t.Fatal("a batch must select its last widget")
	}
	chosen := v.widgetPreview
	prev := make([]string, scienceWidgetLimit-2)
	for i := range prev {
		prev[i] = strconv.Itoa(i)
	}
	v.recordWidgets(prev, "more", false)
	clear(prev)
	if len(v.widgetPaths) != scienceWidgetLimit || v.widgetPaths[0] != "three" || v.widgetPaths[1] != "0" || v.widgetIndex != 0 || v.widgetPreview != chosen {
		t.Fatal("background batch changed a retained choice")
	}
	v.recordWidgets([]string{"penultimate"}, "last", false)
	if v.widgetPreview == nil || v.widgetPreview.path != "1" || v.widgetIndex != 0 || v.widgetPaths[scienceWidgetLimit-1] != "last" {
		t.Fatal("lost the oldest survivor or selected a background widget")
	}
}

func TestScienceWidgetHeldActions(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	fakePreviews(h)
	root := t.TempDir()
	first := scienceWidgetFixture(t, root, "first")
	second := scienceWidgetFixture(t, root, "second")
	third := scienceWidgetFixture(t, root, "third")
	last := scienceWidgetFixture(t, root, "last")
	h.open(root)
	a, p := h.app, h.app.project
	v := &p.science.scienceViewers
	opened := replaceOpenURL(t)
	v.recordWidgets([]string{first}, second, true)
	a.openToolWindow(itemScienceViewer)
	h.settleChain()
	held := func(bounds gfx.Rect, update func()) {
		t.Helper()
		at := center(bounds)
		if err := h.driver.Press(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
			t.Fatal(err)
		}
		update()
		h.redraw()
		h.settle()
		if err := h.driver.Release(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
			t.Fatal(err)
		}
		h.settleChain()
	}
	h.clickLabeled(h.shared("desktop.science.viewer.widgetHistory"))
	label := h.format("desktop.science.viewer.widgetPosition", map[string]string{"current": "1", "total": "2"})
	held(h.pageHit(label).Bounds, func() { v.recordWidgets([]string{third}, last, false) })
	if v.widgetHistoryOpen || v.widgetIndex != 1 || v.widgetPreview == nil || v.widgetPreview.path != second {
		t.Fatal("a background batch redirected a held history item")
	}
	held(h.hitLabeled(h.shared("desktop.science.browser")), func() { v.selectWidget(3) })
	if len(*opened) != 0 || len(v.widgetBrowsers) != 0 || v.widgetPreview == nil || v.widgetPreview.path != last {
		t.Fatal("a held button opened the replacement page in a browser")
	}
	h.clickLabeled(h.shared("desktop.science.viewer.previousWidget"))
	if v.widgetIndex != 2 || v.widgetPreview.path != third {
		t.Fatal("ordinary navigation no longer works")
	}
}

func TestScienceWidgetHistory(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	pages := fakePreviews(h)
	root := t.TempDir()
	first := scienceWidgetFixture(t, root, "first")
	last := scienceWidgetFixture(t, root, "last")
	h.open(root)
	a, p := h.app, h.app.project
	a.setScienceWidget(p, first)
	a.setScienceWidget(p, last)
	a.openToolWindow(itemScienceViewer)
	h.settleChain()
	check := func(want string) {
		t.Helper()
		h.settleChain()
		v := &p.science.scienceViewers
		if v.widgetPreview == nil || v.widgetPreview.path != want || v.widgetPreview.entry == nil || v.widgetPreview.entry.closed || len(v.widgetPaths) != 2 {
			t.Fatalf("viewer did not open %q", want)
		}
		for _, page := range (*pages)[:len(*pages)-1] {
			if !page.closed {
				t.Fatal("history retained an inactive page")
			}
		}
	}
	check(last)
	h.clickLabeled(h.shared("desktop.science.viewer.previousWidget"))
	check(first)
	h.clickLabeled(h.shared("desktop.science.viewer.nextWidget"))
	check(last)
	h.clickLabeled(h.shared("desktop.science.viewer.widgetHistory"))
	h.clickNamed(h.format("desktop.science.viewer.widgetPosition", map[string]string{"current": "1", "total": "2"}))
	check(first)
	page := (*pages)[len(*pages)-1]
	page.canGoBack, page.canGoForward = true, true
	a.invalidator.Invalidate()
	h.settleChain()
	h.clickLabeled(h.shared("desktop.htmlPreview.back"))
	h.clickLabeled(h.shared("desktop.htmlPreview.forward"))
	if page.backs != 1 || page.forwards != 1 || p.science.widgetPreview.path != first {
		t.Fatal("site navigation changed widget history")
	}
	h.clickLabeled(h.shared("desktop.science.viewer.widgetHistory"))
	h.clickNamed(h.shared("desktop.science.viewer.clearWidgets"))
	h.settleChain()
	if !page.closed || p.science.widgetPreview != nil || len(p.science.widgetPaths) != 0 {
		t.Fatal("clearing history left a live page")
	}
	if _, err := os.Stat(first); err != nil {
		t.Fatal(err)
	}
}

func TestScienceWidgetHistoryLimitsAndReports(t *testing.T) {
	a, p := &App{}, &project{}
	for i := 0; i < scienceWidgetLimit+4; i++ {
		a.setScienceWidget(p, strconv.Itoa(i))
	}
	v := &p.science.scienceViewers
	if len(v.widgetPaths) != scienceWidgetLimit || v.widgetPaths[0] != "4" || v.widgetIndex != scienceWidgetLimit-1 || v.widgetPreview.entry != nil {
		t.Fatal("widget history must retain only recent paths, loading none while hidden")
	}
	a.closeScience(p)
	p.science.provider = &integrations.SAS
	a.setScienceWidget(p, "report.html")
	if len(v.widgetPaths) != 0 || v.widgetPreview.path != "report.html" {
		t.Fatal("SAS report mixed with the widget trail")
	}
	a.setScienceWidget(p, "")
	if v.widgetPreview != nil {
		t.Fatal("a listing retained its previous report")
	}
}

type blockedWidgetSite struct {
	*testKernel
	first    string
	started  chan struct{}
	finished chan error
}

func (k *blockedWidgetSite) HTMLPreviewSite(ctx context.Context, path, root string) (core.HTMLPreviewSite, error) {
	if path != k.first {
		return k.testKernel.HTMLPreviewSite(ctx, path, root)
	}
	close(k.started)
	wait, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	<-wait.Done()
	k.finished <- wait.Err()
	return core.HTMLPreviewSite{}, wait.Err()
}

func TestScienceWidgetSwitchCancelsLoad(t *testing.T) {
	root := t.TempDir()
	first := scienceWidgetFixture(t, root, "first")
	last := scienceWidgetFixture(t, root, "last")
	k := &blockedWidgetSite{testKernel: &testKernel{Client: core.NewClient()}, first: first, started: make(chan struct{}), finished: make(chan error, 1)}
	h := newHarness(t, k)
	pages := fakePreviews(h)
	h.open(root)
	a, p := h.app, h.app.project
	a.setScienceWidget(p, first)
	a.scienceWidgetPage(p, p.science.widgetPreview)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	select {
	case <-k.started:
	case <-ctx.Done():
		t.Fatal("initial widget request did not start")
	}
	a.setScienceWidget(p, last)
	a.openToolWindow(itemScienceViewer)
	select {
	case err := <-k.finished:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("old widget request not cancelled: %v", err)
		}
	case <-ctx.Done():
		t.Fatal("old widget request continued after replacement")
	}
	h.settleChain()
	if len(*pages) != 1 || p.science.widgetPreview.path != last || p.science.widgetPreview.failed {
		t.Fatal("superseded widget reply replaced the new page")
	}
}

func TestScienceWidgetRetry(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	pages := fakePreviews(h)
	root := t.TempDir()
	path := scienceWidgetFixture(t, root, "retry")
	if err := os.Truncate(path, htmlPreviewMaxBytes+1); err != nil {
		t.Fatal(err)
	}
	h.open(root)
	a, p := h.app, h.app.project
	a.setScienceWidget(p, path)
	a.openToolWindow(itemScienceViewer)
	h.settleChain()
	if !p.science.widgetPreview.tooLarge || len(*pages) != 0 {
		t.Fatal("oversized widget was opened")
	}
	scienceWidgetFixture(t, root, "retry")
	h.clickLabeled(h.shared("desktop.htmlPreview.reload"))
	h.settleChain()
	if len(*pages) != 1 || (*pages)[0].closed || len(p.science.widgetPaths) != 1 {
		t.Fatal("reload did not recover the same widget")
	}
}
