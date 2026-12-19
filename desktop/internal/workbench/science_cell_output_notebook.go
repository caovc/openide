package workbench

import (
	"context"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/rnotebook"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/textview"
)

// A notebook's images are untrusted, immutable bytes in the document.
// They never enter the active console's plot history or the filesystem.
type scienceNotebookOutput struct {
	images []rnotebook.Output
	failed bool
}

func (v *scienceCellOutput) hasOutput() bool {
	return v.result != "" || v.plotCount() > 0
}

func (v *scienceCellOutput) plotCount() int {
	if v.notebook != nil {
		return len(v.notebook.images)
	}
	return len(v.plots)
}

// Remove CSI formatting and OSC sequences, including terminal hyperlinks.
var notebookOutputControls = regexp.MustCompile(`\x1b(?:\[[0-?]*[ -/]*[@-~]|][^\x07\x1b]*(?:\x07|\x1b\\))`)

// Only the selected cell is presented. The book still owns every output,
// including rich alternatives and bytes beyond the text display limit.
func (v *scienceCellOutput) setNotebookOutputs(lang i18n.Language, items []rnotebook.Output) {
	v.clear()
	if len(items) == 0 {
		return
	}
	n := &scienceNotebookOutput{}
	v.notebook = n
	v.output.view.ScrollTo(0)
	var parts []string
	appendText := func(s string) {
		if s != "" {
			parts = append(parts, s)
			if !strings.HasSuffix(s, "\n") {
				parts = append(parts, "\n")
			}
		}
	}
	for _, item := range items {
		if item.PNG != "" {
			n.images = append(n.images, rnotebook.Output{PNG: item.PNG})
		}
		if item.Unsupported {
			appendText(i18n.Shared(lang, "desktop.science.notebookOutput.unsupported"))
		}
		if item.Error {
			n.failed = true
			appendText("! " + i18n.Shared(lang, "desktop.science.notebookOutput.error"))
		}
		appendText(item.Text)
	}
	// Build the bounded tail once so a final error survives long streams.
	left := rnotebook.MaxText
	for i := len(parts) - 1; i >= 0; i-- {
		if n := len(parts[i]); n > left {
			at := n - left
			for at < n && !utf8.RuneStart(parts[i][at]) {
				at++
			}
			parts[i] = i18n.Shared(lang, "desktop.science.truncated") + "\n" + parts[i][at:]
			parts = parts[i:]
			break
		}
		left -= len(parts[i])
	}
	// This view has neither a terminal emulator nor location links.
	// Drop control characters before offering a plain-text selection.
	v.result = strings.Map(func(r rune) rune {
		if r != '\n' && r != '\t' && unicode.IsControl(r) {
			return -1
		}
		return r
	}, notebookOutputControls.ReplaceAllString(strings.Join(parts, ""), ""))
	if n.failed {
		v.output.view.ScrollToEnd()
	} else if len(n.images) > 0 {
		v.selectPlot(len(n.images) - 1)
	}
}

func scienceNotebookBitmap(ctx context.Context, output rnotebook.Output, texture uint64) (gfx.Bitmap, error) {
	if err := ctx.Err(); err != nil {
		return gfx.Bitmap{}, err
	}
	src, err := output.Image()
	if err != nil {
		return gfx.Bitmap{}, err
	}
	return scienceCellThumbnail(ctx, src, texture)
}

// The ordinary console menu recognizes file references. Saved notebook
// text gets a passive, selectable view with no link actions or web view.
func (a *App) scienceNotebookText(c ui.C, v *scienceCellOutput, label string) {
	out := &v.output
	out.sync(v.result, "")
	font := a.outputFont()
	spec := textview.Spec{
		Label: label, Source: out.lines, Revision: out.revision,
		Scroll: true, Font: font.textStyle(), LineHeight: font.lineHeight(c.Canvas()),
		PadX: 10, PadY: 6, Selection: a.terminalLook().Selection, Copy: a.copyConsoleText,
		Spans: a.scienceOutputSpans,
	}
	spec.Font.Color = a.colors.Text
	advance, _ := c.Canvas().MonoCellSize(spec.Font.Size, spec.Font.MonoFace)
	spec.ContentWidth = float32(out.widest)*advance + 2*spec.PadX + 8
	out.view.Declare(c.Part("output"), spec).FillWidth().Grow(1).MinHeight(0)
}
