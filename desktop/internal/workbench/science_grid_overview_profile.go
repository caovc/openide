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
	label        string
	compact      string // optional display only, never used for filtering or tooltips
	count        int
	others       int    // number of distinct values rolled up in this bin
	value        string // full returned text; empty for numeric bins and the rolled-up remainder
	truncated    bool
	lower, upper float64
}

type gridProfileFrequency struct {
	text  string
	count int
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
	ranks                          []gridProfileFrequency
	fences                         bool
	q1, q3, lowerFence, upperFence float64
	outside                        []string // returned text, row order
	outsidePreview                 string
	marked                         []bool // profiled rows strictly outside the fences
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
	return profileGridRows(page, index, mode, false, nil)
}

func (o *gridOverview) columnProfile(page *datasession.Table, index int) *gridColumnProfile {
	return profileGridRows(page, index, gridProfileModeOf(page.Columns[index]), o.sas, nil)
}

// A nil selection describes the entire loaded column. A selection is the
// exact set of loaded row indexes used for the metrics beside the chart.
// It needs the same bins, but no second exact mean or quartile calculation.
func profileGridRows(page *datasession.Table, index int, mode gridProfileMode, sas bool, selection []int) *gridColumnProfile {
	col := gridField(page, index+1)
	p := &gridColumnProfile{column: index, rows: len(page.Rows), mode: mode, nested: col.Nested}
	if selection != nil {
		p.rows = len(selection)
	}
	if p.nested || p.rows == 0 {
		return p
	}
	var numbers []float64
	var frequencies []gridProfileFrequency
	var groups map[string]int
	if mode == gridProfileValues {
		groups = make(map[string]int)
	}
	integer64 := strings.EqualFold(col.Type, "integer64")
	missing := gridMissingFor(col, sas)
	var samples []gridProfileSample
	for r := range p.rows {
		row := r
		if selection != nil {
			row = selection[r]
		}
		value, present := gridFieldValue(page, row, index+1)
		if !present {
			// A short row supplies no evidence of a missing value.
			p.incomplete = true
			return p
		}
		if missing.matches(value) {
			p.missing++
			continue
		}
		switch mode {
		case gridProfileNumbers:
			number, ok := gridProfileFinite(*value, integer64)
			if !ok {
				p.excluded++
				continue
			}
			if numbers == nil {
				numbers = make([]float64, 0, p.rows)
				if selection == nil {
					samples = make([]gridProfileSample, 0, p.rows)
				}
			}
			numbers = append(numbers, number)
			if selection == nil {
				samples = append(samples, gridProfileSample{row: r, text: *value, value: number})
			}
		case gridProfileValues:
			if integer64 {
				if _, ok := gridInteger64Value(*value); !ok {
					p.excluded++
					continue
				}
			}
			at, seen := groups[*value]
			if !seen {
				at = len(frequencies)
				// An ID-like column can have one category per loaded row.
				// Reserve the bounded page once if the first 64 rows
				// already have 32 categories. Small enums stay small.
				if at == 32 && r < 64 && p.rows > 64 {
					frequencies = slices.Grow(frequencies, p.rows-at)
					groups = make(map[string]int, p.rows)
					for i, freq := range frequencies {
						groups[freq.text] = i
					}
				}
				groups[*value] = at
				frequencies = append(frequencies, gridProfileFrequency{text: *value})
			}
			frequencies[at].count++
		}
		p.valid++
	}
	if p.valid > 0 {
		switch mode {
		case gridProfileNumbers:
			if selection == nil {
				p.summarizeNumbers(numbers)
				p.noteQuartileFences(samples, numbers)
			} else {
				p.minimum, p.maximum = slices.Min(numbers), slices.Max(numbers)
				p.binNumbers(numbers)
			}
		case gridProfileValues:
			p.summarizeValues(frequencies)
			if integer64 {
				for i, bin := range p.bins {
					// Numeric ID frequencies use the exact text, without string quotes.
					p.bins[i].label = bin.value
				}
			}
			if selection == nil && len(frequencies) > gridProfileBars {
				// Reuse the counts already built for this column. The
				// selection summary needs only its five compact bars.
				p.ranks = frequencies
			}
		}
	}
	return p
}

