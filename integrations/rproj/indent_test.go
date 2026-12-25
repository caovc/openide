package rproj

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScriptIndent(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct {
		body, want       string
		adopted, badLine int
	}{
		{"UseSpacesForTab: Yes", "  ", 1, 0},
		{"UseSpacesForTab: No\nNumSpacesForTab: 5", "\t", 1, 0},
		{"UseSpacesForTab: NO\nNumSpacesForTab: -1", "\t", 1, 0},
		{"NumSpacesForTab: 3", "   ", 1, 0},
		{"NumSpacesForTab: 2\nUseSpacesForTab: yes\nNumSpacesForTab: 6\n\nNumSpacesForTab: 4", "      ", 2, 0},
		{"NumSpacesForTab: 64", strings.Repeat(" ", 64), 1, 0},
		{"UseSpacesForTab: false\nNumSpacesForTab: 4", "", 0, 1},
		{"UseSpacesForTab: Yes\nNumSpacesForTab: 65", "", 0, 2},
		{"NumSpacesForTab: \n\nNumSpacesForTab: 3", "", 0, 1},
		{"NumSpacesForTab: 03", "", 0, 1},
		{"NumSpacesForTab: +2", "", 0, 1},
		{"NumSpacesForTab: 0", "", 0, 1},
		{"Other: a\n# nothing", "", 0, 0},
		{"NumSpacesForTab: 8\nmalformed", "", 0, 0},
	} {
		writeRproj(t, dir, "demo.Rproj", tc.body)
		report, err := Inspect(t.Context(), dir)
		if err != nil || report.Indent.Unit != tc.want || report.Indent.Count() != tc.adopted || report.Indent.InvalidLine != tc.badLine || report.Adopted != 0 || report.WorkspaceRestore != WorkspaceNotRestored {
			t.Errorf("%q: got %+v, err %v", tc.body, report, err)
		}
	}
}

func TestProjectFileLinkIgnored(t *testing.T) {
	other, dir := t.TempDir(), t.TempDir()
	writeRproj(t, other, "settings", "NumSpacesForTab: 6\n")
	if err := os.Symlink(filepath.Join(other, "settings"), filepath.Join(dir, "alias.Rproj")); err != nil {
		t.Skip(err)
	}
	report, err := Inspect(t.Context(), dir)
	if err != nil || report.Problem != ProblemNotFile || report.Indent.Unit != "" || len(report.Fields) != 0 {
		t.Fatalf("link: %+v %v", report, err)
	}
}
