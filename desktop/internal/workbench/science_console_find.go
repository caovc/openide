package workbench

import (
	"slices"

	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/textview"
)

// Only changes to text affect search. Repainting a syntax-highlighted echo
// may change the view revision without changing a single searchable byte.
func (out *scienceTranscript) findRevision() uint64 {
	if out == nil {
		return 0
	}
	return out.contentVersion
}

func (out *scienceTranscript) findEmpty() bool {
	return out == nil || len(out.lines) == 0
}

func (out *scienceTranscript) findSnapshot() outputFindSnapshot {
	if out == nil {
		return outputFindSnapshot{}
	}
	// sync appends immutable rows or drops the entire slice. A worker can
	// retain the current length without copying lines on the window thread.
	n := len(out.lines)
	return outputFindSnapshot{revision: out.contentVersion, lines: out.lines[:n:n]}
}

func (a *App) openScienceFind(p *project, target gfx.ID, surface actionSurface) {
	if a.project != p || p.scienceProfile() != &integrations.R || p.science.active() != &integrations.R {
		return
	}
	v := &p.science.panels
	v.suggestions.close()
	v.search.open, v.focusConsole = false, false
	a.openOutputFind(&v.console.find, &v.console.view, target, surface)
	// A layout change can replace the prompt ID before search closes.
	if target == v.fieldID {
		v.console.find.returnFocus = gfx.ID{}
	}
}

func (a *App) scienceFindEscape(event gfx.KeyEvent) bool {
	p := a.project
	if event.Key != gfx.KeyEscape || event.Release || event.Modifiers != 0 || event.Target.IsZero() ||
		p == nil || p.scienceProfile() != &integrations.R || !a.chrome.isOpen(catalogIndex[itemScience]) || a.root.Overlay() {
		return false
	}
	out := &p.science.panels.console
	f := &out.find
	// The query handles its own IME. The code and reply fields retain
	// Escape for completion, history and interrupting a calculation.
	if !f.open || !slices.Contains(f.controls, event.Target) {
		return false
	}
	a.closeOutputFind(f, surfaceShortcut)
	return true
}

func (a *App) scienceFindBar(c ui.C, p *project, out *scienceTranscript) {
	f := &out.find
	if f.refocus {
		if in := p.science.live; in != nil && in.input != nil {
			in.input.focus = true
		} else if f.returnFocus.IsZero() || out.findEmpty() {
			p.science.panels.focusConsole = true
		} else {
			c.Canvas().RequestFocus(f.returnFocus)
		}
		f.refocus = false
	}
	if f.open {
		a.outputFindBar(c.Part("console-find"), p, f, out, &out.view)
	}
}

type scienceFindOrigin struct {
	reveal        uint64
	x, y          float32
	saved, follow bool
}

// Find navigation temporarily detaches the viewport. Restore both axes
// when the bar closes, including tail-following if it was enabled.
func (out *scienceTranscript) manageFindScroll(box ui.Box) {
	origin := &out.findOrigin
	if out.find.open == origin.saved {
		return
	}
	state := box.ScrollState()
	if out.find.open {
		*origin = scienceFindOrigin{x: state.OffsetX, y: state.Offset, saved: true, follow: state.Pinned()}
		return
	}
	if origin.follow {
		state.ScrollToEnd()
	} else {
		state.ScrollTo(origin.y)
		box.N().Scroll = state.Offset
	}
	state.ScrollToX(origin.x)
	*origin = scienceFindOrigin{}
}

// Declare has just scrolled to the first row of this logical line.
// Offset the viewport by the rows within that line before layout, or
// reveal its horizontal range if wrapping is disabled.
func (out *scienceTranscript) revealScienceMatch(c ui.C, box ui.Box, spec textview.Spec) {
	f := &out.find
	if !f.open || f.pending || f.reveal == out.findOrigin.reveal || f.current < 0 || f.current >= len(f.matches) {
		return
	}
	m := f.matches[f.current]
	if m.line < 0 || m.line >= len(out.lines) {
		return
	}
	line := out.lines[m.line]
	state := box.ScrollState()
	cell, height := c.Canvas().MonoCellSize(spec.Font.Size, spec.Font.MonoFace)
	if cell <= 0 || state.ViewportWidth <= 0 {
		c.Canvas().RequestFrame()
		return
	}
	out.findOrigin.reveal = f.reveal
	if !spec.Wrap {
		start := min(m.from, len(line))
		first := scienceOutputCells(line[:start], 0)
		last := scienceOutputCells(line[start:min(m.to, len(line))], first)
		left := spec.PadX + float32(first)*cell
		right := spec.PadX + float32(last)*cell
		if left < state.OffsetX || right > state.OffsetX+state.ViewportWidth {
			state.ScrollToX(left - state.ViewportWidth/3)
		}
		return
	}
	cols := max(1, int((state.ViewportWidth-2*spec.PadX-2)/cell))
	if row := scienceWrappedRow(line, m.from, cols); row > 0 {
		state.ScrollTo(min(state.Max(), state.Offset+float32(row)*max(height, spec.LineHeight)))
		box.N().Scroll = state.Offset
	}
}

// Use textview's cell rules for both the scroll extent and each match.
// A combining mark or carriage return must not shift the target.
func scienceOutputCells(s string, at int) int {
	for _, r := range s {
		switch {
		case r == '\t':
			at += 4 - at%4
		case r == '\r':
		case r < 0x80:
			at++
		default:
			at += text.CellWidth(r)
		}
	}
	return at
}

// Match textview's fixed-cell wrapping up to the desired byte. Break at
// the last space that fits and keep graphemes together. No row index is
// allocated, even for a long printed vector.
func scienceWrappedRow(line string, at, cols int) int {
	start, row, used, space := 0, 0, 0, 0
	for i := 0; i < len(line); {
		end := text.NextGraphemeBoundary(line, i)
		width := scienceOutputCells(line[i:end], used) - used
		if used > 0 && used+width > cols {
			stop := i
			if space > start {
				stop = space
			}
			if at < stop {
				break
			}
			row++
			i, start, used, space = stop, stop, 0, 0
			continue
		}
		if line[i] == ' ' || line[i] == '\t' {
			space = end
		}
		used += width
		i = end
	}
	return row
}

func (a *App) highlightScienceMatches(spec *textview.Spec, f *outputFind) {
	if !f.hasMatches() {
		return
	}
	base := spec.Spans
	ink := spec.Font.Color
	match := a.colors.Selection.WithAlpha(a.colors.Selection.Alpha * 0.55)
	current := a.colors.Warning.WithAlpha(0.40)
	spec.Spans = func(row int, line string, dst []textview.Span) []textview.Span {
		hits := f.lineMatches(row)
		if len(hits) == 0 {
			return base(row, line, dst)
		}
		return overlayOutputFindSpans(len(line), base(row, line, nil), ink, hits, f.current, match, current, dst)
	}
}