// noteQuartileFences records R type 7 quartiles of the finite values in this
// summary. Equality with a fence is inside, so a boundary sample is not marked.
// Non-finite and unrecognized numbers stay in excluded and are not outside.
func (p *gridColumnProfile) noteQuartileFences(samples []gridProfileSample, sorted []float64) {
	if len(samples) == 0 {
		return
	}
	// The histogram is complete. Reuse its input as sorting space,
	// leaving samples in the original loaded order for the marks.
	slices.Sort(sorted)
	p.fences = true
	p.q1 = gridQuantileType7(sorted, 0.25)
	p.q3 = gridQuantileType7(sorted, 0.75)
	iqr := p.q3 - p.q1
	spread := gridFenceScale * iqr
	p.lowerFence, p.upperFence = p.q1-spread, p.q3+spread
	if math.IsInf(spread, 1) {
		// As in the R profile, the spread can overflow while one fence
		// is still finite. Apply a full span and a half separately.
		p.lowerFence = (p.q1 - iqr) - 0.5*iqr
		p.upperFence = (p.q3 + iqr) + 0.5*iqr
	}
	p.lowerFence = max(-math.MaxFloat64, p.lowerFence)
	p.upperFence = min(math.MaxFloat64, p.upperFence)
	for _, sample := range samples {
		if sample.value >= p.lowerFence && sample.value <= p.upperFence {
			continue
		}
		p.outside = append(p.outside, sample.text)
		if p.marked == nil && p.rows > 0 {
			p.marked = make([]bool, p.rows)
		}
		if sample.row >= 0 && sample.row < len(p.marked) {
			p.marked[sample.row] = true
		}
	}
	p.outsidePreview = p.outsideLabel()
}

