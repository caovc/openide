package workbench

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
)

// The first option is the default for a new rule. Leave queryOperators alone:
// SAS tasks use that smaller set and only have one text field per condition.
var (
	queryTextOps    = []string{"contains", "not_contains", "starts", "ends", "eq", "ne", "in", "not_in", "missing", "present"}
	queryOrderedOps = []string{"eq", "ne", "gt", "ge", "lt", "le", "between", "in", "not_in", "missing", "present"}
	queryBooleanOps = []string{"eq", "ne", "missing", "present"}
	queryOtherOps   = []string{"contains", "not_contains", "starts", "ends", "eq", "ne", "gt", "ge", "lt", "le", "between", "in", "not_in", "missing", "present"}
	queryBooleans   = []string{"TRUE", "FALSE"}
)

func cloneQueryFilters(filters []datasession.Filter) []datasession.Filter {
	out := slices.Clone(filters)
	for i := range out {
		out[i].Values = slices.Clone(out[i].Values)
	}
	return out
}

func (q *scienceQuery) kind(column int) gridColumnKind {
	return gridKindOf(q.queryColumn(column))
}

func queryOpsFor(kind gridColumnKind) []string {
	switch kind {
	case gridNumber, gridDate, gridTime, gridDateTime:
		return queryOrderedOps
	case gridBoolean:
		return queryBooleanOps
	case gridTextual, gridCategory:
		return queryTextOps
	default:
		return queryOtherOps
	}
}

func (q *scienceQuery) operators(rule datasession.Filter) []string {
	ops := queryOpsFor(q.kind(rule.Column))
	for _, old := range q.legacy {
		if old.Column == rule.Column && old.Op == rule.Op {
			return append(slices.Clip(ops), rule.Op)
		}
	}
	return ops
}

func (q *scienceQuery) newFilter(column int) datasession.Filter {
	kind := q.kind(column)
	rule := datasession.Filter{Column: column, Op: queryOpsFor(kind)[0]}
	if kind == gridBoolean {
		rule.Value = queryBooleans[0]
	}
	return rule
}

// A change between in and not_in preserves the user's choices. Other shapes
// must not leak hidden operands into the next edit or the interpreter request.
func trimQueryFilter(rule *datasession.Filter) {
	if rule.Op != "between" {
		rule.Upper = ""
	}
	if rule.Op == "in" || rule.Op == "not_in" {
		rule.Value = ""
	} else {
		rule.Values = nil
		if !queryHasValue(rule.Op) {
			rule.Value = ""
		}
	}
}

func (q *scienceQuery) filterProblem(lang i18n.Language, rule datasession.Filter) string {
	if !slices.Contains(q.operators(rule), rule.Op) {
		return i18n.Shared(lang, "desktop.scienceQuery.invalidOperator")
	}
	switch rule.Op {
	case "missing", "present":
		return ""
	case "in", "not_in":
		if len(rule.Values) == 0 || len(rule.Values) > queryMaxValues {
			return i18n.Shared(lang, "desktop.scienceQuery.invalidSelection")
		}
		// The lookup returns display strings. The empty string is distinct
		// from a missing value, which has a separate operator.
		seen := make(map[string]bool, len(rule.Values))
		for _, value := range rule.Values {
			if !validQueryText(value) {
				return i18n.Shared(lang, "desktop.scienceQuery.invalidValue")
			}
			if seen[value] {
				return i18n.Shared(lang, "desktop.scienceQuery.invalidSelection")
			}
			seen[value] = true
		}
		return ""
	case "between":
		if rule.Value == "" || rule.Upper == "" {
			return i18n.Shared(lang, "desktop.scienceQuery.incompleteRange")
		}
	}
	if !validQueryText(rule.Value) || rule.Op == "between" && !validQueryText(rule.Upper) {
		return i18n.Shared(lang, "desktop.scienceQuery.invalidValue")
	}
	if rule.Value == "" && rule.Op != "eq" && rule.Op != "ne" {
		return i18n.Shared(lang, "desktop.scienceQuery.emptyValue")
	}
	if rule.Op == "contains" {
		return "" // Also allowed on older numeric conditions.
	}
	column := q.queryColumn(rule.Column)
	if column.Type == "integer64" {
		// Parse before any float conversion. bit64 reserves -2^63 for NA.
		lo, err := strconv.ParseInt(strings.Trim(rule.Value, " "), 10, 64)
		if err != nil || lo == math.MinInt64 {
			return i18n.Shared(lang, "desktop.scienceQuery.invalidInteger64")
		}
		if rule.Op == "between" {
			hi, err := strconv.ParseInt(strings.Trim(rule.Upper, " "), 10, 64)
			if err != nil || hi == math.MinInt64 {
				return i18n.Shared(lang, "desktop.scienceQuery.invalidInteger64")
			}
			if hi < lo {
				return i18n.Shared(lang, "desktop.scienceQuery.invertedRange")
			}
		}
		return ""
	}
	lo, problem := queryBound(lang, column, rule.Value)
	if problem != "" || rule.Op != "between" {
		return problem
	}
	hi, problem := queryBound(lang, column, rule.Upper)
	if problem != "" {
		return problem
	}
	if hi < lo || hi == lo && queryIsDuration(column) && queryDurationNanos(rule.Upper) < queryDurationNanos(rule.Value) {
		return i18n.Shared(lang, "desktop.scienceQuery.invertedRange")
	}
	return ""
}

