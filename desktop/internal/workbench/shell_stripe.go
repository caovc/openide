package workbench

const (
	stripeMinGap    = 4
	stripeMinButton = 24
)

type stripeDimensions struct {
	height, side, gap float32
}

// Both sides use the same pitch, including the overflow and background
// buttons. Reserve one gap for every pair of consecutive slots regardless
// of group boundaries. Only an empty drop target needs a full-size slot
// once a compact window starts reducing the size of the buttons.
func (c *chromeState) stripeDimensions(windowHeight float32, dragging bool) stripeDimensions {
	d := stripeDimensions{
		height: max(0, shellFloor(windowHeight-titleBarHeight-statusBarHeight-2*chromeToolInset)),
		side:   chromeToolButton,
		gap:    chromeToolGap,
	}
	for _, side := range [...]stripeSide{stripeLeft, stripeRight} {
		buttons, empty := 0, 0
		for _, z := range stripeZones(side) {
			n := len(c.items[z])
			buttons += n
			if n == 0 && dragging {
				empty++
			}
		}
		gaps := float32(max(0, buttons+empty-1))
		room := d.height - float32(empty)*chromeToolButton
		if gaps > 0 {
			d.gap = min(d.gap, max(stripeMinGap, shellFloor((room-float32(buttons)*chromeToolButton)/gaps)))
		}
		if buttons > 0 {
			// An even side centers the 20-point icon on whole pixels.
			side := 2 * shellFloor((room-gaps*stripeMinGap)/(2*float32(buttons)))
			d.side = min(d.side, max(stripeMinButton, side))
		}
	}
	return d
}

type stripeGroup struct {
	zone                  zone
	height, before, after float32
}

// Allocate real space for the gaps even in a scroll container, where a
// flexible spacer has no remaining height to absorb. The two lower drop
// rectangles touch at the middle of their gap, never at a button edge.
func (d stripeDimensions) groups(c *chromeState, side stripeSide, dragging bool) ([3]stripeGroup, float32, bool) {
	var groups [3]stripeGroup
	for i, z := range stripeZones(side) {
		g := &groups[i]
		g.zone = z
		if n := len(c.items[z]); n > 0 {
			g.height = float32(n)*d.side + float32(n-1)*d.gap
		} else if dragging {
			g.height = chromeToolButton
		}
	}
	top, split, end := &groups[0], &groups[1], &groups[2]
	if split.height > 0 && end.height > 0 {
		split.after = shellFloor(d.gap / 2)
		end.before = d.gap - split.after
		split.height += split.after
		end.height += end.before
	}
	minimum := float32(0)
	if top.height > 0 && (split.height > 0 || end.height > 0) {
		minimum = d.gap
	}
	space := d.height - top.height - split.height - end.height
	return groups, max(minimum, space), space < minimum
}
