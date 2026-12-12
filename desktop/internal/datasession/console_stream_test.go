package datasession

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestConsolePreviewSnapshots(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	p := prepareConsolePreview(dir, 7)
	if p == nil || p.marker != "stream-7.txt" || p.poll(root) != "" {
		t.Fatal("expected an empty preview before R creates the sink")
	}
	const name = "console-0123abcDEF"
	if err := root.WriteFile(p.marker, []byte(name), 0600); err != nil {
		t.Fatal(err)
	}
	f, err := root.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	appendText := func(text, expected string) {
		t.Helper()
		if _, err := f.WriteString(text); err != nil {
			t.Fatal(err)
		}
		if got := p.poll(root); got != expected || !utf8.ValidString(got) {
			t.Fatalf("preview %.32q (%d bytes), want %.32q (%d bytes)", got, len(got), expected, len(expected))
		}
		if p.poll(root) != "" {
			t.Fatal("a stationary sink caused a duplicate update")
		}
	}
	appendText("start\x00\xe4", "start?")
	appendText("\xb8", "")
	appendText("\xad\xff", "start?中?")
	fill := strings.Repeat("x", maxLog-len(p.raw)-1)
	appendText(fill+"末"+strings.Repeat("y", maxLog), "start?中?"+fill)
	if len(p.raw) != 256<<10 {
		t.Fatal("preview exceeded the R console byte limit")
	}
}

func TestConsolePreviewRejectsUnsafeFiles(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	write := func(name, text string) {
		t.Helper()
		if err := root.WriteFile(name, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	check := func(marker string) {
		t.Helper()
		p := consolePreview{marker: marker}
		if p.poll(root) != "" || p.sink != nil {
			t.Fatal("preview read a non-regular, linked or unrelated file")
		}
	}
	write("private", "unrelated")
	write("console-123", "older output")
	for _, name := range []string{"", "private", "console-", "console-xyz", "console-123\n", "console-123/../private",
		"./console-123", filepath.Join(dir, "console-123"), "console-" + strings.Repeat("a", 121)} {
		write("stream-1.txt", name)
		check("stream-1.txt")
	}
	if err := root.Mkdir("console-456", 0700); err != nil {
		t.Fatal(err)
	}
	write("stream-1.txt", "console-456")
	check("stream-1.txt")
	check("console-456")
	p := &consolePreview{marker: "stream-1.txt"}
	write(p.marker, "console-123")
	if p.poll(root) != "older output" {
		t.Fatal("missing initial output")
	}
	if err := root.Rename("console-123", "old"); err != nil {
		t.Fatal(err)
	}
	write("console-123", "a different sink")
	if p.poll(root) != "" {
		t.Fatal("a replacement sink was spliced into this execution")
	}
	t.Run("symlinks", func(t *testing.T) {
		if err := os.Symlink("stream-1.txt", filepath.Join(dir, "stream-2.txt")); err != nil {
			t.Skipf("cannot create a symlink on this host: %v", err)
		}
		check("stream-2.txt")
		if err := os.Symlink("private", filepath.Join(dir, "console-789")); err != nil {
			t.Fatal(err)
		}
		write("stream-3.txt", "console-789")
		check("stream-3.txt")
	})
}
