package workbench

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// Use a simple unbounded join as an oracle. Production must retain only
// the tail and copy it just once, including when the cut is in a rune.
func TestScienceTranscriptByteBudget(t *testing.T) {
	const omitted = "已省略较早的输出"
	assert := func(previous, added string) {
		t.Helper()
		actual, want := previous, previous
		scienceAppend(&actual, added, omitted)
		if added != "" {
			want += added
			if !strings.HasSuffix(want, "\n") {
				want += "\n"
			}
			if len(want) > scienceTranscriptBytes {
				tail := want[len(want)-scienceTranscriptBytes:]
				for !utf8.RuneStart(tail[0]) {
					tail = tail[1:]
				}
				want = omitted + "\n" + tail
			}
		}
		if actual != want || !utf8.ValidString(actual) {
			t.Fatalf("invalid tail at old=%d added=%d, got %d, want %d", len(previous), len(added), len(actual), len(want))
		}
	}
	assert("test\n", "")
	assert("", "\n")
	assert("abc\n", strings.Repeat("a", scienceTranscriptBytes-5))
	for _, symbol := range []string{"🧪", "字", "é", "x"} {
		for n := 0; n < len(symbol); n++ {
			tail := strings.Repeat("a", scienceTranscriptBytes-len(symbol)+n-1)
			assert(symbol+"\n", tail)
			assert("saved\n", symbol+tail)
			assert("saved\n", symbol+tail+"\n")
		}
	}
	value := ""
	for i := 0; i < 8; i++ {
		chunk := strings.Repeat("跨行\tR 🧪\n\n", 18000)
		assert(value, chunk)
		scienceAppend(&value, chunk, omitted)
	}
	if strings.Count(value, omitted) != 1 {
		t.Fatal("duplicated the omission indicator")
	}
}

func TestScienceTranscriptMixedScroll(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	out := &s.panels.console
	omitted := h.shared("desktop.science.truncated")
	batch := strings.Repeat("中文 🧪\n\n", 11000)
	for range 4 {
		scienceAppend(&s.console, batch, omitted)
	}
	out.view.ScrollTo(20)
	h.redraw()
	h.settleChain()
	top, end := out.view.Visible()
	if top == 0 || end == len(out.lines) || out.lines[0] != "中文 🧪" || out.lines[1] != "" {
		t.Fatalf("invalid initial viewport %d..%d", top, end)
	}
	// A live snapshot can arrive while the user is inspecting earlier output.
	s.live = &scienceRExecution{}
	s.live.show(s, strings.Repeat("长🧪", 23000), omitted)
	h.redraw()
	h.settleChain()
	if first, _ := out.view.Visible(); first != top || out.widest < 23000 || strings.Contains(s.console, "长") {
		t.Fatalf("stream moved viewport to %d or changed committed text", first)
	}
	out.view.ScrollToEnd()
	h.redraw()
	h.settleChain()
	if _, last := out.view.Visible(); last != len(out.lines) {
		t.Fatalf("follow did not resume: %d of %d", last, len(out.lines))
	}
	s.live = nil
	for range 5 {
		scienceAppend(&s.console, batch, omitted)
	}
	h.redraw()
	h.settleChain()
	if _, last := out.view.Visible(); last != len(out.lines) || len(out.lines) == 0 || out.lines[0] != omitted || !utf8.ValidString(out.source) {
		t.Fatalf("lost omitted marker, UTF-8 boundary or follow after rollover: %d of %d", last, len(out.lines))
	}
	out.view.Selection.SelectAll(out.lines)
	snapshot := out.findSnapshot()
	s.clearConsole()
	h.redraw()
	if out.source != "" || out.lines != nil || out.view.Selection.Has(out.lines) || len(snapshot.lines) == 0 || snapshot.lines[0] != omitted {
		t.Fatal("clearing retained stale rows or invalidated the background search snapshot")
	}
}

func TestScienceTranscriptEcho(t *testing.T) {
	const omitted = "已省略较早的输出"
	for _, input := range []string{"", "\n", "1+1", "'你好'\r\n\n'🧪'\n", strings.Repeat("a <- 42L\n", 400000), strings.Repeat("列🧪", 160000), strings.Repeat("\n", scienceTranscriptBytes)} {
		for _, previous := range []string{"", strings.Repeat("答复\n", 149796)} {
			want, got := previous, previous
			scienceAppend(&want, "> "+strings.ReplaceAll(input, "\n", "\n+ "), omitted)
			scienceAppendEcho(&got, input, omitted)
			if got != want || !utf8.ValidString(got) {
				t.Fatalf("script echo mismatch at old=%d script=%d got=%d want=%d", len(previous), len(input), len(got), len(want))
			}
		}
	}
}

func BenchmarkScienceTranscript(b *testing.B) {
	for _, test := range []struct{ name, before, added string }{
		{"AppendSmall", strings.Repeat("line\n", 4000), "[1] 42"},
		{"ShortRows", "", strings.Repeat("x\n", 131072)},
		{"LongRow", "", strings.Repeat("长🧪", 37000)},
		{"Truncate", strings.Repeat("old\n", 260000), strings.Repeat("中文 🧪\n\n", 19000)},
		{"LargeEcho", "", strings.Repeat("print(letters)\n", 235000)},
	} {
		b.Run(test.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				value := test.before
				var out scienceTranscript
				out.sync(value, "")
				if test.name == "LargeEcho" {
					scienceAppendEcho(&value, test.added, "Earlier output omitted")
				} else {
					scienceAppend(&value, test.added, "Earlier output omitted")
				}
				out.sync(value, "")
				if len(out.lines) == 0 {
					b.Fatal("missing transcript")
				}
			}
		})
	}
}
