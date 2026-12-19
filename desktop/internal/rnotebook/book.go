// Package rnotebook reads Jupyter v4 R notebooks. A Book is a read-only
// snapshot of the editor text. Edits use byte ranges in that same text, so
// the normal document undo, conflict, recovery and save paths stay in charge.
package rnotebook

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	MaxBytes   = 16 << 20
	MaxSource  = 256 << 10
	MaxCells   = 2000
	MaxOutputs = 256
)

var (
	ErrFormat = errors.New("invalid notebook")
	ErrKernel = errors.New("not an R notebook")
	ErrLimit  = errors.New("notebook limit exceeded")
)

type Book struct {
	Cells     []Cell
	size, end int
	minor     int
}

type Cell struct {
	ID, Kind, Source string
	// Count zero with Executed=false corresponds to a JSON null.
	Count                  int
	Executed               bool
	Outputs                []Output
	start, end             int
	source, outputs, count span
	sourceLines            bool
}

type span struct{ start, end int }

func (s span) value(src string) string { return src[s.start:s.end] }

// Scan just one level, retaining the exact locations of values. A second
// source, cell_type or kernelspec key must never change what will be run.
func fields(src string, visit func(name string, at span) error) error {
	dec := json.NewDecoder(strings.NewReader(src))
	d, err := dec.Token()
	if err != nil || d != json.Delim('{') {
		return ErrFormat
	}
	seen := make(map[string]bool)
	var value json.RawMessage
	for dec.More() {
		t, err := dec.Token()
		key, ok := t.(string)
		if err != nil || !ok || seen[key] {
			return ErrFormat
		}
		if len(seen) >= 256 {
			return ErrLimit
		}
		seen[key] = true
		if dec.Decode(&value) != nil {
			return ErrFormat
		}
		end := int(dec.InputOffset())
		if err := visit(key, span{end - len(value), end}); err != nil {
			return err
		}
	}
	d, err = dec.Token()
	if err != nil || d != json.Delim('}') {
		return ErrFormat
	}
	return nil
}

func array(src string, limit int, visit func(span) error) error {
	dec := json.NewDecoder(strings.NewReader(src))
	d, err := dec.Token()
	if err != nil || d != json.Delim('[') {
		return ErrFormat
	}
	var value json.RawMessage
	for n := 0; dec.More(); n++ {
		if n >= limit {
			return ErrLimit
		}
		if dec.Decode(&value) != nil {
			return ErrFormat
		}
		end := int(dec.InputOffset())
		if err := visit(span{end - len(value), end}); err != nil {
			return err
		}
	}
	d, err = dec.Token()
	if err != nil || d != json.Delim(']') {
		return ErrFormat
	}
	return nil
}

func stringValue(raw string) (string, error) {
	var value string
	if len(raw) == 0 || raw[0] != '"' || json.Unmarshal([]byte(raw), &value) != nil {
		return "", ErrFormat
	}
	// json.Unmarshal replaces lone surrogate escapes with U+FFFD. Do not
	// execute different source from what was stored. A literal U+FFFD or
	// an escaped backslash must still round-trip.
	if strings.ContainsRune(value, utf8.RuneError) && !pairedEscapes(raw) {
		return "", ErrFormat
	}
	return value, nil
}

func pairedEscapes(raw string) bool {
	for i := 0; i < len(raw); i++ {
		if raw[i] != '\\' {
			continue
		}
		i++
		if i >= len(raw) || raw[i] != 'u' {
			continue
		}
		if i+5 > len(raw) {
			return false
		}
		n, err := strconv.ParseUint(raw[i+1:i+5], 16, 16)
		if err != nil {
			return false
		}
		i += 4
		if n < 0xd800 || n > 0xdfff {
			continue
		}
		if n > 0xdbff || i+7 > len(raw) || raw[i+1:i+3] != "\\u" {
			return false
		}
		low, err := strconv.ParseUint(raw[i+3:i+7], 16, 16)
		if err != nil || low < 0xdc00 || low > 0xdfff {
			return false
		}
		i += 6
	}
	return true
}

// Notebook text can be a single string or a list of string fragments.
// The line endings, if any, belong to the fragments.
func multiline(raw string, limit int) (string, error) {
	if len(raw) != 0 && raw[0] == '[' {
		return joinedLines(raw, "", limit)
	}
	value, err := stringValue(raw)
	if len(value) > limit {
		return "", ErrLimit
	}
	return value, err
}

