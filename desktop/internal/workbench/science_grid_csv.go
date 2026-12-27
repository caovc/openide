package workbench

import (
	"os"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// gridCSVText writes the same bytes for a preview and for an actual file.
// The preview stops at the first byte past its limit, even inside a quoted
// field. A zero limit means the complete record sequence is wanted.
type gridCSVText struct {
	output    strings.Builder
	delimiter string
	limit     int
}

func newGridCSVText(delimiter rune, limit int) (*gridCSVText, error) {
	if delimiter != ',' && delimiter != '\t' {
		return nil, os.ErrInvalid
	}
	return &gridCSVText{delimiter: string(delimiter), limit: limit}, nil
}

func (w *gridCSVText) add(s string) bool {
	if w.limit > 0 {
		left := w.limit - w.output.Len()
		if len(s) >= left {
			w.output.WriteString(s[:left])
			return false
		}
	}
	w.output.WriteString(s)
	return true
}

// Signed numbers stay numeric. Insert the apostrophe during writing, so a
// multi-megabyte formula cell does not need a second copy for a short preview.
func gridSpreadsheetPrefix(value string) bool {
	text := strings.TrimLeft(value, " ")
	if text == "" || !strings.ContainsRune("=+-@\t\r\n", rune(text[0])) {
		return false
	}
	if text[0] == '+' || text[0] == '-' {
		// ParseFloat copies the entire invalid input into a NumError.
		// Preserve exceptionally long signed literals as spreadsheet text.
		const maxNumericBytes = 4096
		if len(text) > maxNumericBytes {
			return true
		}
		_, err := strconv.ParseFloat(text, 64)
		return err != nil
	}
	return true
}

// Short fields dominate full-page copies. Scan them once, without
// constructing the lookup table used by strings.ContainsAny. Retain the
// library search for long text and the same escaping for both paths.
func gridCSVSpecial(value, delimiter string) bool {
	if len(value) > 32 {
		return strings.Contains(value, delimiter) || strings.ContainsAny(value, "\"\r\n")
	}
	sep := delimiter[0] // gridCSVText accepts only comma and tab.
	for i := 0; i < len(value); i++ {
		b := value[i]
		if b == sep || b == '"' || b == '\r' || b == '\n' {
			return true
		}
	}
	return false
}

func (w *gridCSVText) field(value string, quoteEmpty, safe bool) bool {
	if value == "" {
		return !quoteEmpty || w.add(`""`)
	}
	prefix := safe && gridSpreadsheetPrefix(value)
	first, _ := utf8.DecodeRuneInString(value)
	// Match encoding/csv, including its special treatment of Postgres'
	// end-of-data marker. A protective prefix changes the leading rune.
	quoted := !prefix && (value == `\.` || unicode.IsSpace(first)) ||
		gridCSVSpecial(value, w.delimiter)
	if quoted && !w.add(`"`) || prefix && !w.add("'") {
		return false
	}
	if !quoted {
		return w.add(value)
	}
	for {
		before, after, found := strings.Cut(value, `"`)
		if !w.add(before) {
			return false
		}
		if !found {
			return w.add(`"`)
		}
		if !w.add(`""`) {
			return false
		}
		value = after
	}
}

func (w *gridCSVText) record(fields []string, quote []bool, safe bool) bool {
	for i, value := range fields {
		if i > 0 && !w.add(w.delimiter) {
			return false
		}
		// A bare empty line is ignored by CSV readers. Preserve the row
		// when a one-column selection contains an empty or missing cell.
		empty := len(fields) == 1 || i < len(quote) && quote[i]
		if !w.field(value, empty, safe) {
			return false
		}
	}
	return w.add("\n")
}
