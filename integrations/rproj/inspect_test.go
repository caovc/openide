package rproj

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInspectSelectsFolderNameAndListsIgnoredFields(t *testing.T) {
	dir := t.TempDir()
	secret := "SECRET-PROFILE-VALUE"
	writeRproj(t, dir, ".Rprofile", secret)
	writeRproj(t, dir, ".RData", secret)
	writeRproj(t, dir, "a.Rproj", "Encoding: latin1\n")
	name := filepath.Base(dir) + ".Rproj"
	writeRproj(t, dir, name, "Version: 1.0\n\nRestoreWorkspace: Yes\nSaveWorkspace: Default\nAlwaysSaveHistory: No\n\n# comment does not split the record\nEncoding: UTF-8 \nLabel: 净额\n")

	report, err := Inspect(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if report.RunsProjectScripts() || report.WorkspaceRestore != WorkspaceNotRestored {
		t.Fatalf("scripts %t restore %q", report.RunsProjectScripts(), report.WorkspaceRestore)
	}
	if report.File != name || report.Problem != ProblemNone || !report.EncodingOK || report.EncodingValue != "UTF-8" || report.EncodingLine != 8 {
		t.Fatalf("selection %+v", report)
	}
	if len(report.Others) != 1 || report.Others[0] != "a.Rproj" || report.OthersTruncated {
		t.Fatalf("others %+v truncated %t", report.Others, report.OthersTruncated)
	}
	if report.Adopted != 1 || report.Ignored != 5 {
		t.Fatalf("counts adopted %d ignored %d fields %+v", report.Adopted, report.Ignored, report.Fields)
	}
	if got := fieldValue(report, "Label"); got != "净额" {
		t.Fatalf("label %q", got)
	}
	if got := fieldValue(report, "RestoreWorkspace"); got != "Yes" || report.Fields[indexField(report, "RestoreWorkspace")].Status != StatusIgnored {
		t.Fatalf("restore field %+v", report.Fields)
	}
	if !hasRequested(report, "RestoreWorkspace", "Yes") || !hasRequested(report, "SaveWorkspace", "Default") || !hasRequested(report, "AlwaysSaveHistory", "No") {
		t.Fatalf("requested %+v", report.Requested)
	}
	if strings.Contains(strings.Join([]string{report.File, report.EncodingValue, fieldValue(report, "Label")}, "\n"), secret) {
		t.Fatal("project script contents were included")
	}
	for _, field := range report.Fields {
		if strings.Contains(field.Value, secret) || strings.Contains(field.Name, secret) {
			t.Fatal("project script contents were included")
		}
	}
}

func TestInspectFallsBackToCaseFoldedOrder(t *testing.T) {
	dir := t.TempDir()
	writeRproj(t, dir, "B.Rproj", "Encoding: UTF-8\n")
	writeRproj(t, dir, "a.Rproj", "Encoding: latin1\n")
	writeRproj(t, dir, ".hidden.Rproj", "Encoding: UTF-8\n")

	report, err := Inspect(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if report.File != "a.Rproj" || report.EncodingValue != "latin1" || len(report.Others) != 1 || report.Others[0] != "B.Rproj" {
		t.Fatalf("fallback %+v", report)
	}
}

func TestInspectEmptyEncodingBlocksLaterValue(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Base(dir) + ".Rproj"
	writeRproj(t, dir, name, "Encoding:\n\nEncoding: UTF-8\n")

	report, err := Inspect(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if report.Problem != ProblemEncoding || report.Line != 1 || report.EncodingOK || report.Adopted != 0 {
		t.Fatalf("empty encoding %+v", report)
	}
	var later bool
	for _, field := range report.Fields {
		if field.Name == "Encoding" && field.Value == "UTF-8" && field.Status == StatusIgnored && field.Line == 3 {
			later = true
		}
		if field.Name == "Encoding" && field.Line == 1 && (field.Status != StatusCorrupt || field.Value != "") {
			t.Fatalf("winning encoding %+v", field)
		}
	}
	if !later {
		t.Fatalf("later encoding %+v", report.Fields)
	}
}

func TestInspectLastEncodingInOneRecordWins(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Base(dir) + ".Rproj"
	writeRproj(t, dir, name, "\uFEFFEncoding: UTF-8\r\n# Encoding: ignored\r\nEncoding: latin1\r\n")

	report, err := Inspect(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if !report.EncodingOK || report.EncodingValue != "latin1" || report.EncodingLine != 3 || report.Adopted != 1 || report.Ignored != 0 {
		t.Fatalf("duplicate %+v", report)
	}
}

func TestInspectMalformedFileAdoptsNothing(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Base(dir) + ".Rproj"
	writeRproj(t, dir, name, "Encoding: UTF-8\nnot a field\n")

	report, err := Inspect(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if report.Problem != ProblemMalformed || report.Line != 2 || report.EncodingOK || len(report.Fields) != 0 || report.RunsProjectScripts() {
		t.Fatalf("malformed %+v", report)
	}
}

func TestInspectContinuationAndComments(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Base(dir) + ".Rproj"
	writeRproj(t, dir, name, "Encoding: UTF-\n 8\n# note\nVersion: 1.0\n")

	report, err := Inspect(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if report.Problem != ProblemEncoding || report.Line != 1 || report.EncodingOK {
		t.Fatalf("continuation %+v", report)
	}
	if fieldValue(report, "Version") != "1.0" {
		t.Fatalf("version after comment %+v", report.Fields)
	}
}

func TestInspectLeadingContinuationIsMalformed(t *testing.T) {
	dir := t.TempDir()
	writeRproj(t, dir, filepath.Base(dir)+".Rproj", " bar\n")
	report, err := Inspect(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if report.Problem != ProblemMalformed || report.Line != 1 {
		t.Fatalf("leading continuation %+v", report)
	}
}

func TestInspectDirectoryEntryIsNotAFile(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Base(dir) + ".Rproj"
	if err := os.Mkdir(filepath.Join(dir, name), 0o700); err != nil {
		t.Fatal(err)
	}
	writeRproj(t, dir, "other.Rproj", "Encoding: UTF-8\n")
	report, err := Inspect(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if report.File != name || report.Problem != ProblemNotFile || report.EncodingOK || report.RunsProjectScripts() {
		t.Fatalf("directory %+v", report)
	}
}

func TestInspectNoProjectFile(t *testing.T) {
	dir := t.TempDir()
	writeRproj(t, dir, "notes.txt", "Encoding: UTF-8\n")
	report, err := Inspect(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if report.File != "" || report.Problem != ProblemNone || report.WorkspaceRestore != WorkspaceNotRestored || report.RunsProjectScripts() {
		t.Fatalf("empty %+v", report)
	}
}

func TestInspectRejectsInvalidEncodingAndOversizedFile(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Base(dir) + ".Rproj"
	writeRproj(t, dir, name, "Encoding: UTF-8 # tail\n")
	report, err := Inspect(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if report.Problem != ProblemEncoding || report.Line != 1 || report.EncodingOK {
		t.Fatalf("hash tail %+v", report)
	}

	oversized := make([]byte, maxFileBytes+1)
	copy(oversized, []byte("Encoding: UTF-8\n"))
	if err := os.WriteFile(filepath.Join(dir, name), oversized, 0o600); err != nil {
		t.Fatal(err)
	}
	report, err = Inspect(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if report.Problem != ProblemTooLarge || report.EncodingOK || report.File != name {
		t.Fatalf("oversized %+v", report)
	}
}

func TestInspectInvalidUTF8AndCancelledContext(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Base(dir) + ".Rproj"
	for _, bad := range []string{"\xff", "Label: private-label\x00tail"} {
		writeRproj(t, dir, name, "Encoding: UTF-8\n"+bad+"\n")
		report, err := Inspect(context.Background(), dir)
		if err != nil {
			t.Fatal(err)
		}
		if report.Problem != ProblemMalformed || report.Line != 2 || len(report.Fields) != 0 {
			t.Fatalf("invalid text %+v", report)
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Inspect(ctx, dir); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel %v", err)
	}
}

func TestInspectCRLFAndByteOrderMark(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Base(dir) + ".Rproj"
	body := append([]byte{0xEF, 0xBB, 0xBF}, []byte("Version: 1.0\r\n\r\nEncoding: UTF-8\r\n")...)
	if err := os.WriteFile(filepath.Join(dir, name), body, 0o600); err != nil {
		t.Fatal(err)
	}
	report, err := Inspect(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if !report.EncodingOK || report.EncodingValue != "UTF-8" || report.EncodingLine != 3 || fieldValue(report, "Version") != "1.0" {
		t.Fatalf("crlf %+v", report)
	}
}

func TestInspectOnlyReadsTheSelectedFile(t *testing.T) {
	dir := t.TempDir()
	writeRproj(t, dir, "a.Rproj", "not a field\n")
	name := filepath.Base(dir) + ".Rproj"
	writeRproj(t, dir, name, "Encoding: UTF-8\n")
	report, err := Inspect(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if report.File != name || report.Problem != ProblemNone || !report.EncodingOK {
		t.Fatalf("selected file %+v", report)
	}
}

func writeRproj(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func fieldValue(report Report, name string) string {
	return report.Fields[indexField(report, name)].Value
}

func indexField(report Report, name string) int {
	for i, field := range report.Fields {
		if field.Name == name {
			return i
		}
	}
	return -1
}

func hasRequested(report Report, name, value string) bool {
	for _, field := range report.Requested {
		if field.Name == name && field.Value == value && field.Status == StatusIgnored {
			return true
		}
	}
	return false
}
