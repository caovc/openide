package scienceprefs

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestPreferencesJSON(t *testing.T) {
	if data, err := json.Marshal(Preferences{}); err != nil || string(data) != "{}" {
		t.Fatalf("default settings should be omitted: %s %v", data, err)
	}
	const saved = `{"rscript":"R path","sasExecutable":"SAS path","disableRConsoleSuggestions":true,"keepSASConsole":true}`
	var p Preferences
	if err := json.Unmarshal([]byte(saved), &p); err != nil {
		t.Fatal(err)
	}
	want := Preferences{Rscript: "R path", SASExecutable: "SAS path", DisableRConsoleSuggestions: true, KeepSASConsole: true}
	if p != want {
		t.Fatalf("lost interpreter or console preference: %+v", p)
	}
	data, err := json.Marshal(p)
	if err != nil || string(data) != saved {
		t.Fatalf("settings did not round-trip: %s %v", data, err)
	}
	const optOut = `{"disableRAutoStart":true}`
	var disabled Preferences
	if err := json.Unmarshal([]byte(optOut), &disabled); err != nil || disabled != (Preferences{DisableRAutoStart: true}) {
		t.Fatalf("automatic R startup opt-out was lost: %+v %v", disabled, err)
	}
	if data, err := json.Marshal(disabled); err != nil || string(data) != optOut {
		t.Fatalf("automatic R startup opt-out did not round-trip: %s %v", data, err)
	}
}

func TestValidateExecutable(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "local launcher.EXE")
	marker := filepath.Join(dir, "executed")
	t.Setenv("OPENIDE_LAUNCHER_MARKER", marker)
	if err := os.WriteFile(exe, []byte("#!/bin/sh\n: > \"$OPENIDE_LAUNCHER_MARKER\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"", exe} {
		if err := ValidateExecutable(path); err != nil {
			t.Fatalf("rejected %q: %v", path, err)
		}
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("validation ran the selected file: %v", err)
	}
	bad := filepath.Join(dir, "not-executable.cmd")
	if err := os.WriteFile(bad, nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{" ", "Rscript", "./local launcher.EXE", dir, filepath.Join(dir, "missing.exe"), bad, exe + " --vanilla"} {
		if ValidateExecutable(path) == nil {
			t.Fatalf("accepted %q", path)
		}
	}
	if runtime.GOOS != "windows" {
		link := filepath.Join(dir, "Rscript")
		if err := os.Symlink(exe, link); err != nil {
			t.Fatal(err)
		}
		if err := ValidateExecutable(link); err != nil {
			t.Fatalf("rejected linked interpreter: %v", err)
		}
	}
}
