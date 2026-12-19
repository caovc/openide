package editorview

import (
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"
)

func TestBreakpointAtFollowsPaintedNumberCells(t *testing.T) {
	v := gutterView(t, 2000)
	v.SetFoldRanges([]FoldRange{{1, 1499}})
	v.ToggleFold(1)
	v.SetBreakpoints([]Breakpoint{{Line: 1}, {Line: 2}, {Line: 1500, Disabled: true}})
	if _, _, ok := v.BreakpointAt(16, 20); ok {
		t.Fatal("unpainted mark was hit")
	}
	area := gfx.Rect{X: 135, Y: 72, Width: 600, Height: 300}
	v.Paint(new(gfx.Canvas), area, Look{})
	x := (area.X + v.numbersRight) / 2
	y := area.Y + v.lineH*2.5
	check := func() {
		line, cell, ok := v.BreakpointAt(x, y)
		if !ok || line != 1500 || cell.Y != area.Y+v.lineH*2 || cell.Right() != v.numbersRight || cell.Height != v.lineH {
			t.Fatalf("hit line %d, %+v, %v", line, cell, ok)
		}
	}
	check()
	if n := testing.AllocsPerRun(100, check); n != 0 {
		t.Fatalf("a breakpoint hit allocated %v times", n)
	}
	for _, at := range []gfx.Point{
		{X: area.X + gutterBarX, Y: y},
		{X: v.numbersRight, Y: y},
		{X: x, Y: area.Y - 1},
		{X: x, Y: area.Y + 1},
		{X: x, Y: area.Bottom()},
	} {
		if line, _, ok := v.BreakpointAt(at.X, at.Y); ok {
			t.Errorf("hit line %d outside a visible breakpoint at %+v", line, at)
		}
	}
	v.scroll = v.lineH * 2.5
	v.Paint(new(gfx.Canvas), area, Look{})
	if line, cell, ok := v.BreakpointAt(x, area.Y+1); !ok || line != 1500 || cell.Y != area.Y || cell.Height != v.lineH/2 {
		t.Fatalf("partly visible mark: %d, %+v, %v", line, cell, ok)
	}
	v.SetBreakpoints(nil)
	if _, _, ok := v.BreakpointAt(x, area.Y+1); ok {
		t.Fatal("removed mark was hit")
	}
}

func TestBreakpointAtExcludesWrapContinuations(t *testing.T) {
	v := newTestView(t, "start\n"+strings.Repeat("x", 200)+"\nend")
	v.SetBreakpoints([]Breakpoint{{Line: 1, Status: BreakpointRejected}, {Line: 2}})
	paintWrapped(t, v, gfx.Rect{Width: 400, Height: 600})
	x, y := v.numbersRight/2, v.LineTop(1)+v.lineH/2
	if line, _, ok := v.BreakpointAt(x, y); !ok || line != 1 {
		t.Fatal("first row missed the mark")
	}
	if _, _, ok := v.BreakpointAt(x, y+v.lineH); ok {
		t.Fatal("continuation row claimed the mark")
	}
	if line, _, ok := v.BreakpointAt(x, v.LineTop(2)+v.lineH/2); !ok || line != 2 {
		t.Fatal("line after the wrapped rows missed the mark")
	}
}
