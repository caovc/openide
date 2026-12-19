package rcode

import (
	"slices"
	"strings"
)

// OperatorGuard checks every selection boundary against the R lexer in
// one pass. It does not require syntactically complete code. An assignment
// or pipe is often typed in the middle of an unfinished expression.
type OperatorGuard struct {
	scanner Scanner
	points  []int
	base    int
	blocked bool
}

// NewOperatorGuard takes ascending UTF-8 byte offsets into the source. The
// caller retains the slice and must not modify it while feeding the lines.
func NewOperatorGuard(base int, points ...int) OperatorGuard {
	return OperatorGuard{
		points: points, base: base,
		blocked: len(points) == 0 || points[0] < base || !slices.IsSorted(points),
	}
}

// Line consumes a physical line without its terminating LF.
func (g *OperatorGuard) Line(line string) {
	if g.blocked || len(g.points) == 0 {
		return
	}
	g.scanner.scan(line, false, g)
	g.base += len(line) + 1
	g.advance(g.base)
}

// Allowed reports whether all points have been seen and lie outside
// strings, quoted names, comments and user-defined infix operators.
func (g *OperatorGuard) Allowed() bool {
	return !g.blocked && len(g.points) == 0
}

func (g *OperatorGuard) advance(to int) {
	for len(g.points) > 0 && g.points[0] < to {
		g.points = g.points[1:]
	}
}

func (g *OperatorGuard) exclude(from, to int) {
	if g == nil || g.blocked {
		return
	}
	g.advance(g.base + from)
	if len(g.points) > 0 && g.points[0] < g.base+to {
		g.blocked = true
	}
}

// CanInsertOperator checks a selection in a console draft or notebook cell.
func CanInsertOperator(source string, start, end int) bool {
	if start < 0 || end < start || end > len(source) {
		return false
	}
	g := NewOperatorGuard(0, start, end)
	for line := range strings.SplitSeq(source[:end], "\n") {
		g.Line(line)
	}
	return g.Allowed()
}
