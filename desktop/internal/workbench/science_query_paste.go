package workbench

import (
	"encoding/csv"
	"math"
	"math/big"
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
)

// Room for 100 quoted UTF-16 values even when each code unit needs
// three bytes of UTF-8. Stop before splitting an entire spreadsheet.
const queryPasteBytes = 160 << 10

type queryPasteIssue uint8

const (
	queryPasteOK queryPasteIssue = iota
	queryPasteLarge
	queryPasteColumns
	queryPasteBlank
	queryPasteInvalid
	queryPasteType
	queryPasteLimit
)

type queryPasteResult struct {
	additions  []string
	duplicates int
	issue      queryPasteIssue
	line       int
}

// Only permit fields for which the server's membership representation
// is known. In particular an untyped, off-page or labelled column might
// store either numbers or strings.
func queryPasteSupported(col datasession.Column, sas bool) bool {
	if col.Nested {
		return false
	}
	if sas {
		return col.Type == "numeric" || col.Type == "character"
	}
	switch strings.ToLower(col.Type) {
	case "haven_labelled":
		return col.Storage == "integer" || col.Storage == "double" || col.Storage == "character"
	case "integer", "integer64", "double", "numeric", "character", "factor", "ordered", "date", "posixct", "posixlt", "hms":
		return true
	}
	return false
}

// IN/NOT IN compare displayed text in R. Never turn a text ID such as
// 0007 into 7. Exact integer columns also reserve the lowest value for NA.
// SAS accepts both ISO text and raw numbers on a formatted numeric field.
func queryPasteMatchesType(lang i18n.Language, col datasession.Column, sas bool, value string) bool {
	if !sas && col.Type == "haven_labelled" {
		col.Type = col.Storage
		if col.Type == "double" && !strings.Contains(value, ".") {
			// OutDec affects labelled text. Validate the decimal separator
			// without changing the actual value-list operand.
			value = strings.Replace(value, ",", ".", 1)
		}
	}
	kind := gridKindOf(col)
	if kind == gridTextual || kind == gridCategory {
		return true
	}
	if sas {
		n, problem := queryBound(lang, datasession.Column{Type: "numeric"}, value)
		if problem == "" {
			// A large pasted ID must not silently select a neighbouring ID
			// when the SAS adapter parses its SQL literal as a double.
			raw := strings.Trim(value, " ")
			// A decimal just below an integer can also round to an ID
			// even inside the exactly representable integer range.
			if math.Abs(n) >= 1<<53 || n != 0 && n == math.Trunc(n) && strings.ContainsAny(raw, ".eE") {
				exact, ok := new(big.Rat).SetString(raw)
				return ok && exact.Cmp(new(big.Rat).SetFloat64(n)) == 0
			}
			if n == 0 {
				mantissa, _, _ := strings.Cut(strings.ToLower(raw), "e")
				return !strings.ContainsAny(mantissa, "123456789")
			}
			return true
		}
		if kind == gridNumber {
			return false
		}
	} else {
		if strings.Trim(value, " ") != value {
			return false
		}
		typ := strings.ToLower(col.Type)
		if typ == "integer" || typ == "integer64" {
			n, ok := gridInteger64Value(value)
			return ok && strconv.FormatInt(n, 10) == value && (typ == "integer64" || n > math.MinInt32 && n <= math.MaxInt32)
		}
		// R lists infinities for numbers, Date, POSIXt and hms. NaN, like
		// an actual NA, is covered by the separate missing predicate.
		if value == "Inf" || value == "-Inf" {
			return true
		}
	}
	_, problem := queryBound(lang, col, value)
	return problem == ""
}

// Parse one record per physical line. The generic CSV reader skips blank
// lines, which would silently drop missing observations in a pasted column.
// A quoted empty field is instead the actual R empty string.
func queryPasteField(line string, r *csv.Reader) (string, queryPasteIssue) {
	if line == "" {
		return "", queryPasteBlank
	}
	if len(line) > 3*512+2 || strings.ContainsRune(line, '\r') {
		return "", queryPasteInvalid
	}
	if strings.ContainsRune(line, '\t') {
		return "", queryPasteColumns
	}
	if r != nil {
		fields, err := r.Read()
		if err != nil {
			return "", queryPasteColumns
		}
		line = fields[0]
	}
	if !validQueryText(line) {
		return "", queryPasteInvalid
	}
	return line, queryPasteOK
}

func parseQueryPaste(lang i18n.Language, col datasession.Column, sas, literal bool, selected []string, text string) queryPasteResult {
	if len(text) > queryPasteBytes {
		return queryPasteResult{issue: queryPasteLarge}
	}
	if !queryPasteSupported(col, sas) {
		return queryPasteResult{issue: queryPasteType, line: 1}
	}
	text = strings.TrimPrefix(text, "\uFEFF")
	if text == "" {
		return queryPasteResult{}
	}
	text = strings.TrimSuffix(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	var reader *csv.Reader
	if !literal && strings.ContainsAny(text, ",\"") {
		reader = csv.NewReader(strings.NewReader(text))
		reader.FieldsPerRecord = 1
		reader.ReuseRecord = true
	}
	seen := make(map[string]bool, len(selected))
	for _, value := range selected {
		seen[value] = true
	}
	var result queryPasteResult
	line := 0
	for raw := range strings.SplitSeq(text, "\n") {
		line++
		value, issue := queryPasteField(raw, reader)
		if issue != queryPasteOK {
			return queryPasteResult{issue: issue, line: line}
		}
		if sas && strings.Trim(value, " ") == "" {
			return queryPasteResult{issue: queryPasteBlank, line: line}
		}
		if seen[value] {
			result.duplicates++
			continue
		}
		if !queryPasteMatchesType(lang, col, sas, value) {
			return queryPasteResult{issue: queryPasteType, line: line}
		}
		if len(selected)+len(result.additions) >= queryMaxValues {
			return queryPasteResult{issue: queryPasteLimit, line: line}
		}
		seen[value] = true
		result.additions = append(result.additions, strings.Clone(value))
	}
	return result
}
