package workbench

import (
	"math"
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/gfx"
)

// The two axes follow the original selection, including reordered or
// off-window pinned columns. Each point retains a loaded source row.
type gridScatter struct {
	points                        []gridScatterPoint
	minimum, maximum              [2]float64
	missing, invalid, unavailable int
	breakdown                     string

	area                   gfx.Rect
	start, end             gfx.Point
	lower, upper           gfx.Point
	cursor, anchor, count  int
	focus, dragging, brush bool
	keyboardBox            bool
}

type gridScatterPoint struct {
	row    int
	values [2]float64
	at     gfx.Point
}

func (s *gridAggregate) canScatter(g *scienceGrid) bool {
	if s.page == nil || s.page != g.page || g.stale || s.page.Stale || g.scrollPending() ||
		g.slice.on || g.transpose.on || g.listDrill.on || len(s.columns) != 2 || len(s.rows) == 0 {
		return false
	}
	for _, n := range s.columns {
		if n < 1 || n > gridFieldCount(s.page) || g.projected(n) && !g.columnShown(n) || gridKindOf(gridField(s.page, n)) != gridNumber {
			return false
		}
	}
	return true
}

// A row is absent, missing, unusable or paired, in that order. Looking up
// both cells before classifying prevents a short row from counting as NA.
func (s *gridAggregate) scatterChart() *gridScatter {
	if s.scatter != nil {
		return s.scatter
	}
	d := &gridScatter{points: make([]gridScatterPoint, 0, len(s.rows)), focus: true}
	var rules [2]gridMissingRule
	var large [2]bool
	for i, n := range s.columns {
		field := gridField(s.page, n)
		rules[i], large[i] = gridMissingFor(field, s.sas), strings.EqualFold(field.Type, "integer64")
	}
	for _, r := range s.rows {
		x, haveX := gridFieldValue(s.page, r, s.columns[0])
		y, haveY := gridFieldValue(s.page, r, s.columns[1])
		if !haveX || !haveY {
			d.unavailable++
			continue
		}
		if rules[0].matches(x) || rules[1].matches(y) {
			d.missing++
			continue
		}
		xv, validX := gridProfileFinite(*x, large[0])
		yv, validY := gridProfileFinite(*y, large[1])
		if !validX || !validY {
			d.invalid++
			continue
		}
		values := [2]float64{xv, yv}
		if len(d.points) == 0 {
			d.minimum, d.maximum = values, values
		}
		for j, value := range values {
			d.minimum[j] = min(d.minimum[j], value)
			d.maximum[j] = max(d.maximum[j], value)
		}
		d.points = append(d.points, gridScatterPoint{row: r, values: values})
	}
	// Cache unit coordinates once. Pointer movement and resizing only
	// project these onto the current canvas, without reparsing the table.
	for i := range d.points {
		p := &d.points[i]
		p.at.X = gridNumericPosition(p.values[0], d.minimum[0], d.maximum[0])
		p.at.Y = 1 - gridNumericPosition(p.values[1], d.minimum[1], d.maximum[1])
	}
	d.breakdown = i18n.SharedFormat(s.lang, "desktop.science.grid.scatter.counts", map[string]string{
		"pairs": strconv.Itoa(len(d.points)), "missing": strconv.Itoa(d.missing),
		"invalid": strconv.Itoa(d.invalid), "absent": strconv.Itoa(d.unavailable),
	})
	if len(d.points) > 0 {
		d.count = 1
	}
	s.scatter = d
	return d
}

func (d *gridScatter) screen(p gfx.Point) gfx.Point {
	return gfx.Point{X: d.area.X + p.X*d.area.Width, Y: d.area.Y + p.Y*d.area.Height}
}

func (d *gridScatter) includes(i int) bool {
	if !d.brush {
		return i == d.cursor
	}
	if d.keyboardBox {
		// Widely separated values may project onto the same screen pixel.
		// Shift+Arrow chooses two records, so compare their actual values.
		start, end := d.points[d.anchor].values, d.points[d.cursor].values
		v := d.points[i].values
		return v[0] >= min(start[0], end[0]) && v[0] <= max(start[0], end[0]) &&
			v[1] >= min(start[1], end[1]) && v[1] <= max(start[1], end[1])
	}
	p := d.points[i].at
	return p.X >= d.lower.X && p.X <= d.upper.X && p.Y >= d.lower.Y && p.Y <= d.upper.Y
}

