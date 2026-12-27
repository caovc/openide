package workbench

import (
	"os"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
)

const widgetReport = "# Results\n\n```{r flowers}\nDT::datatable(head(iris,3))\n```\n\n```{r cars}\nDT::datatable(head(mtcars,4))\n```\n"

func exerciseChunkWidget(t *testing.T, h *harness, name string, shot func()) {
	t.Helper()
	opened := replaceOpenURL(t)
	a := h.app
	a.settings.DisableAutoSave = true
	p, d := openSyncDocumentText(t, h, a.project.root, name, widgetReport)
	s := &p.science
	t.Cleanup(func() { a.closeScience(p) })
	run := func(text string) {
		t.Helper()
		at := strings.Index(widgetReport, text)
		d.view.SetSelection(at, at)
		h.redraw()
		h.clickLabeled(h.shared("desktop.science.chunk.current"))
		h.settleChain()
	}
	run("iris")
	v := d.rChunks
	if v == nil || len(s.widgetPaths) != 1 || v.run != nil {
		t.Fatalf("missing first widget: %.800s", s.console)
	}
	first, ok := v.selectedRecord()
	if !ok || first.widget.path != s.widgetPaths[0] || !strings.HasPrefix(first.inlineNote(a.language()).Text, h.shared("desktop.science.chunkInline.widget")) {
		t.Fatal("chunk link or gutter hint missing")
	}
	run("mtcars")
	if len(s.widgetPaths) != 2 || s.widgetIndex != 1 || len(*opened) != 0 || d.dirty() {
		t.Fatal("second chunk rewrote the document, opened a browser or lost history")
	}
	before := s.console
	clickChunkOutput(h, scienceRChunkTitle(a.language(), 3, "flowers"))
	h.clickShared(notebookWidgetText + "show")
	h.settleChain()
	if s.widgetIndex != 0 || s.widgetPreview == nil || s.widgetPreview.path != first.widget.path || len(s.widgetPaths) != 2 || before != s.console || d.dirty() {
		t.Fatal("revisiting a widget must not rerun its chunk")
	}
	if shot != nil {
		shot()
	}
	h.clickShared(notebookWidgetText + "browser")
	h.settleChain()
	if len(*opened) != 1 || len(s.widgetBrowsers) != 1 || before != s.console {
		t.Fatal("missing explicit browser action")
	}
	a.setScienceWidget(p, "")
	h.redraw()
	h.settleChain()
	if _, _, ok := first.widget.lookup(p, d); ok || len(s.widgetBrowsers) != 0 {
		t.Fatal("clear retained the old widget")
	}
	for _, hit := range h.driver.Snapshot().Hits {
		if hit.Label == h.shared(notebookWidgetText+"browser") || hit.Label == h.shared(notebookWidgetText+"show") {
			t.Fatal("expired result kept a working button")
		}
	}
}

func TestScienceRChunkWidgetArk(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" || os.Getenv("OPENIDE_TEST_ARK_ADAPTER") == "" {
		t.Skip("requires Ark, R and DT")
	}
	for _, name := range []string{"flowers.Rmd", "flowers.qmd"} {
		t.Run(name, func(t *testing.T) {
			h, _ := scienceConsoleHarness(t)
			exerciseChunkWidget(t, h, name, nil)
		})
	}
}

func TestScienceRChunkWidgetStale(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a := h.app
	p, d := openSyncDocumentText(t, h, a.project.root, "late.Rmd", widgetReport)
	a.showScienceSessionProfile(p, &integrations.R)
	s := &p.science
	s.client = datasession.New(p.ctx, &integrations.R, p.root)
	t.Cleanup(func() { a.closeScience(p) })
	item := datasession.RChunk{Line: 3, EndLine: 5, Label: "flowers", Code: "DT::datatable(head(iris,3))"}
	req := datasession.Request{Op: "execute", Code: item.Code, ChunkToken: 12, ChunkDocument: d.id}
	v := &scienceRChunks{owner: s.client, documentID: d.id, generation: s.rGeneration, path: d.path, revision: d.view.Revision(), token: 13}
	d.rChunks = v
	v.run = &scienceRChunkRun{op: "execute", generation: s.rGeneration, snapshot: d.view.TextSnapshot(), chunks: []datasession.RChunk{item}}
	widget := scienceWidgetFixture(t, t.TempDir(), "widget-first")
	a.receiveScience(p, req, datasession.Response{OK: true, PreviousWidgets: []string{"before"}, Widget: widget}, nil)
	if len(s.widgetPaths) != 0 || len(v.history.items) != 0 || v.run == nil {
		t.Fatal("old execution published a widget")
	}
	req.ChunkToken = v.token
	a.receiveScience(p, req, datasession.Response{Error: "failed", PreviousWidgets: []string{"before"}, Widget: widget}, nil)
	if len(s.widgetPaths) != 0 || len(v.history.items) != 1 || v.history.items[0].widget.owner != nil {
		t.Fatal("failed chunk published a widget")
	}
}
