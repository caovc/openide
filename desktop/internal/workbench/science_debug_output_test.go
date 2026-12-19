package workbench

import (
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/integrations"
)

func TestDebugArkLogPointsArePlainText(t *testing.T) {
	s := &debugSession{adapterID: integrations.R.DebugAdapterID}
	const header = "```breakpoint \x1b]8;line=5;file:///tmp/hidden/work.R\a%E5%88%86%E6%9E%90%20file.R#5\x1b]8;;\a\n"
	const log = header + "iteration 6\n```\n"
	event := core.DebugEvent{Type: "output", Category: "stderr",
		Output: "before\n" + log + header + "iteration 8\nnext line\n```\nafter\n"}
	want := "before\n分析 file.R#5  iteration 6\n分析 file.R#5  iteration 8\nnext line\nafter\n"
	if got := s.displayedOutput(event); got != want {
		t.Fatalf("plain output = %q, want %q", got, want)
	}
	event.Output = strings.ReplaceAll(log, "\n", "\r\n")
	if got := s.displayedOutput(event); got != "分析 file.R#5  iteration 6\n" {
		t.Fatalf("CRLF log = %q", got)
	}
	// Decoding a percent escape in the visible label must never turn it
	// into a control sequence or a second console line.
	event.Output = strings.Replace(log, "%20", "%1B%0A", 1)
	if got := s.displayedOutput(event); strings.ContainsAny(got, "\a\x1b") || strings.Count(got, "\n") != 1 {
		t.Fatalf("unsafe label = %q", got)
	}
	for _, text := range []string{
		"regular text\n```breakpoint note\nexample\n```\n",
		header + "unfinished\n",
		strings.Replace(log, "line=5", "line=7", 1),
		strings.Replace(log, "file://", "https://", 1),
	} {
		event.Output = text
		if got := s.displayedOutput(event); got != text {
			t.Fatalf("rewrote unrelated or incomplete output %q as %q", text, got)
		}
	}
	event.Output, event.Category = log, "stdout"
	if s.displayedOutput(event) != log {
		t.Fatal("rewrote regular script output")
	}
	event.Category, s.adapterID = "stderr", "other"
	if s.displayedOutput(event) != log {
		t.Fatal("rewrote another adapter's output")
	}
}
