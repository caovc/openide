// Package rproj reads an RStudio project file for the script editor and
// the workbench's summary of settings used by the R session.
//
// The session in integrations/r/session/session.R starts with --vanilla, reads
// only the Encoding field, and never runs .Rprofile or a workspace image.
// Selection matches that session: the child named "<folder>.Rproj" wins;
// otherwise the first case-folded name is used. Names that differ only by
// case can sort differently from an R process whose locale orders bytes
// instead of letters. This package does not execute project scripts.
package rproj

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const (
	// WorkspaceNotRestored is the only restore option Inspect reports.
	WorkspaceNotRestored = "none"

	maxFileBytes    = 256 << 10
	maxProjectFiles = 64
	maxListedFields = 128
	maxFieldRunes   = 256
)

// Problems are properties of a selected project file, not I/O failures.
const (
	ProblemNone      = ""
	ProblemNotFile   = "not_file"
	ProblemTooLarge  = "too_large"
	ProblemMalformed = "malformed"
	ProblemEncoding  = "encoding"
)

// Field status values. Adopted is only the Encoding value the session reads.
const (
	StatusAdopted = "adopted"
	StatusIgnored = "ignored"
	StatusCorrupt = "corrupt"
)

// ErrMalformed, ErrEncoding and ErrUnreadable are stable log errors. They do
// not include the project path or the file text.
var (
	ErrMalformed  = errors.New("rproj: malformed project file")
	ErrEncoding   = errors.New("rproj: invalid encoding entry")
	ErrUnreadable = errors.New("rproj: project file is not readable")
)

// Field is one DCF setting from the selected project file. Value is clipped
// for display; Truncated means the file held a longer value.
type Field struct {
	Name, Value string
	Line        int
	Status      string
	Truncated   bool
}

// Report describes the project file the session would select. RunsProjectScripts
// is always false: Inspect never reads or launches .Rprofile, .RData, or any
// other project script.
type Report struct {
	File             string
	Indent           Indent
	Line             int
	Problem          string
	EncodingValue    string
	EncodingLine     int
	EncodingOK       bool
	Fields           []Field
	Adopted          int
	Ignored          int
	FieldsTruncated  bool
	Others           []string
	OthersTruncated  bool
	Requested        []Field
	WorkspaceRestore string
}

// RunsProjectScripts reports that Inspect did not execute project scripts.
func (Report) RunsProjectScripts() bool { return false }

type rawField struct {
	name, value string
	line        int
}

type candidate struct {
	name       string
	nonRegular bool
}

// Inspect lists .Rproj entries in root and parses the one the session would
// select. A missing file is an empty report, not an error. The error return
// is reserved for a folder that cannot be read or a cancelled context.
func Inspect(ctx context.Context, root string) (Report, error) {
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return Report{}, err
	}
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	cands, preferred, truncated, err := collectProjects(ctx, entries, filepath.Base(root)+".Rproj")
	if err != nil {
		return Report{}, err
	}
	report := Report{WorkspaceRestore: WorkspaceNotRestored, OthersTruncated: truncated}
	if preferred == nil && len(cands) == 0 {
		return report, nil
	}
	sortCandidates(cands)
	selected, ok := chooseProject(cands, preferred)
	if !ok {
		return report, nil
	}
	report.File = selected.name
	report.Others, report.OthersTruncated = otherNames(cands, selected.name, truncated)
	if selected.nonRegular {
		report.Problem = ProblemNotFile
		return report, nil
	}
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	body, problem, err := readProjectFile(filepath.Join(root, selected.name))
	if err != nil {
		return Report{}, err
	}
	if problem != "" {
		report.Problem = problem
		if problem == ProblemMalformed {
			report.Line = 1
		}
		return report, nil
	}
	fields, winner, found, problem, line := parseDCF(body)
	if problem != "" {
		report.Problem = problem
		report.Line = line
		return report, nil
	}
	return finish(report, fields, winner, found), nil
}

