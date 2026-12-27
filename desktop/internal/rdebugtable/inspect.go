// Package rdebugtable reads bounded display windows through Ark's selected
// DAP frame. No console client, table name lookup or persistent R variable
// is involved.
package rdebugtable

import (
	_ "embed"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/datasession"
)

const (
	Rows        = 50
	Columns     = 12
	maxPosition = 1<<31 - 1
	maxResponse = 256 << 10
)

var (
	ErrBinding  = errors.New("R frame binding unavailable")
	ErrType     = errors.New("unsupported R table")
	ErrEmpty    = errors.New("empty R table")
	ErrSize     = errors.New("R frame window too large")
	ErrChanged  = errors.New("R frame dimensions changed")
	ErrResponse = errors.New("incomplete R frame window")
)

//go:embed frame.R
var inspection string

type Window struct {
	Name        string
	Row, Column int // Zero-based offsets in the source.
}

func (w Window) valid() bool {
	return w.Row >= 0 && w.Row < maxPosition && w.Column >= 0 && w.Column < maxPosition &&
		len(w.Name) > 0 && len(w.Name) <= 1024 && utf8.ValidString(w.Name) && strings.IndexFunc(w.Name, unicode.IsControl) < 0
}

// Expression is an explicit DAP watch. The name is a string, never R source.
// evalq with NULL for both envir and enclos builds the closure in baseenv().
// Calling it from the selected frame captures that exact caller. The initial
// :: still uses lexical lookup: DAP cannot rule out a mask in an enclosing
// environment. Only issue this expression for an explicit user action.
func (w Window) Expression() string {
	if !w.valid() {
		return ""
	}
	return `base::evalq(function(n, firstRow, firstColumn) {
e <- parent.frame()
tryCatch({
` + inspection + `
}, error=function(err) if (identical(conditionMessage(err),"size")) "ODF1:size" else "ODF1:type")
}, NULL, NULL)(` + strconv.Quote(w.Name) + "," + strconv.Itoa(w.Row+1) + "L," + strconv.Itoa(w.Column+1) + "L)"
}

func unpack(s string) (string, bool) {
	if len(s) > 2*4096 {
		return "", false
	}
	b, err := hex.DecodeString(s)
	return string(b), err == nil && utf8.Valid(b) && !strings.ContainsRune(string(b), 0)
}

// Decode accepts only a complete reply for the requested offsets. Colon,
// newline and quote characters in cells are not protocol delimiters.
func (w Window) Decode(value string) (*datasession.Table, error) {
	if !w.valid() || len(value) > maxResponse || !strings.HasPrefix(value, `"ODF1:`) || !strings.HasSuffix(value, `"`) {
		return nil, ErrResponse
	}
	body := value[6 : len(value)-1]
	switch body {
	case "binding":
		return nil, ErrBinding
	case "empty":
		return nil, ErrEmpty
	case "type":
		return nil, ErrType
	case "size":
		return nil, ErrSize
	case "changed":
		return nil, ErrChanged
	}
	p := strings.SplitN(body, ":", 8)
	if len(p) != 8 || p[6] != "0" && p[6] != "1" {
		return nil, ErrResponse
	}
	var nums [6]int
	for i := range nums {
		n, err := strconv.ParseInt(p[i], 10, 32)
		if err != nil || n < 1 {
			return nil, ErrResponse
		}
		nums[i] = int(n)
	}
	nr, nc, h, b := nums[0], nums[1], nums[4], nums[5]
	if nums[2] != w.Row+1 || nums[3] != w.Column+1 || h != min(Rows, nr-w.Row) || b != min(Columns, nc-w.Column) {
		return nil, ErrResponse
	}
	count := (3 + h) * b
	if p[6] == "1" {
		count += h
	}
	fields := strings.SplitN(p[7], ":", count+1)
	if len(fields) != count+1 || fields[count] != "END" {
		return nil, ErrResponse
	}
	page := &datasession.Table{Name: w.Name, Total: nr, TotalColumns: nc, Offset: w.Row, ColumnOffset: w.Column,
		Columns: make([]datasession.Column, b), Rows: make([][]*string, h)}
	if p[6] == "1" {
		page.RowNames = make([]string, h)
	}
	for i := range page.Rows {
		page.Rows[i] = make([]*string, b)
		if page.RowNames != nil {
			label, ok := unpack(fields[0])
			if !ok {
				return nil, ErrResponse
			}
			page.RowNames[i] = label
			fields = fields[1:]
		}
	}
	for j := range page.Columns {
		heading, ok := unpack(fields[0])
		if !ok {
			return nil, ErrResponse
		}
		label, ok := unpack(fields[1])
		if !ok {
			return nil, ErrResponse
		}
		kind := fields[2]
		switch kind {
		case "numeric", "integer", "logical", "list", "Date", "POSIXct", "difftime", "factor", "character", "complex", "raw":
		default:
			return nil, ErrResponse
		}
		page.Columns[j] = datasession.Column{Name: heading, Label: label, Type: kind, Nested: kind == "list"}
		if kind == "POSIXct" {
			// frame.R renders instants in UTC, regardless of the original
			// object's tzone or the R session's local display zone.
			page.Columns[j].TimeZone = "UTC"
		}
		fields = fields[3:]
		for i := range page.Rows {
			if fields[i] == "-" {
				continue
			}
			cell, ok := unpack(fields[i])
			if !ok {
				return nil, ErrResponse
			}
			page.Rows[i][j] = &cell
		}
		fields = fields[h:]
	}
	return page, nil
}