// Bound both the number of fragments and their decoded length before
// appending. In particular a traceback may contain many empty lines.
func joinedLines(raw, separator string, limit int) (string, error) {
	var value strings.Builder
	sep := ""
	err := array(raw, 65536, func(at span) error {
		line, err := stringValue(at.value(raw))
		if err != nil {
			return err
		}
		if value.Len()+len(sep)+len(line) > limit {
			return ErrLimit
		}
		value.WriteString(sep)
		value.WriteString(line)
		sep = separator
		return nil
	})
	return value.String(), err
}

func rMetadata(src string) error {
	identified := false
	err := fields(src, func(key string, at span) error {
		if key != "language_info" && key != "kernelspec" {
			return nil
		}
		meta := at.value(src)
		return fields(meta, func(k string, s span) error {
			if !(k == "name" || k == "language" && key == "kernelspec") {
				return nil
			}
			value, err := stringValue(s.value(meta))
			if err != nil {
				return err
			}
			if key == "kernelspec" && k == "name" {
				// The name is an arbitrary registration ID. Never use it
				// as a command, path or language override.
				if strings.EqualFold(value, "ir") || strings.EqualFold(value, "r") {
					identified = true
				}
				return nil
			}
			if !strings.EqualFold(value, "r") {
				return ErrKernel
			}
			identified = true
			return nil
		})
	})
	if err != nil {
		return err
	}
	if !identified {
		return ErrKernel
	}
	return nil
}

// Parse accepts only unambiguous R notebooks. Callers can still show the
// original source when the format, kernel, or size is unsupported.
func Parse(src string) (*Book, error) {
	if len(src) > MaxBytes {
		return nil, ErrLimit
	}
	if !utf8.ValidString(src) || !json.Valid([]byte(src)) {
		return nil, ErrFormat
	}
	var cells, meta span
	var version bool
	var minor int
	err := fields(src, func(key string, at span) error {
		switch key {
		case "nbformat":
			version = at.value(src) == "4"
		case "nbformat_minor":
			n, err := strconv.Atoi(at.value(src))
			if err != nil || n < 0 {
				return ErrFormat
			}
			minor = n
		case "cells":
			cells = at
		case "metadata":
			meta = at
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if !version || cells.end == 0 || meta.end == 0 {
		return nil, ErrFormat
	}
	if err := rMetadata(meta.value(src)); err != nil {
		return nil, err
	}
	book := &Book{size: len(src), end: cells.end - 1, minor: minor}
	ids := make(map[string]bool)
	err = array(cells.value(src), MaxCells, func(at span) error {
		start := cells.start + at.start
		cell, err := parseCell(src[start:cells.start+at.end], start)
		if err != nil {
			return err
		}
		if cell.ID != "" {
			if ids[cell.ID] {
				return ErrFormat
			}
			ids[cell.ID] = true
		}
		book.Cells = append(book.Cells, cell)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return book, nil
}

func parseCell(src string, start int) (Cell, error) {
	cell := Cell{start: start, end: start + len(src)}
	err := fields(src, func(key string, at span) error {
		var err error
		value := at.value(src)
		switch key {
		case "id":
			cell.ID, err = stringValue(value)
			if len(cell.ID) == 0 || len(cell.ID) > 64 {
				return ErrFormat
			}
		case "cell_type":
			cell.Kind, err = stringValue(value)
		case "source":
			cell.source = at
			cell.sourceLines = value[0] == '['
			cell.Source, err = multiline(value, MaxSource)
			if strings.ContainsRune(cell.Source, 0) {
				return ErrFormat
			}
		case "outputs":
			cell.outputs = at
			cell.Outputs, err = readOutputs(value)
		case "execution_count":
			cell.count = at
			if value != "null" {
				if json.Unmarshal([]byte(value), &cell.Count) != nil || cell.Count < 0 {
					return ErrFormat
				}
				cell.Executed = true
			}
		}
		return err
	})
	if err != nil {
		return Cell{}, err
	}
	if cell.source.end == 0 {
		return Cell{}, ErrFormat
	}
	switch cell.Kind {
	case "code":
		if cell.outputs.end == 0 || cell.count.end == 0 {
			return Cell{}, ErrFormat
		}
	case "raw", "markdown":
		if cell.outputs.end != 0 || cell.count.end != 0 {
			return Cell{}, ErrFormat
		}
	default:
		return Cell{}, ErrFormat
	}
	return cell, nil
}
