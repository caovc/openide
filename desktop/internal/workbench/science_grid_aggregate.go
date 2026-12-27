package workbench

import (
	"math"
	"math/big"
	"slices"
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
)

type gridMetric uint8

const (
	metricDefault gridMetric = iota
	metricCount
	metricValid
	metricMissing
	metricExcluded
	metricSum
	metricMean
	metricMedian
	metricMin
	metricMax
	metricEnd
)

type gridAggregatePane uint8

const (
	gridSelectionSummary gridAggregatePane = iota
	gridSelectionBars
	gridSelectionScatter
)

// The accepted table is immutable. A row identity snapshot supports
// single-column statistics and, only on request, a plot of paired values.
type gridAggregate struct {
	open, sas           bool
	pane                gridAggregatePane
	chart               *gridAggregateChart
	barsMode            gridProfileMode
	scatter             *gridScatter
	scope               string
	page                *datasession.Table
	lang                i18n.Language
	rows                []int
	first, last, column int
	order               *gridCellOrder
	columns             []int
	names               []string
	pinned              gridMetric
	values              [metricEnd]string
	note, summary, hint string
}

func (s *gridAggregate) reset() {
	*s = gridAggregate{pinned: s.pinned}
}

func (s *gridAggregate) matches(g *scienceGrid, first, last int) bool {
	if s.page != g.page || s.lang != g.language || s.first != first || s.last != last || s.order != g.cells.order || len(s.rows) != g.selected.Len() {
		return false
	}
	// Equal-sized disjoint selections can differ even when their bounds
	// are the same. Membership is cheap and never touches the cell data.
	for _, row := range s.rows {
		if !g.selected.Has(row) {
			return false
		}
	}
	return true
}

func (s *gridAggregate) sync(g *scienceGrid) bool {
	if g.stale || g.page == nil || g.selected.Len() == 0 || len(g.page.Columns) == 0 || g.cells.dragging {
		if s.page != nil {
			s.reset()
		}
		return false
	}
	first, last := g.cellColumns()
	if first < 1 || last > gridFieldCount(g.page) || first > last {
		s.reset()
		return false
	}
	if s.matches(g, first, last) {
		return true
	}
	return s.collect(g, first, last)
}

func (s *gridAggregate) collect(g *scienceGrid, first, last int) bool {
	if s.page != g.page || s.lang != g.language || s.first != first || s.last != last || s.order != g.cells.order {
		s.columns = s.columns[:0]
		s.names = s.names[:0]
		for pos := first; pos <= last; pos++ {
			n := g.selectedColumn(pos)
			s.columns = append(s.columns, n)
			s.names = append(s.names, "#"+strconv.Itoa(gridFieldNumber(g.page, n))+"  "+g.titles[n])
		}
		s.column = g.selectedColumn(first)
		if g.columnSelected(g.active) {
			s.column = g.active
		}
	}
	s.page, s.lang, s.first, s.last, s.order = g.page, g.language, first, last, g.cells.order
	s.rows = s.rows[:0]
	for row := range g.Len() {
		if g.selected.Has(row) {
			s.rows = append(s.rows, row)
		}
	}
	if len(s.rows) != g.selected.Len() {
		s.reset()
		return false
	}
	s.calculate()
	return true
}

func (s *gridAggregate) calculate() {
	s.chart = nil
	s.scatter = nil
	s.values = [metricEnd]string{}
	s.note = ""
	s.values[metricCount] = strconv.Itoa(len(s.rows))
	s.scope = i18n.SharedFormat(s.lang, "desktop.science.grid.aggregate.selected", map[string]string{"count": s.values[metricCount]})
	defer s.describe()
	col := gridField(s.page, s.column)
	s.barsMode = gridProfileModeOf(col)
	if col.Nested {
		s.note = i18n.Shared(s.lang, "desktop.science.grid.profile.nested")
		return
	}
	kind := gridKindOf(col)
	integer64 := kind == gridNumber && strings.EqualFold(col.Type, "integer64")
	rule := gridMissingFor(col, s.sas)
	var numbers []float64
	var integers []int64
	if integer64 {
		integers = make([]int64, 0, len(s.rows))
	} else if kind == gridNumber {
		numbers = make([]float64, 0, len(s.rows))
	}
	missing, excluded := 0, 0
	for _, row := range s.rows {
		v, present := gridFieldValue(s.page, row, s.column)
		if !present {
			s.note = i18n.Shared(s.lang, "desktop.science.grid.profile.incomplete")
			return
		}
		if rule.matches(v) {
			missing++
			continue
		}
		if integer64 {
			n, ok := gridInteger64Value(*v)
			if !ok {
				excluded++
				continue
			}
			integers = append(integers, n)
		} else if kind == gridNumber {
			n, ok := gridProfileNumber(*v)
			if !ok {
				excluded++
				continue
			}
			numbers = append(numbers, n)
		}
	}
	s.values[metricValid] = strconv.Itoa(len(s.rows) - missing - excluded)
	s.values[metricMissing] = strconv.Itoa(missing)
	if excluded > 0 {
		s.values[metricExcluded] = strconv.Itoa(excluded)
		s.note = i18n.Shared(s.lang, "desktop.science.grid.aggregate.unusable")
	} else if s.barsMode == gridProfileValues {
		s.note = i18n.Shared(s.lang, "desktop.science.grid.aggregate.frequencyHint")
	} else if kind != gridNumber {
		s.note = i18n.Shared(s.lang, "desktop.science.grid.profile.countsOnly")
	} else if len(numbers) == 0 && len(integers) == 0 {
		s.note = i18n.Shared(s.lang, "desktop.science.grid.aggregate.noNumbers")
	}
	if len(integers) > 0 {
		s.integer64Metrics(integers)
		return
	}
	if len(numbers) == 0 {
		return
	}
	slices.Sort(numbers)
	// Accumulate all finite binary64 values exactly, including cancellation
	// across large exponents. An even median must not overflow on addition.
	var sum, term big.Float
	sum.SetPrec(2112)
	format := gridAggregateInteger
	for _, value := range numbers {
		sum.Add(&sum, term.SetFloat64(value))
		if math.Abs(value) >= 1<<53 || !term.IsInt() {
			format = gridAggregateNumber
		}
	}
	s.values[metricSum] = format(&sum)
	s.values[metricMean] = format(sum.Quo(&sum, term.SetInt64(int64(len(numbers)))))
	s.values[metricMin] = format(term.SetFloat64(numbers[0]))
	s.values[metricMax] = format(term.SetFloat64(numbers[len(numbers)-1]))
	middle := len(numbers) / 2
	sum.SetFloat64(numbers[middle])
	if len(numbers)%2 == 0 {
		sum.Add(&sum, term.SetFloat64(numbers[middle-1]))
		sum.Quo(&sum, term.SetInt64(2))
	}
	s.values[metricMedian] = format(&sum)
}

