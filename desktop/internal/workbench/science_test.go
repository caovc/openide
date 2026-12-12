package workbench

import (
	"os"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/1lck/Lithe-IDEA/desktop/internal/core"
	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestScienceTranscriptBound(t *testing.T) {
	text := "old\n"
	scienceAppend(&text, strings.Repeat("数据", 250000), "…")
	if len(text) > 1<<20+4 || !strings.HasPrefix(text, "…\n") || !utf8.ValidString(text) {
		t.Fatalf("bad transcript boundary at %d bytes", len(text))
	}
}

func TestScienceProjectSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 runs an actual local R session")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	s := &p.science
	t.Cleanup(func() { a.closeScience(p) })
	const program = "cars <- subset(mtcars, cyl == 4)\nprint(nrow(cars))\n"
	d := openAgentContextFile(t, h, "analysis.R", program)
	a.focusDocument(d.id)
	h.settleChain()
	awaitDocumentState(t, h, func() bool { return d.view.Owns(h.driver.Snapshot().Focused) })
	d.view.SetSelection(0, 0)
	if err := h.driver.Key(gfx.KeyEnter, ui.Primary); err != nil {
		t.Fatal(err)
	}
	h.settleChain()
	if s.client == nil || s.busy || len(s.objects) != 1 || s.objects[0].Name != "cars" || !a.chrome.isOpen(catalogIndex[itemScience]) {
		t.Fatalf("session did not start, console=%q log=%q", s.console, s.log)
	}
	if line, _ := d.view.Caret(); line != 1 {
		t.Fatalf("caret at %d", line)
	}
	if err := h.driver.Key(gfx.KeyEnter, ui.Primary); err != nil {
		t.Fatal(err)
	}
	h.settleChain()
	if !strings.Contains(s.console, "[1] 11") {
		t.Fatalf("second line did not use the same interpreter: %s", s.console)
	}
	send := func(req datasession.Request) {
		t.Helper()
		a.sendScience(p, req)
		h.settleChain()
		if s.busy || s.client == nil || strings.Contains(s.console, "! ") {
			t.Fatalf("%s failed: %s // %s", req.Op, s.console, s.log)
		}
	}
	send(datasession.Request{Op: "table", Name: "cars", Limit: 3})
	if !p.scienceTableOpen() || s.tables.recent == nil || s.tables.recent.page.Total != 11 || len(s.tables.recent.page.Rows) != 3 || s.tables.recent.grid.page != s.tables.recent.page {
		t.Fatal("table was not shown")
	}
	send(datasession.Request{Op: "help", Query: "mean"})
	if !a.chrome.isOpen(catalogIndex[itemScienceHelp]) || !strings.Contains(s.help, "mean") {
		t.Fatal("missing help")
	}
	send(datasession.Request{Op: "packages"})
	if len(s.packages) == 0 {
		t.Fatal("no packages")
	}
	send(datasession.Request{Op: "execute", Code: "plot(cars$wt, cars$mpg)"})
	if !a.chrome.isOpen(catalogIndex[itemSciencePlots]) || s.plotCanvas == nil || s.plotCanvas.state != canvasReady {
		t.Fatal("missing plot")
	}
	send(datasession.Request{Op: "execute", Code: "DT::datatable(cars)"})
	if !a.chrome.isOpen(catalogIndex[itemScienceViewer]) || s.widgetPreview == nil {
		t.Fatal("missing widget")
	}
	a.applyProjectTrust(p, false)
	if s.client != nil || s.tables.recent != nil || len(s.objects) != 0 || s.widgetPreview != nil || s.plotCanvas != nil {
		t.Fatal("revoked workspace retained session")
	}
}
