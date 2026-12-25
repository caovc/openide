package workbench

import "github.com/vivaui/viva/gfx"

// The sort target and the filter button stay aligned with the data column.
// A partially scrolled header can have only a few pixels of the sort target
// left. Refit its caption there, keeping the field name ahead of the arrow,
// the secondary sort position and finally the decorative type glyph.
type gridHeaderCaption struct {
	start, end, font          float32
	title, label              string
	icon                      bool
	sortWidth, referenceWidth float32
}

// Only the first and last scrolling columns can be partially visible.
// Reuse their captions through vertical scrolling, selection and typing.
// fitHeaderText invalidates both entries when any header is remeasured.
type gridCaptionCache struct {
	column     int
	start, end float32
	caption    gridHeaderCaption
}

func (a *App) gridHeaderCaption(canvas *gfx.Canvas, g *scienceGrid, column int, target, clip gfx.Rect) gridHeaderCaption {
	h := &g.headings[column]
	m := a.theme.Metrics
	start, end := max(target.X, clip.X), min(target.Right(), clip.Right())
	if start <= target.X && end >= target.Right() {
		return gridHeaderCaption{
			start: h.rect.X + gridHeaderStart, end: h.rect.Right() - gridHeaderEnd, font: m.FontSizeM,
			title: h.title, label: h.label, icon: true, sortWidth: h.sortWidth(), referenceWidth: h.referenceWidth,
		}
	}
	if end <= start+1 {
		return gridHeaderCaption{}
	}
	cache := &g.clipCaptions[0]
	if start <= target.X {
		cache = &g.clipCaptions[1]
	}
	if cache.column == column && cache.start == start && cache.end == end {
		return cache.caption
	}
	title, label := g.headerText(column)
	c := gridHeaderCaption{start: start + 1, end: end, font: m.FontSizeM}
	width := c.end - c.start
	wanted := min(float32(38), canvas.TextWidthWeight(title, c.font, gfx.WeightMedium))
	if width < wanted {
		c.font = m.FontSizeS
		wanted = min(float32(38), canvas.TextWidthWeight(title, c.font, gfx.WeightMedium))
	}
	if h.direction != gfx.SortNone && width >= wanted+16 {
		c.sortWidth = 16
		if width >= wanted+h.sortWidth() {
			c.sortWidth = h.sortWidth()
		}
	}
	if h.referenceWidth > 0 && width >= max(wanted, 32)+c.sortWidth+h.referenceWidth {
		c.referenceWidth = h.referenceWidth
	}
	if width >= wanted+c.sortWidth+c.referenceWidth+22 {
		c.start += 22
		c.icon = true
	}
	c.title = canvas.FitLine(title, c.font, gfx.WeightMedium, c.end-c.start-c.sortWidth-c.referenceWidth)
	c.label = canvas.FitLine(label, m.FontSizeS, gfx.WeightRegular, c.end-c.start)
	*cache = gridCaptionCache{column: column, start: start, end: end, caption: c}
	return c
}
