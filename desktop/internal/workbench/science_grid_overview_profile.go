package workbench

import (
	"math"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/datasession"
)

const (
	gridProfileBars = 5
	// gridFenceScale is Tukey's 1.5 IQR multiplier. A finite value on the
	// fence stays inside; only a value strictly beyond it is outside.
	gridFenceScale = 1.5
)

type gridProfileMode uint8

const (
	gridProfileCounts gridProfileMode = iota
	gridProfileNumbers
	gridProfileValues
)

type gridProfileBin struct {
	label  string
	count  int
	others int    // number of distinct values rolled up in this bin
	value  string // full returned text; empty for numeric bins and the rolled-up remainder
}

type gridColumnProfile struct {
	column, rows                   int
	mode                           gridProfileMode
	nested, incomplete             bool
	valid, missing, excluded       int
	minimum, mean, maximum         float64
	distinct                       int
	shortened                      bool
	bins                           []gridProfileBin
	fences                         bool
	q1, q3, lowerFence, upperFence float64
	outside                        []string // returned text, row order
	marked                         []bool   // profiled rows strictly outside the fences
}

// A finite number kept for the quartile fences, with the returned text and
// its row on the profiled page.
type gridProfileSample struct {
	row   int
	text  string
	value float64
}

// R's cell_text keeps double NaN visible, although is.na includes it.
// Complex NA/NaN already arrive as nil. Never infer missingness from
// literal strings such as "", "NA" or "NaN" in a character or factor column.
func gridRDouble(col datasession.Column) bool {
	return col.Length == 0 && (col.Storage == "double" ||
		col.Storage == "" && (col.Type == "numeric" || col.Type == "double"))
}

// Count only the requested column of the accepted page. Numeric input is
// the provider's text, before the grid shortens long cells for rendering.
func profileGridColumn(page *datasession.Table, index int, mode gridProfileMode) *gridColumnProfile {
	col := page.Columns[index]
	p := &gridColumnProfile{column: index, rows: len(page.Rows), mode: mode, nested: col.Nested}
	if p.nested || p.rows == 0 {
		return p
	}
	var numbers []float64
	var frequencies []gridProfileBin
	var groups map[string]int
	if mode == gridProfileNumbers {
		numbers = make([]float64, 0, p.rows)
	} else if mode == gridProfileValues {
		groups = make(map[string]int)
	}
	integer64 := strings.EqualFold(col.Type, "integer64")
	rDouble := gridRDouble(col)
	var samples []gridProfileSample
	for r, row := range page.Rows {
		if index >= len(row) {
			// A short row supplies no evidence of a missing value.
			p.incomplete = true
			return p
		}
		value := row[index]
		if value == nil || rDouble && *value == "NaN" {
			p.missing++
			continue
		}
		switch mode {
		case gridProfileNumbers:
			number, ok := gridProfileNumber(*value)
			if !ok || integer64 && math.Abs(number) >= 1<<53 {
				p.excluded++
				continue
			}
			numbers = append(numbers, number)
			samples = append(samples, gridProfileSample{row: r, text: *value, value: number})
		case gridProfileValues:
			at, seen := groups[*value]
			if !seen {
				at = len(frequencies)
				groups[*value] = at
				frequencies = append(frequencies, gridProfileBin{label: *value})
			}
			frequencies[at].count++
		}
		p.valid++
	}
	if p.valid > 0 {
		switch mode {
		case gridProfileNumbers:
			p.summarizeNumbers(numbers)
			p.noteQuartileFences(samples, p.rows)
		case gridProfileValues:
			p.summarizeValues(frequencies)
		}
	}
	return p
}

// noteQuartileFences records R type 7 quartiles of the finite values in this
// summary. Equality with a fence is inside, so a boundary sample is not marked.
// Non-finite and unrecognized numbers stay in excluded and are not outside.
func (p *gridColumnProfile) noteQuartileFences(samples []gridProfileSample, rows int) {
	if len(samples) == 0 {
		return
	}
	sorted := make([]float64, len(samples))
	for i, sample := range samples {
		sorted[i] = sample.value
	}
	slices.Sort(sorted)
	p.fences = true
	p.q1 = gridQuantileType7(sorted, 0.25)
	p.q3 = gridQuantileType7(sorted, 0.75)
	iqr := p.q3 - p.q1
	p.lowerFence = p.q1 - gridFenceScale*iqr
	p.upperFence = p.q3 + gridFenceScale*iqr
	for _, sample := range samples {
		if sample.value >= p.lowerFence && sample.value <= p.upperFence {
			continue
		}
		p.outside = append(p.outside, sample.text)
		if p.marked == nil && rows > 0 {
			p.marked = make([]bool, rows)
		}
		if sample.row >= 0 && sample.row < len(p.marked) {
			p.marked[sample.row] = true
		}
	}
}

func (p *gridColumnProfile) outsideLabel() string {
	return strings.Join(p.outside, ", ")
}

