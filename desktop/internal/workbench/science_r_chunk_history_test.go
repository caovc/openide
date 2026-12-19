package workbench

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/editorview"
)

func TestScienceRChunkHistoryLimits(t *testing.T) {
	var h scienceRChunkHistory
	for i := 1; i <= scienceRChunkRecordLimit+2; i++ {
		h.put(scienceRChunkRecord{line: i, label: "same", text: strconv.Itoa(i)})
	}
	if len(h.items) != scienceRChunkRecordLimit || !h.trimmed || h.items[0].line != 3 {
		t.Fatal("old entries were not released in execution order")
	}
	h.put(scienceRChunkRecord{line: 3, label: "same", text: "rerun"})
	if len(h.items) != scienceRChunkRecordLimit || h.items[0].line != 4 || h.items[len(h.items)-1].text != "rerun" {
		t.Fatal("running one fence replaced a different result with the same label")
	}
	chunk := strings.Repeat("x", scienceRChunkTextLimit/2+1)
	h.put(scienceRChunkRecord{line: 31, text: chunk})
	h.put(scienceRChunkRecord{line: 32, text: chunk})
	if len(h.items) != 1 || h.items[0].line != 32 {
		t.Fatal("old transcripts exceeded the per-document text limit")
	}
	paths := make([]string, sciencePlotLimit+1)
	paths[len(paths)-1] = "latest"
	h.put(scienceRChunkRecord{line: 33, plots: []string{"prior"}})
	h.put(scienceRChunkRecord{line: 34, plots: paths})
	paths[len(paths)-1] = "changed"
	if len(h.items) != 1 || len(h.items[0].plots) != sciencePlotLimit || h.items[0].plots[sciencePlotLimit-1] != "latest" {
		t.Fatal("history retained too many plot references or a mutable slice")
	}
}

func TestScienceRChunkHistoryTrimBatch(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	var v scienceRChunks
	v.beginChunkOutput(10)
	for _, line := range []int{1, 5} {
		paths := make([]string, sciencePlotLimit/2+1)
		for i := range paths {
			paths[i] = strconv.Itoa(line) + "-" + strconv.Itoa(i)
		}
		item := datasession.RChunk{Line: line, EndLine: line + 2, Code: "plot(1)"}
		h.app.storeScienceRChunkResult(&v, item, datasession.Response{OK: true, Output: "output-" + strconv.Itoa(line), Plots: paths})
	}
	selected, ok := v.selectedRecord()
	if !ok || selected.line != 5 || !v.history.trimmed || len(v.plots) != sciencePlotLimit/2+1 || len(v.plots) != len(selected.plots) ||
		strings.Contains(v.result, "output-1") || !strings.Contains(v.result, "output-5") || v.plots[0] != "5-0" {
		t.Fatalf("the panel mixed evicted results into the selected chunk: %v %q", v.plots, v.result)
	}
	v.clearChunkOutput(5, "omitted")
	if v.history.trimmed || v.result != "" || len(v.plots) != 0 {
		t.Fatal("clearing the final retained result left output or a truncation warning behind")
	}
}

const historyReport = "```{r}\n#| label: petals\nx <- c(2, 4, 6)\nplot(x)\n```\n\n" +
	"```{r check}\nstop('missing species')\n```\n\nEnd\n"

func clickChunkOutput(h *harness, title string) {
	h.t.Helper()
	h.clickLabeled(h.shared("desktop.science.chunkHistory.open"))
	h.clickNamed(title)
	h.settleChain()
}

