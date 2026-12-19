package rnotebook

import (
	"crypto/rand"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// An Edit is relative to the parsed document. Callers check the document
// revision before applying the complete group in a single undo transaction.
type Edit struct {
	Start, End int
	Text       string
}

func New() string {
	return "{\n \"cells\": [\n  " + newCell("code", 5) + "\n ],\n" +
		" \"metadata\": {\n  \"kernelspec\": {\"display_name\": \"R\", \"language\": \"R\", \"name\": \"ir\"},\n  \"language_info\": {\"name\": \"R\"}\n },\n" +
		" \"nbformat\": 4,\n \"nbformat_minor\": 5\n}\n"
}

func newCell(kind string, minor int) string {
	cell := map[string]any{"cell_type": kind, "metadata": struct{}{}, "source": []string{}}
	// IDs became a required cell field in 4.5. Earlier schemas reject it.
	if minor >= 5 {
		cell["id"] = rand.Text()
	}
	if kind == "code" {
		cell["execution_count"] = nil
		cell["outputs"] = []string{}
	}
	data, _ := json.Marshal(cell)
	return string(data)
}

// Source returns a replacement and a new index without re-reading unrelated
// cells or embedded images with every keystroke. The old index stays valid
// until the document accepts this change.
func (b *Book) Source(i int, text string) (Edit, *Book, error) {
	if i < 0 || i >= len(b.Cells) || !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
		return Edit{}, nil, ErrFormat
	}
	if len(text) > MaxSource {
		return Edit{}, nil, ErrLimit
	}
	cell := b.Cells[i]
	var data []byte
	if cell.sourceLines {
		lines := []string{}
		if text != "" {
			lines = strings.SplitAfter(text, "\n")
			if lines[len(lines)-1] == "" {
				lines = lines[:len(lines)-1]
			}
		}
		if len(lines) > 65536 {
			return Edit{}, nil, ErrLimit
		}
		data, _ = json.Marshal(lines)
	} else {
		data, _ = json.Marshal(text)
	}
	edit := Edit{cell.start + cell.source.start, cell.start + cell.source.end, string(data)}
	delta := len(data) - (edit.End - edit.Start)
	if b.size+delta > MaxBytes {
		return Edit{}, nil, ErrLimit
	}
	after := *b
	after.size += delta
	after.end += delta
	after.Cells = slices.Clone(b.Cells)
	cell.Source = text
	for _, field := range []*span{&cell.count, &cell.outputs} {
		if field.start >= cell.source.end {
			field.start += delta
			field.end += delta
		}
	}
	cell.source.end += delta
	cell.end += delta
	after.Cells[i] = cell
	for k := i + 1; k < len(after.Cells); k++ {
		after.Cells[k].start += delta
		after.Cells[k].end += delta
	}
	return edit, &after, nil
}

// Results replace only the two owned fields. Nil clears this cell. Since
// counts are assigned by a session, running cells out of order is valid.
func (b *Book) Results(i int, result *Result) ([]Edit, error) {
	if i < 0 || i >= len(b.Cells) || b.Cells[i].Kind != "code" {
		return nil, ErrFormat
	}
	cell := b.Cells[i]
	outputs, count := "[]", "null"
	if result != nil {
		var err error
		outputs, err = result.encode()
		if err != nil {
			return nil, err
		}
		count = strconv.Itoa(result.Count)
	}
	edits := []Edit{{cell.start + cell.outputs.start, cell.start + cell.outputs.end, outputs},
		{cell.start + cell.count.start, cell.start + cell.count.end, count}}
	if edits[0].Start > edits[1].Start {
		edits[0], edits[1] = edits[1], edits[0]
	}
	size := b.size
	for _, edit := range edits {
		size += len(edit.Text) - (edit.End - edit.Start)
	}
	if size > MaxBytes {
		return nil, ErrLimit
	}
	return edits, nil
}

// Insert and Delete leave the raw metadata and all other cells untouched.
func (b *Book) Insert(i int, kind string) (Edit, error) {
	if i < 0 || i > len(b.Cells) || kind != "markdown" && kind != "code" {
		return Edit{}, ErrFormat
	}
	if len(b.Cells) >= MaxCells {
		return Edit{}, ErrLimit
	}
	text := newCell(kind, b.minor)
	at := b.end
	if i < len(b.Cells) {
		at = b.Cells[i].start
		text += ",\n  "
	} else if i > 0 {
		at = b.Cells[i-1].end
		text = ",\n  " + text
	}
	if b.size+len(text) > MaxBytes {
		return Edit{}, ErrLimit
	}
	return Edit{at, at, text}, nil
}

func (b *Book) Delete(i int) (Edit, error) {
	if i < 0 || i >= len(b.Cells) {
		return Edit{}, ErrFormat
	}
	start, end := b.Cells[i].start, b.Cells[i].end
	if i+1 < len(b.Cells) {
		end = b.Cells[i+1].start
	} else if i > 0 {
		start = b.Cells[i-1].end
	}
	return Edit{Start: start, End: end}, nil
}

func (b *Book) Swap(i int, source string) ([]Edit, error) {
	if len(source) != b.size || i < 0 || i >= len(b.Cells)-1 {
		return nil, ErrFormat
	}
	a, c := b.Cells[i], b.Cells[i+1]
	return []Edit{{a.start, a.end, source[c.start:c.end]}, {c.start, c.end, source[a.start:a.end]}}, nil
}
