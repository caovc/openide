package workbench

import (
	"strings"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// Fit fields independently so a long first label cannot displace the type,
// raw name or storage information. Cache only headings visited by keyboard.
type gridHeadingTip struct {
	text        string
	width, font float32
	lines       int
}

func (h *gridHeading) focusTip(canvas *gfx.Canvas, width, font float32, lines int) string {
	cache := &h.keyboardTip
	if cache.width == width && cache.font == font && cache.lines == lines {
		return cache.text
	}
	var out strings.Builder
	var scratch [2]string
	for field := range strings.SplitSeq(h.metadata, "\n") {
		for _, line := range canvas.WrapLines(scratch[:0], field, font, gfx.WeightRegular, width, lines) {
			if out.Len() != 0 {
				out.WriteByte('\n')
			}
			out.WriteString(line)
		}
	}
	*cache = gridHeadingTip{text: out.String(), width: width, font: font, lines: lines}
	return cache.text
}

func (a *App) drawFocusedGridHeader(dc *ui.DrawContext, g *scienceGrid, controls gridControls, focus gfx.ID) {
	column, ok := focus.In(controls.sort)
	if !ok {
		column, ok = focus.In(controls.filter)
	}
	if !ok || column <= 0 || column >= len(g.headings) {
		return
	}
	canvas := dc.Canvas
	target, visible := canvas.HitBounds(focus)
	if !visible {
		return
	}
	canvas.RoundedOutline(target, a.theme.Metrics.RadiusItem(), 1.5, dc.Fade(a.colors.Accent))
	if g.cells.menu != nil || g.open || g.overview.open || dc.Rect.Width < 100 || dc.Rect.Height < 90 {
		return
	}
	style := a.theme.Tooltip
	font := style.FontSize
	if font <= 0 {
		font = a.theme.Metrics.FontSizeS
	}
	pad := style.PadX
	if pad <= 0 {
		pad = 12
	}
	width := min(float32(360), dc.Rect.Width-8)
	lines := 1
	if dc.Rect.Height-g.headerHeight() >= 16*(font+5)+28 {
		lines = 2
	}
	meta := g.headings[column].focusTip(canvas, max(1, width-2*pad-2), font, lines)
	components.BeginTooltip(canvas, a.theme, dc.Rect, target, components.TooltipOptions{Side: components.TooltipBottom, SideOffset: 6, MaxWidth: width}).Paint(meta)
}