func collectProjects(ctx context.Context, entries []os.DirEntry, preferredName string) ([]candidate, *candidate, bool, error) {
	var cands []candidate
	var preferred *candidate
	count := 0
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, nil, false, err
		}
		name := entry.Name()
		if !projectFileName(name) {
			continue
		}
		info, infoErr := entry.Info()
		if infoErr != nil {
			// The name disappeared while the directory was being read.
			// Skip it; opening a selected file still reports a real I/O error.
			continue
		}
		count++
		found := candidate{name: name, nonRegular: !info.Mode().IsRegular()}
		if name == preferredName {
			kept := found
			preferred = &kept
		}
		if len(cands) < maxProjectFiles {
			cands = append(cands, found)
		}
	}
	return cands, preferred, count > maxProjectFiles, nil
}

func projectFileName(name string) bool {
	return name != "" && name[0] != '.' && strings.HasSuffix(strings.ToLower(name), ".rproj")
}

func sortCandidates(cands []candidate) {
	for i := 1; i < len(cands); i++ {
		item := cands[i]
		j := i
		for j > 0 && candidateLess(item, cands[j-1]) {
			cands[j] = cands[j-1]
			j--
		}
		cands[j] = item
	}
}

func candidateLess(a, b candidate) bool {
	af, bf := strings.ToLower(a.name), strings.ToLower(b.name)
	if af != bf {
		return af < bf
	}
	return a.name < b.name
}

func chooseProject(cands []candidate, preferred *candidate) (candidate, bool) {
	if preferred != nil {
		return *preferred, true
	}
	if len(cands) == 0 {
		return candidate{}, false
	}
	return cands[0], true
}

func otherNames(cands []candidate, selected string, alreadyTruncated bool) ([]string, bool) {
	others := make([]string, 0, len(cands))
	truncated := alreadyTruncated
	for _, item := range cands {
		if item.name == selected {
			continue
		}
		if len(others) == maxProjectFiles-1 {
			truncated = true
			break
		}
		others = append(others, item.name)
	}
	return others, truncated
}

func readProjectFile(path string) (body []byte, problem string, err error) {
	before, err := os.Lstat(path)
	if err != nil {
		return nil, "", err
	}
	if !before.Mode().IsRegular() {
		return nil, ProblemNotFile, nil
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, "", err
	}
	defer func() {
		if closeErr := file.Close(); err == nil && problem == "" && closeErr != nil {
			err = closeErr
		}
	}()
	info, err := file.Stat()
	if err != nil {
		return nil, "", err
	}
	if !info.Mode().IsRegular() || !os.SameFile(before, info) {
		return nil, ProblemNotFile, nil
	}
	if info.Size() > maxFileBytes {
		return nil, ProblemTooLarge, nil
	}
	body, err = io.ReadAll(io.LimitReader(file, maxFileBytes+1))
	if err != nil {
		return nil, "", err
	}
	if int64(len(body)) > maxFileBytes {
		return nil, ProblemTooLarge, nil
	}
	if int64(len(body)) != info.Size() {
		return nil, ProblemMalformed, nil
	}
	return body, "", nil
}

func finish(report Report, fields []rawField, winner rawField, found bool) Report {
	report.Indent = readIndent(fields)
	report.WorkspaceRestore = WorkspaceNotRestored
	adopted, ignored := 0, 0
	if found {
		report.EncodingLine = winner.line
		if encodingToken(winner.value) {
			report.EncodingOK = true
			report.EncodingValue = winner.value
			adopted = 1
		} else {
			report.Problem = ProblemEncoding
			report.Line = winner.line
		}
	}
	listed := make([]Field, 0, len(fields))
	requested := make([]Field, 0, 4)
	for _, field := range fields {
		status := StatusIgnored
		if found && field.name == "Encoding" && field.line == winner.line {
			if report.EncodingOK {
				status = StatusAdopted
			} else {
				status = StatusCorrupt
			}
		}
		if status == StatusIgnored {
			ignored++
		}
		item := Field{Name: field.name, Value: field.value, Line: field.line, Status: status}
		item.Value, item.Truncated = clipRunes(item.Value, maxFieldRunes)
		if isRestoreField(field.name) {
			requested = append(requested, item)
		}
		if len(listed) < maxListedFields {
			listed = append(listed, item)
		} else {
			report.FieldsTruncated = true
		}
	}
	report.Fields = listed
	report.Adopted = adopted
	report.Ignored = ignored
	report.Requested = requested
	return report
}

