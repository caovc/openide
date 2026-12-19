package workbench

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/editorview"
)

const scienceCellExample = "---\ntitle: Flowers\noutput: html_document\n---\n\n" +
	"```{r petals}\nx <- c(2, 4, 6)\nprint(mean(x))\n" +
	"plot(x, type = 'b', col = 'steelblue', main = 'Petals')\n" +
	"barplot(x, col = 'steelblue', main = 'Petals')\n```\n"

func TestScienceCellOutputState(t *testing.T) {
	var v scienceCellOutput
	for i := 0; i < sciencePlotLimit+2; i++ {
		v.addPlots([]string{strconv.Itoa(i)})
	}
	if len(v.plots) != sciencePlotLimit || v.plots[0] != "2" || !v.showPlot || v.index != sciencePlotLimit-1 {
		t.Fatalf("unbounded or misdirected history: %v", v.plots)
	}
	v.selectPlot(0)
	v.selectPlot(-1)
	if v.index != 0 {
		t.Fatal("invalid plot index consumed")
	}
	v.result = "last\n"
	v.clear()
	if v.result != "" || v.plots != nil || v.showPlot || v.folded {
		t.Fatal("clear retained cell output")
	}
	path := filepath.Join(t.TempDir(), "large.png")
	writePNG(t, path, 1080, 720)
	bitmap, err := scienceCellBitmap(t.Context(), path, 123)
	if err != nil || bitmap.Width > scienceCellPlotWidth || bitmap.Height > scienceCellPlotHeight || bitmap.Width < 1 || bitmap.ID != 123 {
		t.Fatalf("unbounded plot texture %dx%d id=%d: %v", bitmap.Width, bitmap.Height, bitmap.ID, err)
	}
}

func TestScienceCellOutputEditor(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	h.app.settings.DisableAutoSave = true
	p, d := openSyncDocumentText(t, h, h.app.project.root, "report.Rmd", scienceCellExample)
	v := &scienceRChunks{path: d.path, generation: p.science.rGeneration, revision: d.view.Revision()}
	d.rChunks = v
	path1, path2 := filepath.Join(t.TempDir(), "first.png"), filepath.Join(t.TempDir(), "second.png")
	writePNG(t, path1, 280, 110)
	writePNG(t, path2, 320, 200)
	h.app.storeScienceRChunkResult(v, datasession.RChunk{Line: 6, EndLine: 11, Label: "petals"}, datasession.Response{OK: true, Output: "[1] 4", Plots: []string{path1, path2}})
	h.redraw()
	h.settleChain()
	if !v.showPlot || v.index != 1 || v.thumbnail == nil || v.thumbnail.state != canvasReady {
		t.Fatal("last plot was not rendered")
	}
	h.clickLabeled(h.shared("desktop.science.cell.previous"))
	if v.index != 0 || v.thumbnail == nil || v.thumbnail.bitmap.Width != 280 {
		t.Fatal("did not return to the first plot")
	}
	h.clickLabeled(h.shared("desktop.science.cell.next"))
	h.clickLabeled(h.shared("desktop.science.cell.text"))
	if v.showPlot || !strings.Contains(v.result, "[1] 4") {
		t.Fatal("switching views lost captured text")
	}
	h.clickLabeled(h.shared("desktop.science.cell.collapse"))
	if !v.folded || !d.view.Owns(h.driver.Snapshot().Focused) {
		t.Fatal("folding output moved focus away from the editor")
	}
	h.clickLabeled(h.shared("desktop.science.cell.expand"))
	h.clickLabeled(h.shared("desktop.science.cell.plots"))
	if err := d.view.ApplyEdits([]editorview.TextEdit{{Text: "# Revised\n"}}); err != nil {
		t.Fatal(err)
	}
	h.redraw()
	if !h.showsWrapped(h.shared("desktop.science.cell.stale")) || v.current(p, d) || len(v.plots) != 2 {
		t.Fatal("an edit hid or silently refreshed old results")
	}
	h.clickLabeled(h.shared("desktop.science.chunk.clear"))
	if v.result != "" || len(v.plots) != 0 || !d.dirty() || !d.view.Owns(h.driver.Snapshot().Focused) {
		t.Fatal("clear changed the editor or kept stale output")
	}
}

func TestScienceCellOutputSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 runs an R chart chunk")
	}
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	p, d := openSyncDocumentText(t, h, h.app.project.root, "flowers.Rmd", scienceCellExample)
	t.Cleanup(func() { h.app.closeScience(p) })
	at := strings.Index(scienceCellExample, "print(")
	d.view.SetSelection(at, at)
	h.redraw()
	for pass := range 2 {
		h.clickLabeled(h.shared("desktop.science.chunk.current"))
		h.settleChain()
		v := d.rChunks
		if v == nil {
			t.Fatalf("chart chunk pass %d did not start: %s", pass, p.science.console)
		}
		if !strings.Contains(v.result, "[1] 4") || len(v.plots) != 2 || v.thumbnail == nil || v.thumbnail.state != canvasReady {
			t.Fatalf("chart chunk pass %d: text=%q plots=%d thumbnail=%v", pass, v.result, len(v.plots), v.thumbnail != nil)
		}
		if got := h.driver.Snapshot().Focused; !d.view.Owns(got) {
			t.Fatalf("chart chunk pass %d lost editor focus: focused=%v editor=%v console=%v", pass, got, d.hit, p.science.panels.fieldID)
		}
		if pass == 0 {
			h.clickLabeled(h.shared("desktop.science.cell.collapse"))
		}
	}
	h.clickLabeled(h.shared("desktop.science.cell.previous"))
	h.clickLabeled(h.shared("desktop.science.cell.open"))
	if p.science.plotPaths[p.science.plotIndex] != d.rChunks.plots[0] {
		t.Fatal("plot selection and full view disagree")
	}
}

func TestScienceCellOutputPrompt(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" || os.Getenv("OPENIDE_TEST_ARK_ADAPTER") == "" {
		t.Skip("a real Ark session runs a document prompt")
	}
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	const source = "```{r ask}\nanswer <- readline('Group? ')\ncat('group-', answer, sep='')\nplot(1:3)\n```\n" +
		"```{r later}\nstop('must not run')\n```\nEnd\n"
	p, d := openSyncDocumentText(t, h, h.app.project.root, "groups.qmd", source)
	t.Cleanup(func() { h.app.closeScience(p) })
	s := &p.science
	at := strings.Index(source, "End")
	d.view.SetSelection(at, at)
	h.redraw()
	h.sendClick(center(h.hitLabeled(h.shared("desktop.science.chunk.above"))))
	awaitStateWithin(t, h, 45*time.Second, "document prompt", func() bool {
		return s.live != nil && s.live.input != nil || d.rChunks != nil && d.rChunks.run == nil && !s.busy
	})
	if s.live == nil || s.live.input == nil || s.client == nil || s.rActive != 1 {
		t.Fatalf("no prompt in the document's own console: %q", s.console)
	}
	client, input := s.client, s.live.input
	input.field.SetText("orchid")
	h.app.sendRInput(p, input)
	if !input.sending || !h.app.switchScienceRSession(p, 0) {
		t.Fatal("could not leave the document while its answer was in flight")
	}
	awaitStateWithin(t, h, 45*time.Second, "background output", func() bool {
		return d.rChunks != nil && d.rChunks.run == nil
	})
	h.redraw()
	h.settleChain()
	v := d.rChunks
	if !v.current(p, d) || v.ownsActive(p, d) || v.owner != client || !strings.Contains(v.result, "group-orchid") ||
		strings.Contains(v.result, "must not run") || len(v.plots) != 1 || v.thumbnail == nil || v.thumbnail.state != canvasReady ||
		len(s.plotPaths) != 0 || strings.Contains(s.console, "orchid") {
		t.Fatalf("a parked chunk changed the wrong console or advanced the batch: %q / %q", v.result, s.console)
	}
}
