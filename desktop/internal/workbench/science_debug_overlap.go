package workbench

import (
	"slices"
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/i18n"
)

// Ark can verify several requested breakpoints on one expression but
// apply only one of their conditions, hit counts or log templates. Never
// merge those definitions or infer a winner from adapter message order.
type debugRPointGroup struct {
	lines      []int64
	configured int
	warned     bool
}

func (g *debugRPointGroup) overlaps() bool {
	return g != nil && len(g.lines) > 1 && g.configured != 0
}

func configuredRPoint(point debugBreakpoint) bool {
	return !point.disabled && (point.condition != "" || point.hitCondition != "" || point.logMessage != "")
}

func verifiedRLine(b core.DebugBreakpoint, requested int64) int64 {
	if !b.Verified {
		return 0
	}
	if b.Line != nil && *b.Line > 0 {
		return *b.Line
	}
	return requested
}

// The file's groups are replaced with its reports on each source update.
// Repeated replies and ordinary single-line marks need no per-paint scan.
func (b *debugBreakpointStatus) groupRPoint(path string, points []debugBreakpoint, point debugBreakpoint, previous, report core.DebugBreakpoint) {
	old, line := verifiedRLine(previous, point.line), verifiedRLine(report, point.line)
	if old == line || len(points) < 2 {
		return
	}
	groups, indexed := b.rGroups[path]
	if !indexed {
		if b.rGroups == nil {
			b.rGroups = make(map[string]map[int64]*debugRPointGroup)
		}
		if slices.ContainsFunc(points, configuredRPoint) {
			groups = make(map[int64]*debugRPointGroup)
		}
		b.rGroups[path] = groups
	}
	if groups == nil {
		return
	}
	if g := groups[old]; g != nil {
		if i := slices.Index(g.lines, point.line); i >= 0 {
			g.lines = slices.Delete(g.lines, i, i+1)
			if configuredRPoint(point) {
				g.configured--
			}
		}
		if len(g.lines) == 0 {
			delete(groups, old)
		}
	}
	if line > 0 {
		g := groups[line]
		if g == nil {
			g = &debugRPointGroup{}
			groups[line] = g
		}
		g.lines = append(g.lines, point.line)
		if configuredRPoint(point) {
			g.configured++
		}
	}
}

func (a *App) rBreakpointOverlap(line int64) string {
	return i18n.SharedFormat(a.language(), "desktop.science.debug.overlap", map[string]string{"line": strconv.FormatInt(line, 10)})
}

func (a *App) rPointRequests(g *debugRPointGroup) string {
	// Keep a large multiline expression inside the hover card.
	var sample [6]int64
	lines := sample[:copy(sample[:], g.lines)]
	slices.Sort(lines)
	var labels []string
	for _, line := range lines {
		labels = append(labels, strconv.FormatInt(line, 10))
	}
	if len(lines) < len(g.lines) {
		labels = append(labels, "…")
	}
	return i18n.SharedFormat(a.language(), "desktop.science.debug.overlapLines", map[string]string{"lines": strings.Join(labels, " / ")})
}

// A short script can run to completion before any status is hovered.
func (a *App) warnRBreakpointOverlap(p *project, s *debugSession, b *core.DebugBreakpoint) {
	if b == nil || !b.Verified || b.RequestedLine == nil {
		return
	}
	line := verifiedRLine(*b, *b.RequestedLine)
	if g := s.bindings.rGroups[b.SourcePath][line]; g.overlaps() && !g.warned {
		g.warned = true
		p.debug.addOutput(debugExpressionPreview(p.debugBreakpointFile(b.SourcePath, nil)) + "  " + a.rBreakpointOverlap(line))
	}
}