// Bound both the number and size of examples in the popover. The complete
// returned text and row marks remain available for selection and copy.
func (p *gridColumnProfile) outsideLabel() string {
	var examples [4]string
	n := min(len(p.outside), 3)
	for i, value := range p.outside[:n] {
		examples[i] = gridShortLabel(value, 24)
	}
	if len(p.outside) > n {
		examples[n] = "…"
		n++
	}
	return strings.Join(examples[:n], ", ")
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

// Only the active summary paints the loaded cells. A separate column read
// (the legacy bridge) has its own row order and cannot supply these marks.
func (g *scienceGrid) outlierColumn() (int, bool) {
	p := g.overview.profile
	if !g.overview.open || p == nil || !p.fences || p.loading || len(p.marked) == 0 ||
		p.scope != gridProfileScopeLoaded && p.remote == nil || g.stale || g.page == nil || g.page.Stale {
		return 0, false
	}
	column := p.local + 1
	if column < 1 || !g.columnShown(column) {
		return 0, false
	}
	return column, true
}

// A session answer marks a loaded cell only via an explicit source row ID.
func (g *scienceGrid) outlierCell(row, column int) bool {
	active, ok := g.outlierColumn()
	if !ok || active != column {
		return false
	}
	marks := g.overview.profile.marked
	return row >= 0 && row < len(marks) && marks[row]
}

// Parse the original decimal token. bit64 reserves -2^63 for NA.
func gridInteger64Value(text string) (int64, bool) {
	n, err := strconv.ParseInt(strings.Trim(text, " "), 10, 64)
	return n, err == nil && n != math.MinInt64
}

// Counts, bins and row selection must exclude the same values. A large
// integer64 can lose its identity when converted to a double.
func gridProfileFinite(text string, integer64 bool) (float64, bool) {
	if integer64 {
		n, ok := gridInteger64Value(text)
		return float64(n), ok && n > -(1<<53) && n < 1<<53
	}
	return gridProfileNumber(text)
}

func gridProfileNumber(text string) (float64, bool) {
	// Do not silently reinterpret localized formats or Go's hex notation.
	if len(text) > 128 || strings.ContainsAny(text, "xX_") {
		return 0, false
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	return v, err == nil && !math.IsInf(v, 0) && !math.IsNaN(v)
}

func gridNumericBin(lo, hi float64, count int, last bool) gridProfileBin {
	label := profileNumberText(lo)
	var compact string
	if lo != hi {
		close := ")"
		if last {
			close = "]"
		}
		label = "[" + label + ", " + profileNumberText(hi) + close
		// Avoid filling a narrow chart with binary64 interpolation noise.
		// Adjacent doubles can round to the same decimal. Never render
		// an interval as empty when its endpoints really differ.
		if len(label) > 16 {
			a, b := strconv.FormatFloat(lo, 'g', 6, 64), strconv.FormatFloat(hi, 'g', 6, 64)
			if a != b && len(a)+len(b)+7 < len(label) {
				compact = "≈[" + a + ", " + b + close
			}
		}
	}
	return gridProfileBin{label: label, compact: compact, count: count, lower: lo, upper: hi}
}

func (p *gridColumnProfile) summarizeNumbers(values []float64) {
	// An exact accumulator avoids overflow and cancellation for mixed-scale
	// doubles. A binary64 value spans bits -1074 through 1023, and a window
	// of at most 1,500 observations needs eleven additional carry bits.
	var sum, term big.Float
	sum.SetPrec(2112)
	p.minimum, p.maximum = values[0], values[0]
	for _, v := range values {
		p.minimum = min(p.minimum, v)
		p.maximum = max(p.maximum, v)
		sum.Add(&sum, term.SetFloat64(v))
	}
	p.mean, _ = sum.Quo(&sum, term.SetInt64(int64(len(values)))).Float64()
	p.binNumbers(values)
}

func (p *gridColumnProfile) binNumbers(values []float64) {
	lo, hi := p.minimum, p.maximum
	if lo == hi {
		p.bins = []gridProfileBin{gridNumericBin(lo, hi, len(values), true)}
		return
	}
	// Match R's rounded products before addition. Interpolation across
	// zero can move integer boundaries by one ulp, so use it only if
	// subtracting opposite extremes overflowed the span.
	span := hi - lo
	edges := []float64{lo}
	for i := 1; i < gridProfileBars; i++ {
		f := float64(i) / gridProfileBars
		boundary := lo + float64(span*f)
		if math.IsInf(span, 0) {
			boundary = float64(lo*(1-f)) + float64(hi*f)
		}
		if boundary > edges[len(edges)-1] && boundary < hi {
			edges = append(edges, boundary)
		}
	}
	edges = append(edges, hi)
	p.bins = make([]gridProfileBin, len(edges)-1)
	for i := range p.bins {
		p.bins[i] = gridNumericBin(edges[i], edges[i+1], 0, i == len(p.bins)-1)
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

func (p *gridColumnProfile) summarizeValues(values []gridProfileFrequency) {
	// Keep the most frequent values in first-seen order for ties. A
	// high-cardinality column only needs five ranks, not a full sort.
	var top [gridProfileBars]gridProfileFrequency
	for _, v := range values {
		at := len(top) - 1
		if v.count <= top[at].count {
			continue
		}
		for at > 0 && v.count > top[at-1].count {
			top[at] = top[at-1]
			at--
		}
		top[at] = v
	}
	p.distinct = len(values)
	n := p.distinct
	if n > gridProfileBars {
		n = gridProfileBars - 1
	}
	p.bins = make([]gridProfileBin, 0, min(p.distinct, gridProfileBars))
	remaining := p.valid
	for _, v := range top[:n] {
		p.addProfileValue(gridProfileBin{label: v.text, count: v.count})
		remaining -= v.count
	}
	if n < p.distinct {
		p.bins = append(p.bins, gridProfileBin{others: p.distinct - n, count: remaining})
	}
}

func (p *gridColumnProfile) addProfileValue(bin gridProfileBin) {
	if bin.truncated {
		// This is only a prefix. Never suggest its tail is the real
		// suffix or store it as a filter operand.
		p.shortened = true
		prefix := gridShortLabel(bin.label, 47)
		if prefix == bin.label {
			prefix += "…"
		}
		bin.label = strconv.Quote(prefix)
		p.bins = append(p.bins, bin)
		return
	}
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

func gridProfilePercent(count, total int) string {
	if total == 0 {
		return ""
	}
	rate := strconv.FormatFloat(100*float64(count)/float64(total), 'f', 1, 64)
	// A single observation among 100,000 still exists. Likewise, one
	// missing value prevents a nearly complete column from showing 100%.
	switch {
	case rate == "0.0" && count > 0:
		return "<0.1%"
	case rate == "100.0" && count < total:
		return ">99.9%"
	}
	return strings.TrimSuffix(rate, ".0") + "%"
}
