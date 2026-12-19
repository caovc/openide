package workbench

import (
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
)

func TestScienceNotebookOutputEditor(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	a.settings.DisableAutoSave = true
	a.applyProjectTrust(p, false)
	first, second := notebookOutputImage(t, 160, 96), notebookOutputImage(t, 256, 128)
	// Untrusted output can contain rich data in addition to a passive
	// alternative. Neither the source nor any embedded URL is a command.
	source := `{"nbformat":4,"nbformat_minor":5,
	"metadata":{"kernelspec":{"name":"ir","language":"R","display_name":"R"}},
	"cells":[{"cell_type":"code","metadata":{},"id":"sample","source":"stop('do not run')","execution_count":2,"outputs":[
	  {"output_type":"stream","name":"stdout","text":["saved text\n"]},
	  {"output_type":"display_data","data":{"text/html":"<a href='file:///bad'>open path</a>","text/plain":"figure caption","image/png":"` + first.PNG + `"},"metadata":{}},
	  {"output_type":"display_data","data":{"application/javascript":"unsupported script"},"metadata":{}},
	  {"output_type":"display_data","data":{"image/png":"broken"},"metadata":{}},
	  {"output_type":"display_data","data":{"image/png":"` + second.PNG + `"},"metadata":{}}
	]}]}`
	_, d := openSyncDocumentText(t, h, p.root, "saved.ipynb", source)
	h.settleChain()
	v := d.rNotebook
	// A PNG wins the initial display over text/plain in the same output.
	// Switching to text must keep the alternative and earlier stream output.
	if v == nil || !v.selected() || !v.output.showPlot || v.output.index != 2 ||
		v.output.thumbnail == nil || v.output.thumbnail.state != canvasReady ||
		v.output.thumbnail.bitmap.Width != 256 || h.controlNamed(h.shared("desktop.science.cell.open")) {
		t.Fatal("the untrusted notebook did not stay in its passive image viewer")
	}
	h.clickLabeled(h.shared("desktop.science.notebookOutput.previous"))
	h.settleChain()
	if v.output.thumbnail == nil || v.output.thumbnail.state != canvasFailed ||
		!h.showsWrapped(h.shared("desktop.science.notebookOutput.badImage")) {
		t.Fatal("the damaged PNG did not report a local error")
	}
	h.clickLabeled(h.shared("desktop.science.notebookOutput.previous"))
	h.settleChain()
	if v.output.thumbnail == nil || v.output.thumbnail.bitmap.Width != 160 {
		t.Fatal("a damaged PNG blocked the adjacent image")
	}
	h.clickLabeled(h.shared("desktop.science.notebookOutput.next"))
	h.clickLabeled(h.shared("desktop.science.notebookOutput.next"))
	h.clickLabeled(h.shared("desktop.science.cell.text"))
	if v.output.showPlot || v.output.index != 2 || !strings.Contains(v.output.result, "saved text\nfigure caption") ||
		!strings.Contains(v.output.result, h.shared("desktop.science.notebookOutput.unsupported")) ||
		strings.Contains(v.output.result, "unsupported script") || strings.Contains(v.output.result, "file:///") {
		t.Fatalf("unexpected passive text output: %q", v.output.result)
	}
	h.clickLabeled(h.shared("desktop.science.cell.collapse"))
	if !v.output.folded || d.dirty() || d.view.TextSnapshot().String() != source {
		t.Fatal("folding output changed the notebook")
	}
	if h.driver.Snapshot().Focused != v.fieldID {
		t.Error("folding output left keyboard focus outside the selected cell")
	}
	h.clickLabeled(h.shared("desktop.science.cell.expand"))
	h.clickLabeled(h.shared("desktop.science.notebookOutput.images"))
	h.settleChain()
	if v.output.thumbnail == nil || v.output.thumbnail.bitmap.Width != 256 || p.trust.asking ||
		p.trust.allowed() || p.science.client != nil || len(p.science.plotPaths) != 0 || v.run != nil {
		t.Fatal("browsing embedded images changed project trust, started R or changed session plots")
	}
	if h.driver.Snapshot().Focused != v.fieldID {
		t.Fatal("showing the saved image left keyboard focus outside the selected cell")
	}
}

const notebookFixedSummary = "width <- iris$Petal.Width\nplot(width)\nsummary(width)"

func savedNotebookException(t *testing.T) string {
	t.Helper()
	picture := notebookOutputImage(t, 192, 96)
	return `{"nbformat":4,"nbformat_minor":5,"metadata":{"kernelspec":{"name":"ir","language":"R","display_name":"R"}},
	"cells":[{"cell_type":"code","metadata":{},"id":"failed","source":"width <- iris$Petal.Width\nplot(width)\nsummary(petal_width)","execution_count":12,"outputs":[
		{"output_type":"display_data","data":{"image/png":"` + picture.PNG + `"},"metadata":{}},
		{"output_type":"error","ename":"Error","evalue":"object 'petal_width' not found","traceback":["\u001b[31mobject 'petal_width' not found\u001b[0m","1. summary(petal_width)"]}
	]}, {"cell_type":"code","metadata":{},"id":"neighbor","source":"mean(iris$Sepal.Length)","execution_count":7,"outputs":[
		{"output_type":"stream","name":"stdout","text":"[1] 5.843333\n"}
	]}]}`
}

func TestScienceNotebookOutputErrorAndEdit(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	a.settings.DisableAutoSave = true
	source := savedNotebookException(t)
	_, d := openSyncDocumentText(t, h, p.root, "error.ipynb", source)
	h.settleChain()
	v := d.rNotebook
	if v == nil || !v.selected() || v.output.showPlot || v.output.plotCount() != 1 ||
		!strings.Contains(v.output.result, "object 'petal_width' not found\n1. summary(petal_width)") || !strings.Contains(v.output.result, h.shared("desktop.science.notebookOutput.error")) {
		t.Fatal("the final exception did not take priority over the preceding image")
	}
	v.editor.SetText(notebookFixedSummary)
	if !a.flushNotebook(p, d, v) {
		t.Fatal("the editor rejected a source-only change")
	}
	h.redraw()
	if !d.dirty() || !h.showsWrapped(h.shared("desktop.science.cell.stale")) || !strings.Contains(v.output.result, "object 'petal_width' not found") {
		t.Fatal("editing the source silently replaced its saved traceback")
	}
	h.clickLabeled(h.shared("desktop.science.notebookOutput.images"))
	h.settleChain()
	if v.output.thumbnail == nil || v.output.thumbnail.bitmap.Width != 192 || !v.stale[0] {
		t.Fatal("switching to the saved image dismissed the stale marker")
	}
	a.editNotebook(p, d, v, notebookDown)
	h.settleChain()
	if !v.selected() || v.index != 1 || !v.stale[1] || v.stale[0] || !strings.Contains(v.output.result, "object 'petal_width' not found") {
		t.Fatal("the saved exception or stale marker followed the wrong cell")
	}
	a.editNotebook(p, d, v, notebookClear)
	h.settleChain()
	if !v.selected() || v.output.hasOutput() || v.stale[1] || v.book.Cells[1].Executed ||
		v.book.Cells[1].Source != notebookFixedSummary || v.book.Cells[0].Count != 7 ||
		!strings.Contains(d.view.TextSnapshot().String(), "[1] 5.843333") || p.science.client != nil {
		t.Fatal("clearing the moved output modified its source, neighbor or console")
	}
}
