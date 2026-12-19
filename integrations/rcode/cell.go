package rcode

import "strings"

// A marker belongs to the following cell. Treat a preamble as a cell too,
// but never turn an unmarked script into a single Shift+Enter submission.
func (a *Analyzer) boundary(offset int) {
	a.result.Cells = true
	switch {
	case a.afterCaret:
		a.includeFollowingCell()
	case offset > a.caret:
		a.result.Cell, a.result.Above = a.cell, a.preceding
		a.result.Cell.Next = offset
		a.afterCaret = true
	default:
		if offset > 0 {
			a.result.Previous, a.result.PreviousStart = a.cell, a.cellStart
		}
		a.preceding.include(a.cell)
	}
	a.cellStart = offset
	a.cell = Range{Next: -1}
}

// An empty neighbor is still the next cell. Never run a later cell in
// its place. Only the explicit Run Below action spans multiple cells.
func (a *Analyzer) includeFollowingCell() {
	if !a.haveFollowing {
		a.result.Following, a.haveFollowing = a.cell, true
	}
	a.result.Below.include(a.cell)
}

func cellMarker(line string) bool {
	line, comment := strings.CutPrefix(strings.TrimSpace(line), "#")
	if !comment {
		return false
	}
	line = strings.TrimSpace(line)
	// Positron/Jupytext separators may carry a title or cell metadata.
	for _, mark := range []string{"%%", "+"} {
		if tail, ok := strings.CutPrefix(line, mark); ok &&
			(tail == "" || tail[0] == ' ' || tail[0] == '\t') {
			return true
		}
	}
	// RStudio source sections end in at least four dashes, equals signs
	// or hash marks. Ordinary prose comments do not start a new cell.
	return strings.HasSuffix(line, "----") || strings.HasSuffix(line, "====") || strings.HasSuffix(line, "####")
}