// Keep integer64 exact even when the total overflows int64 or the middle
// pair contains adjacent IDs above 2^53. Build frequencies only on demand.
func (s *gridAggregate) integer64Metrics(values []int64) {
	slices.Sort(values)
	lo, hi := values[0], values[len(values)-1]
	s.values[metricMin], s.values[metricMax] = strconv.FormatInt(lo, 10), strconv.FormatInt(hi, 10)
	if lo <= -(1<<53) || hi >= 1<<53 {
		s.barsMode = gridProfileValues
	}
	var sum, term big.Int
	for _, value := range values {
		sum.Add(&sum, term.SetInt64(value))
	}
	s.values[metricSum] = sum.String()
	var ratio big.Rat
	ratio.SetFrac(&sum, term.SetInt64(int64(len(values))))
	places, exact := ratio.FloatPrec()
	if !exact || places > 16 {
		places = 16
		if s.note != "" {
			s.note += "\n"
		}
		s.note += i18n.Shared(s.lang, "desktop.science.grid.aggregate.roundedMean")
	}
	s.values[metricMean] = ratio.FloatString(places)
	mid := len(values) / 2
	if len(values)%2 != 0 {
		s.values[metricMedian] = strconv.FormatInt(values[mid], 10)
		return
	}
	sum.SetInt64(values[mid-1])
	sum.Add(&sum, term.SetInt64(values[mid]))
	ratio.SetFrac(&sum, term.SetInt64(2))
	places, _ = ratio.FloatPrec()
	s.values[metricMedian] = ratio.FloatString(places)
}

// Exact integer inputs can still yield sums above 2^53 and half-integer
// medians above 2^52. Format before any binary64 conversion. Only the mean
// can have a repeating decimal, so bound its fractional digits.
func gridAggregateInteger(value *big.Float) string {
	if value.IsInt() {
		return value.Text('f', 0)
	}
	return strings.TrimRight(strings.TrimRight(value.Text('f', 16), "0"), ".")
}

func gridAggregateNumber(value *big.Float) string {
	v, _ := value.Float64()
	if math.IsInf(v, 0) || v == 0 && value.Sign() != 0 {
		return value.Text('g', 17)
	}
	return profileNumberText(v)
}

func (id gridMetric) label(lang i18n.Language) string {
	switch id {
	case metricCount:
		return i18n.Shared(lang, "desktop.science.grid.aggregate.count")
	case metricValid:
		return i18n.Shared(lang, "desktop.science.grid.aggregate.valid")
	case metricMissing:
		return i18n.Shared(lang, "desktop.science.grid.profile.missing")
	case metricExcluded:
		return i18n.Shared(lang, "desktop.science.grid.aggregate.excluded")
	case metricSum:
		return i18n.Shared(lang, "desktop.science.grid.aggregate.sum")
	case metricMean:
		return i18n.Shared(lang, "desktop.science.grid.profile.mean")
	case metricMedian:
		return i18n.Shared(lang, "desktop.science.grid.aggregate.median")
	case metricMin:
		return i18n.Shared(lang, "desktop.science.grid.profile.minimum")
	case metricMax:
		return i18n.Shared(lang, "desktop.science.grid.profile.maximum")
	}
	return ""
}

func (s *gridAggregate) describe() {
	metrics := []gridMetric{metricValid, metricSum, metricMean}
	if s.values[s.pinned] != "" {
		metrics = []gridMetric{s.pinned}
	} else if s.values[metricValid] == "" {
		metrics = []gridMetric{metricCount}
	} else if s.values[metricSum] == "" {
		metrics = []gridMetric{metricValid, metricMissing, metricExcluded}
	}
	parts := make([]string, 0, 4)
	if s.last > s.first {
		parts = append(parts, "#"+strconv.Itoa(gridFieldNumber(s.page, s.column)))
	}
	for _, id := range metrics {
		if value := s.values[id]; value != "" {
			parts = append(parts, id.label(s.lang)+" "+value)
		}
	}
	s.summary = strings.Join(parts, "  ·  ")
	s.hint = i18n.Shared(s.lang, "desktop.science.grid.aggregate.scope") + "\n" + s.names[slices.Index(s.columns, s.column)] + "\n" + s.summary
	if s.note != "" {
		s.hint += "\n" + s.note
	}
}
