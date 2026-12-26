package workbench

import (
	"strconv"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func (a *App) gridScatterAxes(c ui.C, s *gridAggregate) {
	ui.Column(c).FillWidth().Gap(1).PadX(4).Children(func() {
		for i, axis := range []string{i18n.Shared(s.lang, "desktop.science.grid.scatter.x"), i18n.Shared(s.lang, "desktop.science.grid.scatter.y")} {
			ui.Row(c.KeyInt(i)).FillWidth().Gap(6).Height(18).Items(ui.Center).Children(func() {
				ui.Text(c, axis).Bold().Color(a.colors.Accent).Shrink(0)
				ui.Text(c, s.names[i]).MinWidth(0).Grow(1).Shrink(1).Ellipsis().EllipsisTooltip(true)
			})
		}
	})
}

func (d *gridScatter) describe(g *scienceGrid) string {
	if d.brush {
		return i18n.SharedFormat(g.language, "desktop.science.grid.scatter.marked", map[string]string{
			"count": strconv.Itoa(d.count), "total": strconv.Itoa(len(d.points)),
		})
	}
	p := d.points[d.cursor]
	return i18n.SharedFormat(g.language, "desktop.science.grid.scatter.point", map[string]string{
		"row": g.rowTitle(p.row), "x": profileNumberText(p.values[0]), "y": profileNumberText(p.values[1]),
	})
}

func (d *gridScatter) interact(c ui.C, id gfx.ID, surface ui.Box) bool {
	canvas := c.Canvas()
	if d.focus {
		d.focus = false
		canvas.RequestFocusOnce(id)
	}
	if event, ok := canvas.PointerOn(id); ok && d.pointer(event) {
		canvas.Consume()
		canvas.RequestFrame()
	}
	// Shortcuts on the plot stay inside the popover. The surrounding
	// tabs retain their own arrow-key navigation when they have focus.
	for _, mods := range []gfx.Modifiers{0, ui.Shift} {
		for _, key := range []string{"left", "up", "right", "down", "home", "end"} {
			if !surface.Shortcut(mods, key) {
				continue
			}
			next := d.cursor
			switch key {
			case "left", "up":
				next--
			case "right", "down":
				next++
			case "home":
				next = 0
			case "end":
				next = len(d.points) - 1
			}
			d.move(next, mods != 0)
			canvas.RequestFrame()
		}
	}
	return surface.Shortcut(0, "enter")
}

func (a *App) gridScatterView(c ui.C, g *scienceGrid, height, width float32) {
	s := &g.aggregate
	d := s.scatterChart()
	small := a.theme.Metrics.FontSizeS
	hint := i18n.Shared(s.lang, "desktop.science.grid.scatter.hint")
	ui.Row(c.Part("counts")).FillWidth().Gap(3).Children(func() {
		ui.Paragraph(c, d.breakdown, 5).FontSize(small).Color(a.colors.Subtle).MinWidth(0).Grow(1).Shrink(1).
			HitWith(ui.ID(c.Part("breakdown")), d.breakdown, gfx.HitOptions{Role: gfx.RoleStatus, SkipFocus: true}).Tooltip(d.breakdown)
		ui.Button(c.Part("help"), i18n.Shared(s.lang, "native.moreInformation")).Icon(icons.Info).IconOnly().Ghost().Size(18, 18).Shrink(0).Tooltip(hint)
	})
	if len(d.points) == 0 {
		ui.Paragraph(c, i18n.Shared(s.lang, "desktop.science.grid.scatter.empty"), 4).FillWidth().Color(a.colors.Subtle)
		return
	}
	id := ui.ID(c.Part("plot"))
	title := i18n.Shared(s.lang, "desktop.science.grid.scatter.plot")
	available := height - 312
	if width < 224 {
		available -= 52
	}
	surface := ui.Row(c.Part("surface")).FillWidth().Height(min(216, max(78, available))).Shrink(0).
		Background(a.colors.Editor).Radius(a.theme.Metrics.RadiusItem()).Hit(id, title)
	submit := d.interact(c, id, surface)
	note := d.describe(g)
	surface.HitWith(id, title, gfx.HitOptions{Role: gfx.RoleSlider, Cursor: gfx.PointerCursorCrosshair, Value: note, Description: hint}).
		DrawOver(func(dc *ui.DrawContext) { a.drawGridScatter(dc, d, dc.Canvas.Focused() == id) })
	ui.Text(c, note).FillWidth().Shrink(0).FontSize(small).Ellipsis().EllipsisTooltip(true).
		HitWith(ui.ID(c.Part("point")), note, gfx.HitOptions{Role: gfx.RoleStatus, SkipFocus: true, Live: gfx.LivePolite})
	label := i18n.SharedFormat(s.lang, "desktop.science.grid.scatter.select", map[string]string{"count": strconv.Itoa(d.count)})
	caption := label
	if width < 185 {
		caption = i18n.SharedFormat(s.lang, "desktop.science.grid.scatter.selectShort", map[string]string{"count": strconv.Itoa(d.count)})
	}
	button := ui.Button(c.Part("select"), caption).Small().FillWidth().Disabled(d.count == 0)
	if caption != label {
		button.Tooltip(label)
	}
	if width > 200 {
		button.Icon(icons.ListChecks)
	}
	if (button.Clicked() || submit) && d.count > 0 {
		if row, ok := g.commitScatter(d); ok {
			g.focusLoadedRow(c.Canvas(), row)
			c.Canvas().RequestFrame()
		}
	}
}

func gridScatterLabels(low, high float64) (string, string) {
	left, right := strconv.FormatFloat(low, 'g', 4, 64), strconv.FormatFloat(high, 'g', 4, 64)
	if low != high && left == right {
		// Different endpoints must never look like a constant axis.
		return profileNumberText(low), profileNumberText(high)
	}
	return left, right
}

func (a *App) drawGridScatter(dc *ui.DrawContext, d *gridScatter, focus bool) {
	canvas, bounds := dc.Canvas, dc.Rect
	if bounds.Width < 48 || bounds.Height < 40 {
		return
	}
	canvas.Clip(bounds)
	defer canvas.Unclip()
	accent := dc.Fade(a.colors.Accent)
	subtle := dc.Fade(a.colors.Subtle)
	grid := subtle
	grid.Alpha *= .22
	if focus {
		canvas.RoundedOutline(bounds, a.theme.Metrics.RadiusItem(), 1, accent)
	}
	ink := gfx.TextStyle{Color: subtle, Size: a.theme.Metrics.FontSizeS}
	low, high := gridScatterLabels(d.minimum[1], d.maximum[1])
	side := max(canvas.TextWidth(low, ink.Size), canvas.TextWidth(high, ink.Size)) + 12
	if side > bounds.Width*.38 {
		side = 10
	}
	plot := gfx.Rect{X: bounds.X + side, Y: bounds.Y + 12, Width: bounds.Width - side - 12, Height: bounds.Height - 36}
	d.area = plot
	for i := 0; i <= 4; i++ {
		step := float32(i) / 4
		canvas.Fill(gfx.Rect{X: plot.X + step*plot.Width, Y: plot.Y, Width: 1, Height: plot.Height}, grid)
		canvas.Fill(gfx.Rect{X: plot.X, Y: plot.Y + step*plot.Height, Width: plot.Width, Height: 1}, grid)
	}
	if side > 10 {
		y := func(value string, pos float32) {
			canvas.LabelCenter(value, gfx.Rect{X: bounds.X + 3, Y: pos - 9, Width: side - 7, Height: 18}, ink)
		}
		if low == high {
			y(low, plot.Y+plot.Height*.5)
		} else {
			y(low, plot.Bottom())
			y(high, plot.Y)
		}
	}
	x := func(value string, at float32) {
		w := canvas.TextWidth(value, ink.Size) + 2
		if w > plot.Width*.52 {
			return
		}
		x := min(max(bounds.X+4, at-w*.5), bounds.Right()-w-4)
		canvas.LabelCenter(value, gfx.Rect{X: x, Y: plot.Bottom() + 3, Width: w, Height: 19}, ink)
	}
	left, right := gridScatterLabels(d.minimum[0], d.maximum[0])
	if left == right {
		x(left, plot.X+plot.Width*.5)
	} else {
		x(left, plot.X)
		x(right, plot.Right())
	}
	if d.brush {
		p, q := d.screen(d.start), d.screen(d.end)
		box := gfx.Rect{X: min(p.X, q.X), Y: min(p.Y, q.Y), Width: max(1, max(p.X, q.X)-min(p.X, q.X)), Height: max(1, max(p.Y, q.Y)-min(p.Y, q.Y))}
		wash := accent
		wash.Alpha *= .14
		canvas.Fill(box, wash)
		canvas.RoundedOutline(box, 0, 1, accent)
	}
	dot := accent
	dot.Alpha *= .62
	size := float32(6)
	if len(d.points) > 250 {
		size = 4
	}
	for i := range d.points {
		center := d.screen(d.points[i].at)
		color := dot
		if d.brush {
			color = subtle
			color.Alpha *= .46
			if d.includes(i) {
				color = accent
			}
		}
		canvas.Rounded(gfx.Rect{X: center.X - size*.5, Y: center.Y - size*.5, Width: size, Height: size}, size*.5, color)
	}
	if !d.brush {
		p := d.screen(d.points[d.cursor].at)
		canvas.RoundedBorder(gfx.Rect{X: p.X - 5, Y: p.Y - 5, Width: 10, Height: 10}, 5, 1.5, dc.Fade(a.colors.Text), accent)
	}
}
