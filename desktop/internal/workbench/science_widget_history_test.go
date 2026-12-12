package workbench

import (
	"context"
	"errors"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/1lck/Lithe-IDEA/desktop/internal/core"
	"github.com/caovc/openide/integrations"
)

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