func isRestoreField(name string) bool {
	switch name {
	case "RestoreWorkspace", "SaveWorkspace", "AlwaysSaveHistory", "DisableExecuteRprofile":
		return true
	default:
		return false
	}
}

func clipRunes(value string, max int) (string, bool) {
	if utf8.RuneCountInString(value) <= max {
		return value, false
	}
	n := 0
	for i := range value {
		if n == max {
			return value[:i], true
		}
		n++
	}
	return value, false
}

func encodingToken(value string) bool {
	if value == "" || len(value) > 64 {
		return false
	}
	for i := 0; i < len(value); i++ {
		c := value[i]
		switch {
		case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c >= '0' && c <= '9':
		case i > 0 && (c == '.' || c == '_' || c == ':' || c == '+' || c == '-'):
		default:
			return false
		}
	}
	return true
}

// parseDCF follows R's read.dcf far enough to list project settings. Blank
// lines separate records, '#' lines are comments, and a repeated tag in one
// record keeps the last value. The first record containing Encoding wins,
// including when its value is empty, as in the R session.
func parseDCF(body []byte) ([]rawField, rawField, bool, string, int) {
	if line, ok := invalidTextLine(body); ok {
		return nil, rawField{}, false, ProblemMalformed, line
	}
	text := string(body)
	if strings.HasPrefix(text, "\uFEFF") {
		text = strings.TrimPrefix(text, "\uFEFF")
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	var records [][]rawField
	var current []rawField
	finish := func() {
		if len(current) == 0 {
			return
		}
		for i := range current {
			current[i].value = trimASCII(current[i].value)
		}
		records = append(records, collapse(current))
		current = nil
	}
	lineNo := 0
	for line := range strings.SplitSeq(text, "\n") {
		lineNo++
		if strings.Trim(line, " \t\v\f\r") == "" {
			finish()
			continue
		}
		if strings.HasPrefix(line, "#") {
			continue
		}
		if line[0] == ' ' || line[0] == '\t' {
			if len(current) == 0 {
				return nil, rawField{}, false, ProblemMalformed, lineNo
			}
			rest := strings.TrimLeft(line, " \t")
			if rest != "" {
				last := &current[len(current)-1]
				last.value += "\n" + rest
			}
			continue
		}
		colon := strings.IndexByte(line, ':')
		if colon <= 0 {
			return nil, rawField{}, false, ProblemMalformed, lineNo
		}
		name := trimASCII(line[:colon])
		if name == "" {
			return nil, rawField{}, false, ProblemMalformed, lineNo
		}
		current = append(current, rawField{name: name, value: line[colon+1:], line: lineNo})
	}
	finish()
	var flat []rawField
	var winner rawField
	found := false
	for _, record := range records {
		for _, field := range record {
			if !found && field.name == "Encoding" {
				winner = field
				found = true
			}
			flat = append(flat, field)
		}
	}
	return flat, winner, found, "", 0
}

func invalidTextLine(body []byte) (int, bool) {
	line := 1
	for i := 0; i < len(body); {
		if body[i] == '\n' {
			line++
			i++
			continue
		}
		r, size := utf8.DecodeRune(body[i:])
		if r == 0 || r == utf8.RuneError && size == 1 {
			return line, true
		}
		i += size
	}
	return 0, false
}

func trimASCII(value string) string {
	return strings.Trim(value, " \t\n\v\f\r")
}

func collapse(fields []rawField) []rawField {
	index := make(map[string]int, len(fields))
	out := make([]rawField, 0, len(fields))
	for _, field := range fields {
		if at, ok := index[field.name]; ok {
			out[at] = field
			continue
		}
		index[field.name] = len(out)
		out = append(out, field)
	}
	return out
}
