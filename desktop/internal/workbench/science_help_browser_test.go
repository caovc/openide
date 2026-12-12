package workbench

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/vivaui/viva/gfx"
)

func scienceHelpBrowserPage(t *testing.T, h *harness, kind, pkg, topic string) *scienceHelpPage {
	t.Helper()
	h.settleChain()
	s := &h.app.project.science
	page := s.panels.docs.scienceHelpPage
	if s.busy || s.client == nil || page == nil || page.document == nil || !h.app.chrome.isOpen(catalogIndex[itemScienceHelp]) {
		t.Fatalf("R help did not open %s %s::%s, busy=%v, log=%q, console=%q", kind, pkg, topic, s.busy, s.log, s.console)
	}
	doc := page.document
	if doc.Kind != kind || doc.Package != pkg || doc.Topic != topic || page.text != s.help {
		t.Fatalf("wanted %s %s::%s, got %s %s::%s", kind, pkg, topic, doc.Kind, doc.Package, doc.Topic)
	}
	return page
}

func scienceHelpBrowserStats(t *testing.T, h *harness) *scienceHelpPage {
	t.Helper()
	a, p := h.app, h.app.project
	s := &p.science
	v := &s.panels.packages
	v.query = "stats"
	a.selectScienceTool(p, itemSciencePackages)
	h.redraw()
	h.settleChain()
	// More than one installed package can contain "stats". Select the
	// documentation button inside that package's own visible list row.
	idx := slices.IndexFunc(v.indices, func(i int) bool { return s.packages[i].Name == "stats" })
	if idx < 0 {
		t.Fatalf("no stats package in R index: %s", s.log)
	}
	v.list.ScrollIntoView(idx)
	h.redraw()
	h.settleChain()
	row := h.hit(v.list.RowID(idx))
	label := h.shared("desktop.science.panels.packageDocs")
	for _, hit := range h.driver.Snapshot().Hits {
		at := center(hit.Bounds)
		if !hit.IsLabel && !hit.Disabled && hit.Label == label && at.Y >= row.Y && at.Y < row.Bottom() {
			h.click(at)
			return scienceHelpBrowserPage(t, h, "package", "stats", "")
		}
	}
	t.Fatal("stats row has no documentation button")
	return nil
}

func scienceHelpBrowserConsole(t *testing.T, h *harness, code string) {
	t.Helper()
	a, p := h.app, h.app.project
	a.selectScienceTool(p, itemScience)
	h.redraw()
	h.settleChain()
	h.clickLabeled(h.shared("desktop.science.panels.input"))
	h.typeText(code)
	h.key(gfx.KeyEnter)
	h.settleChain()
	v := &p.science.panels
	if len(v.history) == 0 || v.history[len(v.history)-1] != code || v.prompt.Text() != "" {
		t.Fatalf("console failed to submit %q, draft=%q, history=%q", code, v.prompt.Text(), v.history)
	}
}