// R hms is a signed duration. It may span days, unlike a time of day in
// a SAS column. The R integration reads fractional seconds to nine digits.
var queryDurationPattern = regexp.MustCompile(`^[+-]?[0-9]{2,}:[0-5][0-9]:[0-5][0-9]([.][0-9]{1,9})?$`)

// Keep the seconds and fractional key separate as in duration_filter_bounds
// in the R session. A float64 cannot distinguish adjacent nanoseconds in
// long intervals, even when their whole seconds differ across a boundary.
func queryDurationWholeSeconds(value string) (float64, bool) {
	if !queryDurationPattern.MatchString(value) {
		return 0, false
	}
	clock, _, _ := strings.Cut(value, ".")
	parts := strings.Split(strings.TrimLeft(clock, "+-"), ":")
	hours, err := strconv.ParseFloat(parts[0], 64)
	minutes, _ := strconv.ParseFloat(parts[1], 64)
	seconds, _ := strconv.ParseFloat(parts[2], 64)
	total := hours*3600 + minutes*60 + seconds
	if strings.HasPrefix(value, "-") {
		total = -total
	}
	return total, err == nil && !math.IsInf(total, 0)
}

// Called only when both duration strings have passed validation.
func queryDurationNanos(value string) int {
	_, fraction, ok := strings.Cut(value, ".")
	if !ok {
		return 0
	}
	nanos, _ := strconv.Atoi((fraction + "000000000")[:9])
	if strings.HasPrefix(value, "-") {
		return -nanos
	}
	return nanos
}

func queryIsDuration(column datasession.Column) bool {
	return strings.EqualFold(strings.TrimSpace(column.Type), "hms")
}

// ISO inputs have second precision. Compare their components in UTC, without
// interpreting an unzoned wall time in the desktop's local time zone.
func queryBound(lang i18n.Language, column datasession.Column, value string) (float64, string) {
	var layout, problem string
	kind := gridKindOf(column)
	switch kind {
	case gridNumber:
		value = strings.Trim(value, " ")
		n, err := strconv.ParseFloat(value, 64)
		if err != nil || strings.ContainsAny(value, "xX_") || math.IsNaN(n) || math.IsInf(n, 0) {
			return 0, i18n.Shared(lang, "desktop.scienceQuery.invalidNumber")
		}
		return n, ""
	case gridBoolean:
		if !slices.Contains(queryBooleans, value) {
			return 0, i18n.Shared(lang, "desktop.scienceQuery.invalidBoolean")
		}
		return 0, ""
	case gridDate:
		layout, problem = time.DateOnly, i18n.Shared(lang, "desktop.scienceQuery.invalidDate")
	case gridTime:
		if queryIsDuration(column) {
			if seconds, ok := queryDurationWholeSeconds(value); ok {
				return seconds, ""
			}
			return 0, i18n.Shared(lang, "desktop.scienceQuery.invalidDuration")
		}
		layout, problem = time.TimeOnly, i18n.Shared(lang, "desktop.scienceQuery.invalidTime")
	case gridDateTime:
		layout, problem = time.DateTime, i18n.Shared(lang, "desktop.scienceQuery.invalidDateTime")
	default:
		return 0, ""
	}
	t, err := time.Parse(layout, value)
	if err != nil || t.Format(layout) != value || kind != gridTime && t.Year() == 0 {
		return 0, problem
	}
	return float64(t.Unix()), ""
}
