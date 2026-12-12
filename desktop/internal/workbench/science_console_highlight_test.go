package workbench

import (
	"strings"
	"testing"

	"github.com/1lck/Lithe-IDEA/desktop/internal/editor/syntax"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/base"
	"github.com/vivaui/viva/gfx"
)

func TestScienceConsolePromptHighlight(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	v := &s.panels
	const draft = "x <- mean(12.5)"
	h.typeText("x <- ")
	h.typeText("mean(12.5)")
	h.settleChain()
	current := v.promptColors
	if current == nil || current.code != draft || current.language != "r" || current.paint == nil {
		t.Fatalf("missing latest draft tokens: %+v", current)
	}
	colors := map[gfx.Color]bool{}
	for _, label := range h.driver.Snapshot().Texts {
		if label.Value == draft {
			colors[label.Style.Color] = true
		}
	}
	if len(colors) < 2 || v.editor.Caret() != len(draft) || v.editor.String() != draft {
		t.Fatalf("colored prompt lost text geometry or its theme: %q %d %v", v.editor.String(), v.editor.Caret(), colors)
	}
	if err := h.driver.SelectText(5, 9); err != nil {
		t.Fatal(err)
	}
	h.redraw()
	if v.promptColors != current || v.editor.Selection().Start != 5 || v.editor.Selection().End != 9 {
		t.Fatal("selection changed the draft's syntax or byte range")
	}
	if err := h.driver.Compose("中文"); err != nil {
		t.Fatal(err)
	}
	h.redraw()
	if v.promptColors != nil || !v.editor.CompositionActive() {
		t.Fatal("syntax must yield to marked text")
	}
	h.key(gfx.KeyEnter)
	h.settleChain()
	if v.promptColors == nil || v.promptColors.code != "x <- 中文(12.5)" || s.client != nil {
		t.Fatal("committing the composition must resume coloring without submitting")
	}
	s.provider = &integrations.SAS
	v.prompt.SetText("/* heading\n continued */\nDATA patients; run;")
	h.redraw()
	h.settleChain()
	if v.promptColors == nil || v.promptColors.language != "sas" || v.promptColors.paint == nil {
		t.Fatal("switching languages kept the R grammar")
	}
	v.prompt.SetText(strings.Repeat("x", sciencePromptColorBytes+1))
	h.redraw()
	if v.promptColors != nil || len(v.prompt.Text()) != sciencePromptColorBytes+1 {
		t.Fatal("large input should remain editable without the syntax cache")
	}
}

func TestScienceConsolePromptWrappedTokens(t *testing.T) {
	h, _ := scienceConsoleHarness(t)
	a := h.app
	const preceding = "α <- 1\n\n"
	const prefix = "# 结果 "
	const wrapped = "中文"
	const code = preceding + prefix + wrapped
	comment := syntax.Intern("comment.line")
	ink := &scienceConsoleHighlight{
		code: code,
		tokens: sciencePromptTokens(code, [][]syntax.Token{
			{{Start: 0}, {Start: 6, Name: syntax.Intern("number")}}, nil, {{Name: comment}},
		}),
		layout: &base.TextareaLayout{
			Rows:    []gfx.TextRow{{}, {}, {Start: len(preceding)}, {Start: len(preceding + prefix)}},
			Content: gfx.Rect{Y: 23}, LineHeight: 20, Scroll: 40,
		},
	}
	var canvas gfx.Canvas
	bounds := gfx.Rect{Y: 43, Width: 110, Height: 20}
	style := gfx.TextStyle{Size: 13, Weight: gfx.WeightRegular, Color: a.theme.Foreground}
	ink.paintRow(a, &canvas, wrapped, bounds, style)
	selected := style
	selected.Color = gfx.RGB24(0x123456)
	ink.paintRow(a, &canvas, wrapped, bounds, selected)
	texts := canvas.Texts()
	if len(texts) != 2 || texts[0].Style.Color != a.scienceCodeColor(comment) || texts[1].Style.Color != selected.Color || texts[0].Bounds != texts[1].Bounds {
		t.Fatalf("wrapped continuation or selection changed: %+v", texts)
	}
}