func TestScienceHelpBrowserR(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 runs a real local R session")
	}
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	a.layout.right, a.layout.rightLower = 448, 390
	s.packages = []datasession.Package{{Name: "stats"}}
	index := scienceHelpBrowserStats(t, h)
	client := s.client
	v := &index.indexState
	if index.document.Version == "" || len(v.rows) == 0 || !strings.Contains(index.text, "stats::lm\t") {
		t.Fatal("missing stats metadata or index")
	}
	h.clickLabeled(h.shared("desktop.science.helpIndex.filter"))
	h.typeText("stats::lm")
	h.settleChain()
	selected := slices.IndexFunc(v.matches, func(i int) bool { return v.rows[i].key == "stats::lm" })
	if selected < 0 || len(v.matches) >= len(v.rows) {
		t.Fatalf("could not filter the real stats index: %d matches", len(v.matches))
	}
	h.click(center(h.hit(v.list.RowID(selected))))
	topic := scienceHelpBrowserPage(t, h, "topic", "stats", "lm")
	if !h.controlNamed(h.shared("desktop.science.helpTopic.sections")) || !strings.Contains(s.help, "lm(formula") {
		t.Fatal("topic did not render structured navigation and its plain-text usage")
	}
	h.clickLabeled(h.shared("desktop.science.panels.back"))
	if scienceHelpBrowserPage(t, h, "package", "stats", "") != index ||
		v.search.Text() != "stats::lm" || v.list.Selected() != selected || !h.controlNamed("stats::lm") {
		t.Fatalf("back lost the filtered index or selected row: filter=%q, selected=%d", v.search.Text(), v.list.Selected())
	}
	h.clickLabeled(h.shared("desktop.science.docs.forward"))
	if scienceHelpBrowserPage(t, h, "topic", "stats", "lm") != topic || s.client != client || len(s.panels.history) != 0 {
		t.Fatal("history navigation reran the topic or executed console code")
	}

	scienceHelpBrowserConsole(t, h, "?mean")
	scienceHelpBrowserPage(t, h, "topic", "base", "mean")
	scienceHelpBrowserConsole(t, h, "??mean")
	hits := scienceHelpBrowserPage(t, h, "search", "", "mean")
	if len(hits.indexState.matches) == 0 || !strings.Contains(hits.text, "base::mean\t") {
		t.Fatal("console search omitted the base mean topic")
	}
	scienceHelpBrowserConsole(t, h, "help(package=stats)")
	current := scienceHelpBrowserPage(t, h, "package", "stats", "")
	before, log := len(s.panels.docs.back), s.log
	h.clickLabeled(h.shared("desktop.science.panels.topic"))
	h.typeText("openideMissingTopic76726")
	h.clickLabeled(h.shared("desktop.science.panels.lookup"))
	h.settleChain()
	if s.log == log || s.panels.docs.scienceHelpPage != current || s.help != current.text ||
		len(s.panels.docs.back) != before || s.client != client {
		t.Fatal("missing topic did not report an error and retain the last readable page")
	}
	scienceHelpBrowserConsole(t, h, "??openideMissingTopic76726")
	empty := scienceHelpBrowserPage(t, h, "search", "", "openideMissingTopic76726")
	if empty.text != "" || len(empty.indexState.rows) != 0 || !h.showsWrapped(h.shared("desktop.science.helpIndex.empty")) {
		t.Fatal("empty search still shows old help results or lacks an empty-state message")
	}
	h.clickLabeled(h.shared("desktop.science.panels.back"))
	if scienceHelpBrowserPage(t, h, "package", "stats", "") != current {
		t.Fatal("failed lookups must not add a history entry")
	}
}

func TestScienceHelpBrowserRForwardBranch(t *testing.T) {
	s := &scienceState{}
	page := func(pkg, topic, text string) datasession.Response {
		return datasession.Response{Help: text, Document: &datasession.HelpDocument{Kind: "topic", Package: pkg, Topic: topic}}
	}
	s.receiveHelp(datasession.Request{Op: "help", Query: "mean"}, page("base", "mean", "mean text"))
	s.receiveHelp(datasession.Request{Op: "help", Name: "stats", Query: "median"}, page("stats", "median", "median text"))
	docs := &s.panels.docs
	if len(docs.back) != 1 || len(docs.forward) != 0 || docs.scienceHelpPage.document.Topic != "median" {
		t.Fatalf("second topic did not replace the page, back=%d forward=%d", len(docs.back), len(docs.forward))
	}
	s.navigateHelp(false)
	if docs.scienceHelpPage.document.Topic != "mean" || len(docs.forward) != 1 || docs.forward[0].document.Topic != "median" {
		t.Fatal("back did not keep the newer topic as the forward page")
	}
	s.receiveHelp(datasession.Request{Op: "help", Query: "lm"}, page("stats", "lm", "lm text"))
	if len(docs.forward) != 0 || docs.scienceHelpPage.document.Topic != "lm" || docs.scienceHelpPage.text != "lm text" {
		t.Fatal("looking up a different topic kept the old forward branch")
	}
	if len(docs.back) == 0 || docs.back[len(docs.back)-1].document.Topic != "mean" {
		t.Fatal("the page shown before the new lookup was not kept behind it")
	}
	s.navigateHelp(true)
	if docs.scienceHelpPage.document.Topic != "lm" || len(s.panels.history) != 0 {
		t.Fatal("an empty forward branch moved the page or ran console code")
	}
}
