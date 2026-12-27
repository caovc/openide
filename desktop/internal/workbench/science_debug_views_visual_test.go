//go:build vivahead && lithevisual

package workbench

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
)

func runDebugView(t *testing.T, h *harness, wait func(string, func() bool), script string) {
	t.Helper()
	a, p := h.app, h.app.project
	s, d := &p.science, &p.debug
	client := s.client
	doc := openAgentContextFile(t, h, "view.R", script)
	wait("the R script", func() bool { return doc.sync.opened && a.canDebugCurrentRSession(p, doc) })
	a.debugCurrentRSession(p, doc)
	wait("the shared pause", func() bool { return d.currentRFrame() && !d.busyRLocals() && s.debugging == d.activeSession() })
	a.continueDebug(p)
	wait("the post-debug catalog", func() bool { return d.activeSession() == nil && !d.preparing && s.debugging == nil && !s.busy })
	if s.client != client || !s.rStarted {
		t.Fatal("View replaced the original session")
	}
}

// A local can have the same name as a global and change before leaving the
// function. Both the new preview and an earlier console preview must survive
// the synchronous refresh of the selected package tree.
func TestVisualScienceDebugRView(t *testing.T) {
	h, window, wait := scienceDebugConsoleHarness(t)
	a, p := h.app, h.app.project
	s := &p.science
	a.sendScience(p, datasession.Request{Op: "execute", Code: "View(head(iris, 2))"})
	wait("the original console preview", func() bool { return !s.busy && s.tables.recent != nil && s.tables.recent.page.PreviewID != "" })
	first := s.tables.recent
	original := first.page.PreviewID
	catalog := &s.panels.objects
	a.selectScienceEnvironment(p, "package:stats")
	wait("the selected package", func() bool {
		return !s.busy && catalog.environment == "package:stats" && len(catalog.packageObjects) > 0
	})
	runDebugView(t, h, wait, `demo <- data.frame(id=900L)
probe <- function() {
  demo <- data.frame(id=1:145, site=rep(c('上海','深圳','西安'),length.out=145))
  browser()
  View(demo)
  demo$id <- 0L
}
probe()
`)
	tab := s.tables.recent
	if tab == nil || tab == first || tab.page.Name != "demo" || tab.page.PreviewID == "" || tab.page.Total != 145 ||
		s.tables.open[tab.member] != tab || p.selectedScienceTable(p.docs.group) != tab || tab.pendingOpen ||
		tab.request.Op != "table" || tab.request.PreviewID != tab.page.PreviewID || tab.grid.stale || gridRefreshable(tab.page) {
		t.Fatal("the debugger did not open a pinned table for the function-local data frame")
	}
	wait("the preview editor", func() bool { return tab.grid.page == tab.page })
	if ids := s.tables.livePreviewIDs(); len(ids) != 2 || !slices.Contains(ids, original) || !slices.Contains(ids, tab.page.PreviewID) {
		t.Fatalf("the preview IDs no longer belong to the two editors: %v", ids)
	}
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-debug-view.png")); err != nil {
			t.Fatal(err)
		}
	}
	page := func(target *scienceTableTab, offset int) {
		t.Helper()
		before := target.page
		req := target.request
		req.Offset, req.Limit = offset, 2
		a.sendScienceTo(p, req, target)
		wait("the preview page", func() bool { return !s.busy })
		if target.page == before || target.page.PreviewID != before.PreviewID || target.page.Offset != offset || target.page.Total != before.Total {
			t.Fatal("the preview was lost or resolved a global instead")
		}
	}
	page(tab, 143)
	if rows := tab.page.Rows; len(rows) != 2 || len(rows[1]) < 1 || rows[1][0] == nil || *rows[1][0] != "145" {
		t.Fatal("paging followed the reassigned value after View()")
	}
	page(first, 1)
	if p.selectedScienceTable(p.docs.group) != tab {
		t.Fatal("a background page request stole focus")
	}
}

func TestVisualScienceDebugRViewWidget(t *testing.T) {
	h, _, wait := scienceDebugConsoleHarness(t)
	a, p := h.app, h.app.project
	s := &p.science
	a.sendScience(p, datasession.Request{Op: "execute", Code: "cat('has_dt=',requireNamespace('DT',quietly=TRUE),';',sep='')"})
	wait("the DT dependency check", func() bool { return !s.busy })
	if !strings.Contains(s.console, "has_dt=TRUE;") {
		t.Skip("requires R package DT")
	}
	a.selectScienceTool(p, itemScienceHelp)
	runDebugView(t, h, wait, "browser()\nView(DT::datatable(head(mtcars,2)))\nView(DT::datatable(head(iris,3)))\n")
	if !a.chrome.isOpen(catalogIndex[itemScienceViewer]) || s.widgetPreview == nil || len(s.widgetPaths) != 2 || s.widgetIndex != 1 || s.widgetPaths[1] != s.widgetPreview.path || len(s.widgetBrowsers) != 0 {
		t.Fatal("the last widget should open once in the IDE viewer only")
	}
	if first, large, err := readScienceWidget(s.widgetPaths[0]); err != nil || large || !bytes.Contains(first, []byte("mpg")) {
		t.Fatalf("missing earlier widget after detach: %v", err)
	}
	data, large, err := readScienceWidget(s.widgetPreview.path)
	if err != nil || large || !bytes.Contains(data, []byte("Sepal.Length")) || !bytes.Contains(data, []byte("html-widget")) {
		t.Fatalf("missing DT widget from the script: %v", err)
	}
}
