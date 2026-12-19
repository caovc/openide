package rcode

import "strings"

// Range identifies the source bytes to submit, excluding the end. Next is
// the caret for an advancing action, or -1 when there is no next position.
type Range struct {
	Start, End, Next int
	Incomplete       bool
}

func (r Range) Ready() bool { return !r.Incomplete && r.Start < r.End }

// Execution describes one caret in the original UTF-8 source. A single
// pass computes all toolbar and menu actions. No source text is retained.
type Execution struct {
	Expression, Cell, Above, File Range
	Previous, Following, Below    Range
	// A marker can be visited even when its cell contains no runnable code.
	// Cell.Next is the next marker. The preamble starts at byte zero.
	PreviousStart int
	Cells         bool
	// Moving the caret inside this half-open interval leaves all ranges unchanged.
	CaretStart, CaretEnd int
}

// Analyze finds an outer R expression and the surrounding script cell.
// It does not try to evaluate code or replace R's parser. An unmatched
// delimiter or a trailing operator blocks the affected range.
func Analyze(source string, caret int) Execution {
	a := NewAnalyzer(caret)
	for line := range strings.SplitSeq(source, "\n") {
		a.Line(line)
	}
	return a.Finish()
}

// Analyzer also accepts lines from a document rope without flattening it.
// The caller passes each line without its LF, including an empty last line
// if the source ends in LF. Storage depends on nesting, not statement count.
type Analyzer struct {
	scanner       Scanner
	offset, caret int
	// pending is the expression continued from a previous physical line.
	pending                   Range
	hasPending, atCaret       bool
	result                    Execution
	cell, preceding           Range
	cellStart                 int
	afterCaret, haveFollowing bool
	advanceExpression         bool
}

func NewAnalyzer(caret int) Analyzer {
	empty := Range{Next: -1}
	return Analyzer{caret: max(0, caret), cell: empty, preceding: empty,
		result: Execution{Expression: empty, Cell: empty, Above: empty, File: empty,
			Previous: empty, Following: empty, Below: empty, PreviousStart: -1}}
}

func (a *Analyzer) Line(line string) {
	base := a.offset
	a.offset += len(line) + 1
	if a.scanner.TopLevel() && cellMarker(line) {
		if a.hasPending {
			// A trailing operator cannot consume code from the next cell.
			a.complete(true)
			a.scanner = Scanner{}
		}
		a.boundary(base)
	}
	stops := a.scanner.Scan(line)
	end := len(line)
	if comment := a.scanner.Comment(); comment >= 0 {
		end = comment
	}
	// A comment or blank line, even in a continued expression, is never
	// a request to execute the neighbouring code. Advance only one line.
	here := a.caret >= base && a.caret < a.offset
	if here {
		a.result.CaretStart, a.result.CaretEnd = base, a.offset
		if end < len(line) && a.caret >= base+end {
			a.result.CaretStart = base + end
			a.result.Expression.Next = a.offset
		} else {
			if end < len(line) {
				a.result.CaretEnd = base + end
			}
			for _, stop := range stops {
				if base+stop >= a.caret {
					a.result.CaretEnd = base + stop + 1
					break
				}
				a.result.CaretStart = base + stop + 1
			}
			if strings.TrimSpace(line[:end]) == "" {
				a.result.Expression.Next = a.offset
			}
		}
	}
	left := 0
	for _, stop := range stops {
		a.fragment(line[left:stop], base+left, false)
		left = stop + 1
	}
	// Invalid suppresses the console's continuation prompt. In the editor,
	// retain an open block until its closing delimiter so that the rest
	// of a broken function cannot become runnable top-level statements.
	more := !a.scanner.TopLevel() || a.scanner.Incomplete()
	a.fragment(line[left:end], base+left, more)
	if !more {
		a.scanner = Scanner{}
	}
}

func (a *Analyzer) fragment(text string, offset int, more bool) {
	trimmed := strings.TrimSpace(text)
	if !a.hasPending && trimmed == "" {
		return
	}
	from := offset + strings.Index(text, trimmed)
	if !a.hasPending {
		a.pending = Range{Start: from, End: from, Next: -1}
		a.hasPending = true
		if a.advanceExpression {
			a.result.Expression.Next = from
			a.advanceExpression = false
		}
	}
	if trimmed != "" {
		a.pending.End = from + len(trimmed)
	}
	if a.caret >= offset && a.caret <= offset+len(text) && a.result.Expression.Next < 0 {
		a.atCaret = true
	}
	if !more {
		a.complete(a.scanner.Invalid())
	}
}

func (a *Analyzer) complete(incomplete bool) {
	current := a.pending
	current.Incomplete = incomplete
	if a.atCaret {
		a.result.Expression = current
		a.advanceExpression = !incomplete
	}
	a.cell.include(current)
	a.result.File.include(current)
	a.hasPending, a.atCaret = false, false
}

func (r *Range) include(other Range) {
	if other.Start >= other.End {
		return
	}
	if r.Start == r.End {
		r.Start = other.Start
	}
	r.End, r.Incomplete = other.End, r.Incomplete || other.Incomplete
}

func (a *Analyzer) Finish() Execution {
	if a.hasPending {
		a.complete(true)
	}
	r := &a.result
	size := max(0, a.offset-1)
	if r.Expression.Next > size {
		r.Expression.Next = -1
	}
	if a.advanceExpression && r.Expression.End < size {
		r.Expression.Next = size
	}
	if a.afterCaret {
		a.includeFollowingCell()
	} else if r.Cells {
		r.Cell, r.Above = a.cell, a.preceding
	}
	if r.File.End > r.File.Start {
		r.File.Start, r.File.End = 0, size
	}
	return *r
}
