package rcode

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	MaxHistoryEntries = 100
	MaxHistoryCommand = 64 << 10
	MaxHistoryFile    = 8 << 20
)

// HistoryFile is the bounded tail of a plain UTF-8 R history. A command can
// span lines. No R process or project configuration is involved.
type HistoryFile struct {
	Commands          []string
	Earlier, Oversize int
}

var ErrHistoryText = errors.New("invalid R history text")

func validHistoryText(text string) bool {
	return utf8.ValidString(text) && strings.IndexFunc(text, func(r rune) bool {
		return unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t'
	}) < 0
}

// ParseHistory follows the same lexical continuation rules as console Enter.
// Complete top-level lines are separate entries even if originally sent
// together. Keep an unfinished final expression available for manual editing.
func ParseHistory(data []byte) (HistoryFile, error) {
	if len(data) > MaxHistoryFile {
		return HistoryFile{}, ErrHistoryText
	}
	text := strings.TrimPrefix(string(data), "\ufeff")
	if !validHistoryText(text) {
		return HistoryFile{}, ErrHistoryText
	}
	if strings.IndexByte(text, '\r') >= 0 {
		text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	}
	var result HistoryFile
	var scan Scanner
	// Store windows into the one bounded buffer, and clone the survivors
	// once. A file made up of millions of tiny lines stays bounded too.
	var tail [MaxHistoryEntries]string
	total, start := 0, 0
	for at := 0; at < len(text); {
		line, _, _ := strings.Cut(text[at:], "\n")
		end := at + len(line)
		at = end + 1
		scan.scan(line, false, nil)
		if scan.Incomplete() && at < len(text) {
			continue
		}
		code := text[start:end]
		start = at
		scan = Scanner{}
		switch {
		case strings.TrimSpace(code) == "":
		case len(code) > MaxHistoryCommand:
			result.Oversize++
		case total > 0 && tail[(total-1)%len(tail)] == code:
		default:
			tail[total%len(tail)] = code
			total++
		}
	}
	result.Earlier = max(0, total-len(tail))
	result.Commands = make([]string, 0, total-result.Earlier)
	for i := result.Earlier; i < total; i++ {
		result.Commands = append(result.Commands, strings.Clone(tail[i%len(tail)]))
	}
	return result, nil
}

// EncodeHistory writes ordinary newline-separated text, with no prompts,
// timestamps, execution metadata or escaping specific to this application.
func EncodeHistory(history []string) ([]byte, error) {
	if len(history) == 0 || len(history) > MaxHistoryEntries {
		return nil, ErrHistoryText
	}
	size := 0
	for _, code := range history {
		if len(code) > MaxHistoryCommand || strings.TrimSpace(code) == "" || !validHistoryText(code) {
			return nil, ErrHistoryText
		}
		size += len(code) + 1
	}
	out := make([]byte, 0, size)
	for _, code := range history {
		out = append(out, code...)
		if code[len(code)-1] != '\n' {
			out = append(out, '\n')
		}
	}
	return out, nil
}
