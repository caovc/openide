package datasession

import (
	"errors"
	"slices"
)

// ErrFilterGroup means the filters are not a valid parenthesized expression.
// The R session rejects the same shapes before it reads any row.
var ErrFilterGroup = errors.New("invalid filter group")

// NormalizeFilterGroups returns a copy whose first term does not open with
// OR and whose group members agree on the connector outside the parentheses.
// Dropping a paused partner can leave the next member's interior OR flag on
// a term that is now first; that flag is not a join to the previous term.
func NormalizeFilterGroups(filters []Filter) []Filter {
	if len(filters) == 0 {
		return nil
	}
	out := slices.Clone(filters)
	for i := range out {
		out[i].Values = slices.Clone(out[i].Values)
	}
	if out[0].Group == 0 {
		out[0].Or = false
		out[0].GroupOr = false
	} else {
		out[0].Or = false
		out[0].GroupOr = false
	}
	first := make(map[int]int, len(out))
	for i := range out {
		group := out[i].Group
		if group == 0 {
			out[i].GroupOr = false
			continue
		}
		start, seen := first[group]
		if !seen {
			first[group] = i
			out[i].Or = false
			continue
		}
		out[i].GroupOr = out[start].GroupOr
	}
	return out
}

// ValidateFilterGroups checks the shape CountFilterMatches and the R session
// both require. A group is one contiguous run. Interior connectors are all
// AND or all OR. The first term does not start with OR.
func ValidateFilterGroups(filters []Filter) error {
	if len(filters) == 0 {
		return nil
	}
	seen := map[int]bool{}
	firstTerm := true
	for i := 0; i < len(filters); {
		group := filters[i].Group
		if group < 0 || group > 8 {
			return ErrFilterGroup
		}
		if group == 0 {
			if filters[i].GroupOr || (firstTerm && filters[i].Or) {
				return ErrFilterGroup
			}
			firstTerm = false
			i++
			continue
		}
		if seen[group] {
			return ErrFilterGroup
		}
		seen[group] = true
		j := i
		for j+1 < len(filters) && filters[j+1].Group == group {
			j++
		}
		if filters[i].Or || (firstTerm && filters[i].GroupOr) {
			return ErrFilterGroup
		}
		if j > i {
			want := filters[i+1].Or
			for k := i + 1; k <= j; k++ {
				if filters[k].Or != want {
					return ErrFilterGroup
				}
			}
		}
		for k := i; k <= j; k++ {
			if filters[k].GroupOr != filters[i].GroupOr {
				return ErrFilterGroup
			}
		}
		firstTerm = false
		i = j + 1
	}
	return nil
}

// CountFilterMatches applies grouped filters to one boolean mask per filter.
// Mask i is true on the rows filter i matches. The same masks match a
// different number of rows when parentheses move a condition into or out of
// an OR group, because a flat list gives AND priority over OR.
func CountFilterMatches(filters []Filter, masks [][]bool) (int, error) {
	keep, err := filterGroupKeep(filters, masks)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, row := range keep {
		if row {
			n++
		}
	}
	return n, nil
}

func filterGroupKeep(filters []Filter, masks [][]bool) ([]bool, error) {
	if err := ValidateFilterGroups(filters); err != nil {
		return nil, err
	}
	if len(filters) == 0 || len(filters) != len(masks) {
		return nil, ErrFilterGroup
	}
	var terms [][]bool
	var termOr []bool
	for i := 0; i < len(filters); {
		j := i
		if filters[i].Group > 0 {
			for j+1 < len(filters) && filters[j+1].Group == filters[i].Group {
				j++
			}
		}
		ors := make([]bool, j-i+1)
		for k := i + 1; k <= j; k++ {
			ors[k-i] = filters[k].Or
		}
		mask, err := combineAndOr(masks[i:j+1], ors)
		if err != nil {
			return nil, err
		}
		terms = append(terms, mask)
		if filters[i].Group > 0 {
			termOr = append(termOr, filters[i].GroupOr)
		} else {
			termOr = append(termOr, filters[i].Or)
		}
		i = j + 1
	}
	return combineAndOr(terms, termOr)
}

// combineAndOr evaluates one connector list. ors[0] is ignored: the caller
// already decided how this whole result joins the previous term. A later
// true flag starts a new OR clause; false ANDs into the current clause.
// A OR B AND C is therefore A OR (B AND C).
func combineAndOr(masks [][]bool, ors []bool) ([]bool, error) {
	if len(masks) == 0 || len(masks) != len(ors) {
		return nil, ErrFilterGroup
	}
	width := len(masks[0])
	for _, mask := range masks {
		if len(mask) != width {
			return nil, ErrFilterGroup
		}
	}
	clause := append([]bool(nil), masks[0]...)
	var acc []bool
	for i := 1; i < len(masks); i++ {
		if ors[i] {
			acc = orMask(acc, clause)
			clause = append([]bool(nil), masks[i]...)
			continue
		}
		for row := range clause {
			clause[row] = clause[row] && masks[i][row]
		}
	}
	return orMask(acc, clause), nil
}

func orMask(acc, clause []bool) []bool {
	if acc == nil {
		return append([]bool(nil), clause...)
	}
	for i := range acc {
		acc[i] = acc[i] || clause[i]
	}
	return acc
}