func (d *gridScatter) countPoints(dx, dy float32) {
	d.lower = gfx.Point{X: min(d.start.X, d.end.X) - dx, Y: min(d.start.Y, d.end.Y) - dy}
	d.upper = gfx.Point{X: max(d.start.X, d.end.X) + dx, Y: max(d.start.Y, d.end.Y) + dy}
	d.count = 0
	for i := range d.points {
		if d.includes(i) {
			d.count++
		}
	}
}

func (d *gridScatter) move(next int, extend bool) {
	d.dragging = false
	d.cursor = min(max(next, 0), len(d.points)-1)
	d.brush, d.keyboardBox = extend, extend
	if !extend {
		d.anchor, d.count = d.cursor, 1
		return
	}
	d.start, d.end = d.points[d.anchor].at, d.points[d.cursor].at
	d.countPoints(0, 0)
}

func (d *gridScatter) pointer(event gfx.PointerEvent) bool {
	if len(d.points) == 0 || d.area.Width <= 0 || d.area.Height <= 0 {
		return false
	}
	p := gfx.Point{X: min(1, max(0, (event.X-d.area.X)/d.area.Width)), Y: min(1, max(0, (event.Y-d.area.Y)/d.area.Height))}
	switch event.Kind {
	case gfx.PointerDown:
		if event.Button != gfx.PointerButtonPrimary {
			return false
		}
		nearest, distance := 0, float32(math.MaxFloat32)
		for i := range d.points {
			at := d.screen(d.points[i].at)
			dx, dy := at.X-event.X, at.Y-event.Y
			if n := dx*dx + dy*dy; n < distance {
				nearest, distance = i, n
			}
		}
		d.move(nearest, false)
		d.dragging, d.start, d.end = true, p, p
	case gfx.PointerMove, gfx.PointerUp:
		if !d.dragging {
			return false
		}
		d.dragging = event.Kind == gfx.PointerMove
		dx, dy := (p.X-d.start.X)*d.area.Width, (p.Y-d.start.Y)*d.area.Height
		if !d.brush && dx*dx+dy*dy < 9 {
			return true
		}
		if d.brush && d.end == p {
			return true
		}
		d.brush, d.end = true, p
		// A pointer can land exactly on a dot, but converting its screen
		// coordinates back to the unit square may round inwards. Allow one
		// screen-coordinate ULP at each edge, frozen across later resizes.
		step := func(edge float32) float32 { return math.Nextafter32(edge, math.MaxFloat32) - edge }
		d.countPoints(step(d.area.Right())/d.area.Width, step(d.area.Bottom())/d.area.Height)
	default:
		return false
	}
	return true
}

// Proof of ownership includes the exact set of selected rows and ordered
// source columns. A new accepted page or selection invalidates an old plot.
func (g *scienceGrid) commitScatter(d *gridScatter) (int, bool) {
	s := &g.aggregate
	if d == nil || s.scatter != d || !s.open || s.pane != gridSelectionScatter || d.count < 1 || !s.canScatter(g) || g.cells.dragging {
		return 0, false
	}
	first, last := g.cellColumns()
	if !s.matches(g, first, last) {
		return 0, false
	}
	rows := make([]int, 0, d.count)
	for i, p := range d.points {
		if d.includes(i) {
			rows = append(rows, p.row)
		}
	}
	if len(rows) != d.count {
		return 0, false
	}
	if g.viewport < 580 {
		g.inspecting = false
	}
	row := rows[0]
	active, anchor := s.columns[0], s.columns[1]
	if g.active == anchor {
		active, anchor = anchor, active
	}
	changed := false
	for _, column := range s.columns {
		if !g.projected(column) && g.revealOverviewColumn(column) {
			changed = true
		}
	}
	g.startCells(row, active, !changed)
	g.cells.anchorColumn, g.cells.order = anchor, s.order
	for _, r := range rows[1:] {
		g.selected.Add(r)
	}
	g.syncGridSelection()
	if changed {
		g.pendingColumn = active
	}
	g.revealLoadedRow(row)
	s.open = false
	return row, true
}