// gridQuantileType7 is R's default sample quantile. h is a 1-based position,
// and the result interpolates the two surrounding order statistics.
func gridQuantileType7(sorted []float64, p float64) float64 {
	n := len(sorted)
	if n == 1 {
		return sorted[0]
	}
	h := 1 + float64(n-1)*p
	j := int(math.Floor(h))
	if j < 1 {
		return sorted[0]
	}
	if j >= n {
		return sorted[n-1]
	}
	g := h - float64(j)
	if g == 0 {
		return sorted[j-1]
	}
	return (1-g)*sorted[j-1] + g*sorted[j]
}

// outlierColumn is the open page summary's column when any finite value is
// strictly outside its fences. Another scope does not mark this page.
func (g *scienceGrid) outlierColumn() (int, bool) {
	p := g.overview.profile
	if !g.overview.open || p == nil || !p.fences || p.scope != gridProfileScopeLoaded || p.loading || len(p.marked) == 0 {
		return 0, false
	}
	column := p.local + 1
	if column < 1 || !g.columnShown(column) {
		return 0, false
	}
	return column, true
}

// outlierCell reports a loaded cell strictly outside the open page summary's
// fences. A value on the fence is unmarked, and another scope's rows are not
// painted onto this page.
func (g *scienceGrid) outlierCell(row, column int) bool {
	p := g.overview.profile
	if !g.overview.open || p == nil || !p.fences || p.scope != gridProfileScopeLoaded || p.loading {
		return false
	}
	if column != p.local+1 || row < 0 || row >= len(p.marked) {
		return false
	}
	return p.marked[row]
}

func gridProfileNumber(text string) (float64, bool) {
	// Do not silently reinterpret localized formats or Go's hex notation.
	if len(text) > 128 || strings.ContainsAny(text, "xX_") {
		return 0, false
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	return v, err == nil && !math.IsInf(v, 0) && !math.IsNaN(v)
}

func (p *gridColumnProfile) summarizeNumbers(values []float64) {
	// An exact accumulator avoids overflow and cancellation for mixed-scale
	// doubles. A binary64 value spans bits -1074 through 1023, and a page
	// of at most 500 observations needs nine additional carry bits.
	var sum, term big.Float
	sum.SetPrec(2112)
	p.minimum, p.maximum = values[0], values[0]
	for _, v := range values {
		p.minimum = min(p.minimum, v)
		p.maximum = max(p.maximum, v)
		sum.Add(&sum, term.SetFloat64(v))
	}
	p.mean, _ = sum.Quo(&sum, term.SetInt64(int64(len(values)))).Float64()
	lo, hi := p.minimum, p.maximum
	if lo == hi {
		p.bins = []gridProfileBin{{label: profileNumberText(lo), count: len(values)}}
		return
	}
	// Interpolate across zero without subtracting opposite extremes.
	// Adjacent representable numbers may have fewer than five intervals.
	edges := []float64{lo}
	for i := 1; i < gridProfileBars; i++ {
		f := float64(i) / gridProfileBars
		boundary := lo + (hi-lo)*f
		if lo < 0 && hi > 0 {
			boundary = lo*(1-f) + hi*f
		}
		if boundary > edges[len(edges)-1] && boundary < hi {
			edges = append(edges, boundary)
		}
	}
	edges = append(edges, hi)
	p.bins = make([]gridProfileBin, len(edges)-1)
	for i := range p.bins {
		close := ")"
		if i == len(p.bins)-1 {
			close = "]"
		}
		p.bins[i].label = "[" + profileNumberText(edges[i]) + ", " + profileNumberText(edges[i+1]) + close
	}
	for _, v := range values {
		i := 0
		for i < len(p.bins)-1 && v >= edges[i+1] {
			i++
		}
		p.bins[i].count++
	}
}

func profileNumberText(number float64) string {
	return strconv.FormatFloat(number, 'g', -1, 64)
}

func (p *gridColumnProfile) summarizeValues(values []gridProfileBin) {
	// Preserve first appearance for ties, including high-cardinality IDs.
	slices.SortStableFunc(values, func(a, b gridProfileBin) int { return b.count - a.count })
	p.distinct = len(values)
	n := len(values)
	if n > gridProfileBars {
		n = gridProfileBars - 1
	}
	for _, bin := range values[:n] {
		// Count full strings before clipping. Quote control characters,
		// whitespace and empty strings so that they remain recognizable.
		// Retain suffixes to distinguish long names with the same prefix.
		// Keep the unclipped text so a frequency can preview a condition.
		bin.value = bin.label
		count, prefix := 0, 0
		for i := range bin.label {
			if count == 35 {
				prefix = i
			}
			if count == 48 {
				end := len(bin.label)
				for range 12 {
					_, n := utf8.DecodeLastRuneInString(bin.label[:end])
					end -= n
				}
				bin.label = bin.label[:prefix] + "…" + bin.label[end:]
				p.shortened = true
				break
			}
			count++
		}
		bin.label = strconv.Quote(bin.label)
		p.bins = append(p.bins, bin)
	}
	if n < len(values) {
		other := gridProfileBin{others: len(values) - n}
		for _, b := range values[n:] {
			other.count += b.count
		}
		p.bins = append(p.bins, other)
	}
}

func gridProfilePercent(count, total int) string {
	if total == 0 {
		return ""
	}
	rate := 100 * float64(count) / float64(total)
	return strings.TrimSuffix(strconv.FormatFloat(rate, 'f', 1, 64), ".0") + "%"
}
