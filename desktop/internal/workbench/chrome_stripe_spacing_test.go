package workbench

import (
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/vivaui/viva/gfx"
)

// Exercise both group boundaries, including the normally empty lower left
// slot. Keep each half of the visual gap part of its adjacent drop zone.
func TestChromeStripeSpacing(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	h.moveChromeTo(itemFind, zoneLeftBottom)
	for _, height := range []int{900, 510} {
		if err := h.driver.Resize(1280, height); err != nil {
			t.Fatal(err)
		}
		h.settleChain()
		snapshot := h.driver.Snapshot()
		stripes := dragStripeRects(gfx.Rect{Width: float32(snapshot.Width), Height: float32(snapshot.Height)})
		for _, side := range []stripeSide{stripeLeft, stripeRight} {
			zones, stripe := stripeZones(side), stripes[side]
			previous := float32(0)
			minGap := float32(2)
			if height == 900 {
				minGap = chromeToolGap
			}
			for _, z := range zones {
				for _, i := range h.app.chrome.items[z] {
					id := h.app.chrome.catalog[i].id
					r := h.button(id)
					if r.Width < 24 || r.Height < 24 || r.Y < stripe.Y || r.Bottom() > stripe.Bottom() {
						t.Fatalf("height %d, %s button outside stripe or too small %+v", height, id, r)
					}
					if previous != 0 && r.Y-previous < minGap {
						t.Fatalf("height %d, gap before %s is %v, want at least %v", height, id, r.Y-previous, minGap)
					}
					previous = r.Bottom()
				}
			}
			rects := &h.app.chrome.zoneRects
			top, split, end := rects[zones[0]], rects[zones[1]], rects[zones[2]]
			if split.Bottom() != end.Y {
				t.Fatalf("gap in drop targets %+v and %+v", split, end)
			}
			for i, offset := range []float32{-0.5, 0.5} {
				p := gfx.Point{X: center(stripe).X, Y: end.Y + offset}
				if z, ok := dragStripeZoneAt(p, stripe, side, top, split, end); !ok || z != zones[1+i] {
					t.Fatalf("drop at %+v chose %v (ok=%v), want %v", p, z, ok, zones[1+i])
				}
			}
		}
	}
}

func TestChromeStripeSpacingScroll(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	if err := h.driver.Resize(1100, 360); err != nil {
		t.Fatal(err)
	}
	h.settleChain()
	at := center(h.button(itemProject))
	if err := h.driver.Scroll(gfx.ScrollEvent{X: at.X, Y: at.Y, DeltaY: 2000, Precise: true}); err != nil {
		t.Fatal(err)
	}
	h.settleChain()
	last := h.button(itemDebug)
	if last.Bottom() > float32(h.driver.Snapshot().Height)-statusBarHeight || last.Height < 24 ||
		last.Y-h.button(itemTests).Bottom() < 2 {
		t.Fatalf("last tool inaccessible after scrolling %+v", last)
	}
}

func openStripeHelpAndBackground(t *testing.T, h *harness) {
	t.Helper()
	h.click(center(h.button(itemScienceHelp)))
	h.settleChain()
	h.click(center(h.button(itemBackground)))
	h.settleChain()
	if !h.app.backdropOpen || !h.app.chrome.isOpen(catalogIndex[itemScienceHelp]) ||
		!h.buttonHit(itemScienceHelp).Selected || !h.buttonHit(itemBackground).Selected {
		t.Fatal("the background popover must preserve Help and both selected states")
	}
	if gap := h.button(itemBackground).Y - h.button(itemScienceHelp).Bottom(); gap < 2 {
		t.Fatalf("gap between Help and Background is %v", gap)
	}
}

func TestChromeStripeSpacingBackground(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	openStripeHelpAndBackground(t, h)
	for _, tc := range []struct {
		id   string
		fill gfx.Color
	}{
		{itemScienceHelp, h.app.theme.Primary},
		{itemBackground, h.app.colors.Active},
	} {
		bounds := h.button(tc.id)
		painted := false
		for _, primitive := range h.driver.Snapshot().Primitives {
			if primitive.Bounds == bounds && primitive.Color == tc.fill {
				painted = true
				break
			}
		}
		if !painted {
			t.Errorf("stripe item %s missing fill %v at %+v", tc.id, tc.fill, bounds)
		}
	}
	h.click(center(h.frontLabeled(h.shared("desktop.workbenchBackground.close"))))
	h.settleChain()
	if h.app.backdropOpen || !h.buttonHit(itemScienceHelp).Selected || h.buttonHit(itemBackground).Selected {
		t.Fatal("closing the popover changed the active tool")
	}
}