func TestScienceRChunkHistoryEditor(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	h.app.settings.DisableAutoSave = true
	p, d := openSyncDocumentText(t, h, h.app.project.root, "flowers.qmd", historyReport)
	v := &scienceRChunks{generation: p.science.rGeneration, path: d.path, revision: d.view.Revision()}
	d.rChunks = v
	plot := filepath.Join(t.TempDir(), "petals.png")
	writePNG(t, plot, 260, 132)
	at := strings.Index(historyReport, "End")
	d.view.SetSelection(at, at)
	v.beginChunkOutput(11)
	h.app.storeScienceRChunkResult(v, datasession.RChunk{Line: 1, EndLine: 5, Code: "#| label: petals\nx <- c(2, 4, 6)\nplot(x)"}, datasession.Response{OK: true, Output: "[1] 4", Plots: []string{plot}})
	h.app.storeScienceRChunkResult(v, datasession.RChunk{Line: 7, EndLine: 9, Label: "check", Code: "stop('missing species')"}, datasession.Response{Error: "missing species"})
	h.redraw()
	if !strings.Contains(v.result, "[1] 4") || v.errorLine != 8 || v.showPlot || len(v.history.items) != 2 {
		t.Fatal("running several chunks lost combined results")
	}
	title := scienceRChunkTitle(h.app.language(), 1, "petals")
	clickChunkOutput(h, title)
	_, caret := d.view.SelectionOffsets()
	if !v.showPlot || v.thumbnail == nil || v.thumbnail.state != canvasReady || strings.Contains(v.result, "missing species") ||
		caret != strings.Index(historyReport, "x <-") || !d.view.Owns(h.driver.Snapshot().Focused) {
		t.Fatalf("selecting a plot lost the code location or editor focus: caret=%d text=%q focus=%v", caret, v.result, h.driver.Snapshot().Focused)
	}
	clickChunkOutput(h, h.shared("desktop.science.chunkHistory.batch"))
	if !strings.Contains(v.result, "missing species") || !strings.Contains(v.result, "[1] 4") || v.errorLine != 8 {
		t.Fatal("could not return to batch output")
	}
	at = strings.Index(historyReport, "stop(")
	d.view.SetSelection(at, at)
	h.redraw()
	if strings.Contains(v.result, "[1] 4") || !strings.Contains(v.result, "missing species") {
		t.Fatal("moving the caret to another block did not follow its output")
	}
	clickChunkOutput(h, h.format("desktop.science.chunkHistory.clearOne", map[string]string{"line": "7"}))
	if len(v.history.items) != 1 || v.errorLine != 0 || !v.showPlot || !strings.Contains(v.result, "[1] 4") {
		t.Fatal("clearing a single result discarded a different block")
	}
	// A stale line number is useful as a label only.
	if err := d.view.ApplyEdits([]editorview.TextEdit{{Text: "# New title\n"}}); err != nil {
		t.Fatal(err)
	}
	h.redraw()
	before, _ := d.view.SelectionOffsets()
	clickChunkOutput(h, title)
	after, _ := d.view.SelectionOffsets()
	if before != after || !h.showsWrapped(h.shared("desktop.science.cell.stale")) {
		t.Fatal("selecting stale output navigated a changed source")
	}
	clickChunkOutput(h, h.shared("desktop.science.chunkHistory.clearAll"))
	if len(v.history.items) != 0 || (v.result != "" || len(v.plots) != 0) || !d.dirty() || p.science.client != nil || p.science.console != "" {
		t.Fatal("clearing history unexpectedly changed the document or interpreter")
	}
}

func TestScienceRChunkHistoryRenderLog(t *testing.T) {
	var v scienceRChunks
	v.beginChunkOutput(11)
	item := scienceRChunkRecord{line: 1, end: 5, text: "first\n"}
	v.history.put(item)
	v.appendChunkOutput(item, "omitted")
	v.resetPanel()
	v.result, v.errorLine, v.renderLog, v.logOpen = "render failed\n", 8, true, true
	v.rememberRenderLog()
	if !v.showChunkOutput(1, "omitted") || v.renderLog || v.result != item.text || v.errorLine != 0 {
		t.Fatal("a render erased prior execution results")
	}
	if !v.showRenderLog() || v.result != "render failed\n" || v.errorLine != 8 || !v.logOpen {
		t.Fatal("a saved render error was mixed with chunk output")
	}
	v.clear()
	if v.showRenderLog() || v.showChunkOutput(1, "omitted") {
		t.Fatal("clear all retained private output")
	}
}

func TestScienceRChunkHistorySession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 checks chunk navigation with Ark")
	}
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	p, d := openSyncDocumentText(t, h, h.app.project.root, "flowers.Rmd", historyReport)
	t.Cleanup(func() { h.app.closeScience(p) })
	run := func(part string) {
		t.Helper()
		at := strings.Index(historyReport, part)
		d.view.SetSelection(at, at)
		h.redraw()
		h.clickLabeled(h.shared("desktop.science.chunk.current"))
		h.settleChain()
	}
	run("x <-")
	run("stop(")
	v := d.rChunks
	if v == nil || v.errorLine != 8 || len(v.history.items) != 2 || len(p.science.plotPaths) != 1 {
		t.Fatalf("the second block did not retain the first: %q", p.science.console)
	}
	before := p.science.console
	clickChunkOutput(h, scienceRChunkTitle(h.app.language(), 1, "petals"))
	if len(v.plots) != 1 || v.plots[0] != p.science.plotPaths[0] || v.thumbnail == nil || v.thumbnail.state != canvasReady || before != p.science.console {
		t.Fatal("viewing a prior plot reran code or loaded the wrong image")
	}
	run("plot(")
	if len(v.history.items) != 2 || len(p.science.plotPaths) != 2 || len(v.plots) != 1 || v.plots[0] != p.science.plotPaths[1] {
		t.Fatal("rerunning did not replace just this block's image")
	}
	clickChunkOutput(h, scienceRChunkTitle(h.app.language(), 7, "check"))
	if v.errorLine != 8 || !strings.Contains(v.result, "missing species") || len(v.plots) != 0 || d.dirty() {
		t.Fatal("a rerun hid an unrelated failed block")
	}
}
