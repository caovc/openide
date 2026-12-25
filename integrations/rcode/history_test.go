package rcode

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestHistoryText(t *testing.T) {
	data := "\ufeff  x <- c(\r\n  1, # )\r\n  2)\r\n\r\nprint(x)\nprint(x)\n# 注释\ntext <- \"一\n\n二\"\rnext_item <-\r 42L\nf("
	parsed, err := ParseHistory([]byte(data))
	want := []string{"  x <- c(\n  1, # )\n  2)", "print(x)", "# 注释", "text <- \"一\n\n二\"", "next_item <-\n 42L", "f("}
	if err != nil || !slices.Equal(parsed.Commands, want) || parsed.Oversize != 0 || parsed.Earlier != 0 {
		t.Fatalf("history=%+v err=%v", parsed, err)
	}
	saved, err := EncodeHistory(want)
	if err != nil || string(saved) != strings.Join(want, "\n")+"\n" {
		t.Fatalf("unexpected plain text: %q, %v", saved, err)
	}
	again, err := ParseHistory(saved)
	if err != nil || !slices.Equal(again.Commands, want) {
		t.Fatal("round trip changed commands")
	}
}

func TestHistoryLimits(t *testing.T) {
	var data strings.Builder
	for i := 0; i < 245; i++ {
		fmt.Fprintf(&data, "value <- %d\n", i)
	}
	data.WriteString("fn(\n" + strings.Repeat("a", MaxHistoryCommand) + "\n)\n")
	data.WriteString(strings.Repeat("a", MaxHistoryCommand))
	parsed, err := ParseHistory([]byte(data.String()))
	if err != nil || len(parsed.Commands) != MaxHistoryEntries || parsed.Earlier != 146 || parsed.Oversize != 1 ||
		parsed.Commands[0] != "value <- 146" || parsed.Commands[98] != "value <- 244" || len(parsed.Commands[99]) != MaxHistoryCommand {
		t.Fatal("incorrect history rollover or oversized command split")
	}
	for _, val := range []string{"x\n\x80", "\x00", "a\x1b[0m", "\x01", "\u007f", "\u0085", strings.Repeat(" ", MaxHistoryFile+1)} {
		if result, err := ParseHistory([]byte(val)); !errors.Is(err, ErrHistoryText) || len(result.Commands) > 0 {
			t.Fatal("invalid input accepted")
		}
	}
	for _, val := range [][]string{nil, {"x\n\x80"}, {"\x00"}, {"\x01"}, {"\x1b"}, {"\u007f"}, {strings.Repeat("t", MaxHistoryCommand+1)}, make([]string, MaxHistoryEntries+1), {" "}} {
		if out, err := EncodeHistory(val); !errors.Is(err, ErrHistoryText) || len(out) > 0 {
			t.Fatal("invalid commands written")
		}
	}
	if out, err := EncodeHistory([]string{"a()\n", "b()"}); err != nil || string(out) != "a()\nb()\n" {
		t.Fatal("extra blank lines")
	}
}
