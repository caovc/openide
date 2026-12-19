package workbench

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/editorview"
	"github.com/caovc/openide/integrations"
)

func TestSciencePlotSourceBoundaries(t *testing.T) {
	h, _ := scienceConsoleHarness(t)
	p := h.app.project
	const script = "# demo\nplot(1)\n"
	d := openAgentContextFile(t, h, "analysis/图形.R", script)
	loc := sciencePlotLocation(p, d, 2)
	if loc == nil || loc.Path != "analysis/图形.R" || loc.Line != 2 {
		t.Fatalf("saved location: %+v", loc)
	}
	snap := captureSciencePlotSource(p, loc)
	confirmed := snap.confirm()
	if confirmed == nil || confirmed.Version == "" {
		t.Fatal("a saved in-project script was not confirmed")
	}
	for _, path := range []string{"", "a.rmd", "a.Rproj", "a.R\n.R", "a\\b.R", "C:/other.R", "../other.R", "/outside.R", "a/../b.R", "a//b.R"} {
		if validSciencePlotLocation(datasession.PlotSource{Path: path, Line: 1}) {
			t.Errorf("accepted %q", path)
		}
	}
	if sciencePlotLocation(p, d, 0) != nil || sciencePlotLocation(p, d, 10000001) != nil || sciencePlotLocation(p, d, 10) != nil {
		t.Fatal("line outside the submitted document")
	}
	d.saving = true
	if sciencePlotLocation(p, d, 1) != nil {
		t.Fatal("in-flight save")
	}
	d.saving, d.conflicted = false, true
	if sciencePlotLocation(p, d, 1) != nil {
		t.Fatal("conflicted document")
	}
	d.conflicted = false
	if err := d.view.ApplyEdits([]editorview.TextEdit{{Text: "# unsaved\n"}}); err != nil {
		t.Fatal(err)
	}
	if sciencePlotLocation(p, d, 1) != nil || captureSciencePlotSource(p, loc) != nil {
		t.Fatal("dirty document")
	}
	if err := os.WriteFile(d.path, []byte("# demo\nplot(2)\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if snap.confirm() != nil {
		t.Fatal("captured saved text no longer matches disk")
	}
}

func TestSciencePlotSourceLinks(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	other := filepath.Join(outside, "plot.R")
	if err := os.WriteFile(other, []byte("plot(1)"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, link := range []struct{ target, name, path string }{
		{other, "link.R", "link.R"}, {outside, "sub", "sub/plot.R"},
	} {
		if err := os.Symlink(link.target, filepath.Join(root, link.name)); err != nil {
			t.Skipf("links unavailable: %v", err)
		}
		if raw := readSciencePlotSource(root, datasession.PlotSource{Path: link.path, Line: 1}); raw != nil {
			t.Fatalf("read %q through a link", link.path)
		}
	}
}

func TestSciencePlotSourceHistory(t *testing.T) {
	var v scienceViewers
	for i := 0; i < sciencePlotLimit+4; i++ {
		v.addPlots([]string{strconv.Itoa(i)}, &datasession.PlotSource{Path: "plot.R", Line: i + 1})
	}
	v.selectPlot(0)
	if got := v.selectedPlotSource("4"); got == nil || got.Line != 5 || len(v.plotSources) != sciencePlotLimit {
		t.Fatalf("plot history lost source alignment: %+v", got)
	}
	v.plotLookup = v.plotSources[0]
	v.removePlot()
	if got := v.selectedPlotSource("5"); got == nil || got.Line != 6 || v.plotLookup != nil {
		t.Fatal("removing a plot kept its source or lookup")
	}
	v.addPlots([]string{"new"}, nil)
	if v.selectedPlotSource("new") != nil {
		t.Fatal("a console plot inherited a script")
	}
	v.clearPlots()
	if v.plotSources != nil {
		t.Fatal("cleared plots retained sources")
	}
}

func TestSciencePlotSourceParked(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	defer a.closeScience(p)
	client := datasession.New(p.ctx, &integrations.R, p.root)
	s.client, s.busy = client, true
	if !a.addScienceRSession(p, "") {
		t.Fatal("could not park the drawing console")
	}
	a.addSciencePlots(p, []string{"same.png"})
	loc := &datasession.PlotSource{Path: "script.R", Line: 2, Version: "saved"}
	a.deliverScienceResult(p, client, datasession.Request{Op: "execute", PlotSource: loc}, datasession.Response{OK: true, Plots: []string{"same.png"}}, nil, nil)
	if len(s.plotPaths) != 1 || s.selectedPlotSource("same.png") != nil {
		t.Fatal("background submission changed a foreground plot")
	}
	if !a.switchScienceRSession(p, 0) || s.selectedPlotSource("same.png") != loc {
		t.Fatal("the drawing console lost its source")
	}
}

func TestSciencePlotSourceArk(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") == "" || os.Getenv("OPENIDE_TEST_ARK_ADAPTER") == "" {
		t.Skip("set OPENIDE_TEST_R and OPENIDE_TEST_ARK_ADAPTER")
	}
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	defer a.closeScience(p)
	const prefix = "# demo\n\n"
	const code = "cat('once', file='draws', append=TRUE); plot(1:4)"
	d := openAgentContextFile(t, h, "scripts/analysis.R", prefix+code+"\n")
	d.view.SetSelection(len(prefix), len(prefix)+len(code))
	a.runScience(p, d, false)
	awaitStateWithin(t, h, 30*time.Second, "R editor plot", func() bool { return !s.busy })
	h.settleChain()
	if len(s.plotPaths) != 1 {
		t.Fatalf("plots: %d, console %.380s", len(s.plotPaths), s.console)
	}
	png := s.plotPaths[0]
	loc := s.selectedPlotSource(png)
	if loc == nil || loc.Path != "scripts/analysis.R" || loc.Line != 3 || loc.Version == "" {
		t.Fatalf("script location: %+v", loc)
	}
	check := func() {
		t.Helper()
		h.settleChain()
		doc := a.selectedEditorDocument()
		if doc == nil || doc.path != d.path {
			t.Fatal("source action did not select the script")
		}
		if from, to := doc.view.SelectionOffsets(); from != len(prefix) || to != from {
			t.Fatalf("expected line 3, got selection %d..%d", from, to)
		}
	}
	other := openAgentContextFile(t, h, "second.R", "# other\n")
	a.openToolWindow(itemSciencePlots)
	h.settleChain()
	action := h.shared("desktop.science.plotSource.open")
	if h.controlNamed(action) {
		h.clickLabeled(action)
	} else {
		h.clickLabeled(h.shared("desktop.science.viewer.more"))
		h.clickNamed(action)
	}
	check()
	a.selectDocument(p, other.id)
	a.openSciencePlotSource(p, png)
	if s.plotLookup == nil {
		t.Fatal("lookup did not start")
	}
	s.selectPlot(0)
	h.settleChain()
	if a.selectedEditorDocument() != other {
		t.Fatal("a superseded lookup stole focus")
	}
	a.openSciencePlotSource(p, png)
	other.view.SetSelection(1, 3)
	h.settleChain()
	if a.selectedEditorDocument() != other {
		t.Fatal("a late reply displaced the latest editor selection")
	}
	a.closeDocument(p, d.id)
	h.settleChain()
	if p.docs.byPath(d.path) != nil {
		t.Fatal("script remained open")
	}
	a.openSciencePlotSource(p, png)
	check()
	reopened := a.selectedEditorDocument()
	a.selectDocument(p, other.id)
	h.settleChain()
	a.settings.DisableAutoSave = true
	a.openSciencePlotSource(p, png)
	if err := reopened.view.ApplyEdits([]editorview.TextEdit{{Text: "# changed\n"}}); err != nil {
		t.Fatal(err)
	}
	h.settleChain()
	if a.selectedEditorDocument() != other {
		t.Fatal("lookup navigated across a revision change")
	}
	if !reopened.view.TextSnapshot().EqualBytes([]byte("# changed\n" + prefix + code + "\n")) {
		t.Fatal("a stale lookup replaced the latest text")
	}
	a.removeDocument(p, reopened)
	if err := os.WriteFile(d.path, []byte(prefix+"plot(2)\n"), 0600); err != nil {
		t.Fatal(err)
	}
	a.openSciencePlotSource(p, png)
	h.settleChain()
	if p.docs.byPath(d.path) != nil || a.selectedEditorDocument() != other {
		t.Fatal("reopened a modified script")
	}
	if err := os.Remove(d.path); err != nil {
		t.Fatal(err)
	}
	a.openSciencePlotSource(p, png)
	h.settleChain()
	if p.docs.byPath(d.path) != nil || s.plotLookup != nil || len(s.plotPaths) != 1 {
		t.Fatal("deleted script affected the plot")
	}
	if raw, err := os.ReadFile(filepath.Join(p.root, "draws")); err != nil || string(raw) != "once" {
		t.Fatalf("lookup replayed user code: %q, %v", raw, err)
	}
}
