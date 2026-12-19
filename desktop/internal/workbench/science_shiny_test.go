package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScienceShinyOrigin(t *testing.T) {
	for _, value := range []string{"http://127.0.0.1:5555", "http://127.0.0.1:80\n", "https://127.0.0.1:5555\n", "http://127.0.0.1:65536\n", "http://127.0.0.1:5678@other\n", "http://localhost:5123\n", "http://127.0.0.1:5123/?x\n"} {
		if scienceShinyOrigin("Listening on "+value) != "" {
			t.Fatal("unexpected accepted location", value)
		}
	}
	if got := scienceShinyOrigin("Starting…\nListening on http://127.0.0.1:5555\r\nmore"); got != "http://127.0.0.1:5555/" {
		t.Fatalf("origin %q", got)
	}
}

func TestScienceShinyScript(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"app.R", "notes.R", "ui.R", "server.R"} {
		if err := os.WriteFile(filepath.Join(root, name), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"../app.R", "notes.R", "server.R", "./app.R", "ui.R"} {
		if _, ok := scienceShinyCommand(root, name); ok {
			t.Fatalf("unexpected script %q", name)
		}
	}
	code, ok := scienceShinyCommand(root, "app.R")
	if !ok || !strings.Contains(code, "launch.browser = FALSE") || !strings.Contains(code, "127.0.0.1") {
		t.Fatal("unexpected command", code)
	}
	if err := os.Remove(filepath.Join(root, "app.R")); err != nil {
		t.Fatal(err)
	}
	if _, ok := scienceShinyCommand(root, "ui.R"); !ok {
		t.Fatal("two-file app was rejected")
	}
	if err := os.Symlink(filepath.Join(root, "notes.R"), filepath.Join(root, "app.R")); err == nil {
		if _, ok := scienceShinyCommand(root, "app.R"); ok {
			t.Fatal("accepted a linked script")
		}
	}
}

func TestScienceShinyPairNames(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "交互 app.R")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	write := func(name string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("ui.r")
	if _, ok := scienceShinyCommand(root, "交互 app.R/ui.r"); ok {
		t.Fatal("accepted a missing server file")
	}
	write("Server.R")
	if code, ok := scienceShinyCommand(root, "交互 app.R/ui.r"); !ok || !strings.Contains(code, "shiny::shinyAppDir(") {
		t.Fatal("mixed-case app was rejected", code)
	}
	if _, err := os.Stat(filepath.Join(dir, "UI.R")); os.IsNotExist(err) {
		write("UI.R")
		if _, ok := scienceShinyCommand(root, "交互 app.R/Server.R"); ok {
			t.Fatal("ambiguous pair was accepted")
		}
	}
}
