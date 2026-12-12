package workbench

import (
	"context"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/1lck/Lithe-IDEA/desktop/internal/editor/syntax"
)

func TestScienceEchoSyntaxSurvivesOutput(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p, out := h.app, h.app.project, &s.panels.console
	const code = "标签 <- \"分析\"\nprint(42) # 说明"
	a.echoScienceCode(p, code, "")
	scienceAppend(&s.console, "> print(42)\n[1] 42", "")
	h.settleChain()
	out.sync(s.console, "")
	if out.code == nil || len(out.code.lines) != 2 || len(out.lines) != 4 {
		t.Fatalf("missing typed lines after output, got %+v %q", out.code, out.lines)
	}
	for row := range 2 {
		line := out.lines[row]
		spans := a.scienceCodeSpans(out.code, row, line, nil)
		if len(spans) < 2 || spans[0].From != 0 || spans[0].To != 2 || spans[0].Color != a.colors.Accent {
			t.Fatalf("missing prompt/grammar on line %d: %v", row, spans)
		}
		for _, span := range spans {
			if !utf8.ValidString(line[span.From:span.To]) {
				t.Fatalf("split UTF-8 character: %v", span)
			}
		}
	}
	if _, ok := out.code.lines[2]; ok {
		t.Fatal("console output that looks like a command was treated as input")
	}
	a.echoScienceCode(p, "message(99)", "")
	out.clear(&s.console)
	h.settleChain()
	if out.code != nil || out.source != "" {
		t.Fatal("stale async tokens reappeared after clear")
	}
}

func TestScienceCodeTokensBounded(t *testing.T) {
	registry := syntax.NewRegistry()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if scienceCodeTokens(ctx, registry, "r", "1") != nil ||
		scienceCodeTokens(t.Context(), registry, "r", strings.Repeat("a", 65537)) != nil ||
		scienceCodeTokens(t.Context(), registry, "r", strings.Repeat("\n", 2048)) != nil {
		t.Fatal("canceled or oversized input must not schedule parsing")
	}
}

func TestScienceConsolePromptHeight(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	v := &s.panels
	height := func(code string) float32 {
		v.prompt.SetText(code)
		h.redraw()
		h.settleChain()
		return h.hit(v.fieldID).Height
	}
	empty := height("")
	one := height("mean(iris$Sepal.Length)")
	two := height("x <- 1\nx")
	four := height("a\nb\nc\nd")
	if empty <= 0 || empty > 36 || empty != one || two <= one || four <= two || height("a\nb\nc\nd\ne") != four || height(strings.Repeat("x ", 1000)) != four || height("") != empty {
		t.Fatalf("expected a compact input growing to four visual rows, heights %.1f %.1f %.1f %.1f", empty, one, two, four)
	}
}
