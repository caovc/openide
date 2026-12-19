package workbench

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image"
	"image/png"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/rnotebook"
)

func notebookOutputImage(t *testing.T, w, h int) rnotebook.Output {
	t.Helper()
	var pngBytes bytes.Buffer
	if err := png.Encode(&pngBytes, image.NewRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return rnotebook.Output{PNG: base64.StdEncoding.EncodeToString(pngBytes.Bytes())}
}

func TestScienceNotebookOutputSelection(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	var v scienceCellOutput
	first := notebookOutputImage(t, 24, 16)
	second := notebookOutputImage(t, 840, 490)
	v.setNotebookOutputs(a.language(), []rnotebook.Output{{PNG: first.PNG, Text: "Petal width"}})
	if !v.showPlot || v.result != "Petal width\n" || v.plotCount() != 1 || v.thumbnail != nil {
		t.Fatal("a mixed output must open on its image and keep its plain text alternative")
	}
	v.setNotebookOutputs(a.language(), []rnotebook.Output{first, second})
	if !v.hasOutput() || len(v.plots) > 0 || v.plotCount() != 2 || v.index != 1 || !v.showPlot ||
		v.result != "" || v.thumbnail != nil || v.loading != nil {
		t.Fatal("image selection decoded eagerly or became a file path")
	}
	// Replace the selection before applying the first completion.
	a.scienceCellCanvas(p, &v)
	v.selectPlot(0)
	h.settleChain()
	if v.thumbnail != nil {
		t.Fatal("a stale image replaced the current selection")
	}
	a.scienceCellCanvas(p, &v)
	h.settleChain()
	if v.thumbnail == nil || v.thumbnail.state != canvasReady || v.thumbnail.bitmap.Width != 24 || len(p.science.plotPaths) != 0 {
		t.Fatal("a saved PNG was not confined to the selected cell")
	}
	texture, version := v.thumbnail.bitmap.ID, v.thumbnail.bitmap.Version
	v.selectPlot(1)
	a.scienceCellCanvas(p, &v)
	h.settleChain()
	if v.thumbnail == nil || v.thumbnail.state != canvasReady ||
		v.thumbnail.bitmap.Width != 560 || v.thumbnail.bitmap.Height != 327 ||
		v.thumbnail.bitmap.ID != texture || v.thumbnail.bitmap.Version == version {
		t.Fatal("selected PNG did not replace the prior texture at its original aspect ratio")
	}
	v.setNotebookOutputs(a.language(), []rnotebook.Output{{PNG: "file:///invalid.png"}})
	a.scienceCellCanvas(p, &v)
	h.settleChain()
	if v.thumbnail == nil || v.thumbnail.state != canvasFailed || len(p.science.plotPaths) != 0 {
		t.Fatal("invalid embedded image escaped the inline failure state")
	}
	v.clear()
	if v.hasOutput() || v.notebook != nil || v.thumbnail != nil {
		t.Fatal("cleared cell retained an image")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := scienceNotebookBitmap(ctx, first, 1); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled decodes must stop before allocating an image: %v", err)
	}
}

func TestScienceNotebookOutputText(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	var v scienceCellOutput
	v.setNotebookOutputs(h.app.language(), []rnotebook.Output{
		{Text: strings.Repeat("花", rnotebook.MaxText/3)},
		{Unsupported: true},
		notebookOutputImage(t, 5, 4),
		{Error: true, Text: "\x1b]8;;file:///bad-link\x07bad group\x1b]8;;\x07\x1b[0m\n"},
	})
	if !v.hasOutput() || v.showPlot || v.plotCount() != 1 || !v.notebook.failed ||
		!strings.HasPrefix(v.result, h.shared("desktop.science.truncated")) || !utf8.ValidString(v.result) ||
		!strings.Contains(v.result, h.shared("desktop.science.notebookOutput.unsupported")) ||
		!strings.Contains(v.result, h.shared("desktop.science.notebookOutput.error")) ||
		strings.Contains(v.result, "bad-link") || !strings.HasSuffix(v.result, "bad group\n") {
		t.Fatalf("lost cell error or invalid text, total %d bytes", len(v.result))
	}
	v.setNotebookOutputs(h.app.language(), []rnotebook.Output{{Text: "new output"}})
	if v.result != "new output\n" || v.plotCount() != 0 || v.notebook.failed {
		t.Fatal("switching cells retained old output")
	}
	v.setNotebookOutputs(h.app.language(), nil)
	if v.hasOutput() {
		t.Fatal("empty output retained the previous cell")
	}
}
