package workbench

import (
	"slices"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
)

func TestChromeStripeAllocation(t *testing.T) {
	for _, counts := range [][3]int{{}, {1, 0, 0}, {0, 2, 1}, {5, 0, 9}, {6, 1, 8}, {1, 29, 4}} {
		var c chromeState
		for i, z := range stripeZones(stripeLeft) {
			c.items[z] = make([]int, counts[i])
		}
		c.items[zoneRightTop] = make([]int, 4)
		for _, drag := range []bool{false, true} {
			for _, height := range []float32{360, 510, 600, 751, 900, 1500} {
				d := c.stripeDimensions(height, drag)
				if d.gap < 4 || d.gap > chromeToolGap || d.side < 24 || d.side > 30 || int(d.side)%2 != 0 {
					t.Fatalf("invalid button size or pitch: %+v", d)
				}
				for _, side := range []stripeSide{stripeLeft, stripeRight} {
					zones, space, scroll := d.groups(&c, side, drag)
					total := space
					for _, z := range zones {
						n := len(c.items[z.zone])
						want := float32(n)*d.side + float32(max(0, n-1))*d.gap
						if drag && n == 0 {
							want = chromeToolButton
						}
						if got := z.height - z.before - z.after; got != want {
							t.Fatalf("zone %d received %.0f for %d slots, want %.0f", z.zone, got, n, want)
						}
						total += z.height
					}
					if total < d.height || scroll != (total > d.height) {
						t.Fatalf("lost space at height %.0f: zones=%+v, spacer=%.0f, scroll=%v", height, zones, space, scroll)
					}
					if zones[0].height > 0 && zones[1].height+zones[2].height > 0 && space < d.gap {
						t.Fatal("missing separation after the top group")
					}
					if zones[1].height > 0 && zones[2].height > 0 && zones[1].after+zones[2].before != d.gap {
						t.Fatal("lower groups lost their shared gap")
					}
				}
			}
		}
	}
}

func openSASLibrariesAndGit(t *testing.T, h *harness) {
	t.Helper()
	a := h.app
	a.switchScienceProfile(a.project, &integrations.SAS)
	h.redraw()
	h.settleChain()
	// The first item in a stored bottom group is user configurable.
	if bottom := h.zoneItems(zoneBottomLeft); len(bottom) > 0 && bottom[0] != itemGit {
		a.reduceChrome(core.MoveChrome(itemGit, zoneNames[zoneBottomLeft], bottom[0]))
		h.redraw()
	}
	for _, id := range []string{itemScienceVariables, itemGit} {
		if !a.chrome.isOpen(catalogIndex[id]) {
			h.click(center(h.button(id)))
		}
	}
	h.settleChain()
}

func checkSASStripeButtons(t *testing.T, h *harness) {
	t.Helper()
	snapshot := h.driver.Snapshot()
	height := float32(snapshot.Height)
	d := h.app.chrome.stripeDimensions(height, false)
	for _, side := range []stripeSide{stripeLeft, stripeRight} {
		bottom := float32(titleBarHeight)
		for _, z := range stripeZones(side) {
			for _, id := range h.zoneItems(z) {
				r := h.button(id)
				if r.Width != d.side || r.Height != d.side || r.Y-bottom < stripeMinGap ||
					r.Bottom() > height-statusBarHeight || h.buttonHit(id).Bounds != r {
					t.Fatalf("inaccessible %s at %+v after y=%v, layout=%+v", id, r, bottom, d)
				}
				bottom = r.Bottom()
			}
		}
	}
	library, git := h.button(itemScienceVariables), h.button(itemGit)
	if git.Y-library.Bottom() != d.gap {
		t.Fatalf("SAS Libraries and Git gap %v, want %v", git.Y-library.Bottom(), d.gap)
	}
	for _, id := range []string{itemScienceVariables, itemGit} {
		r := h.button(id)
		painted := false
		for _, prim := range snapshot.Primitives {
			if prim.Bounds == r && prim.Color == h.app.theme.Primary {
				painted = true
				break
			}
		}
		if !painted || !h.buttonHit(id).Selected {
			t.Fatalf("missing active background or selection for %s", id)
		}
	}
}

func TestChromeStripeSASLibrariesAndGit(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	openSASLibrariesAndGit(t, h)
	for _, height := range []int{900, 600, 510} {
		if err := h.driver.Resize(1120, height); err != nil {
			t.Fatal(err)
		}
		h.settleChain()
		checkSASStripeButtons(t, h)
	}
	// A compact insertion mark must stay in the measured gap.
	above, below := h.button(itemProject), h.button(itemCommit)
	_, mark := h.app.dragInsertion(catalogIndex[itemFind], zoneLeftTop, below.X, below.Y+2, 510)
	if mark.Y < above.Bottom() || mark.Bottom() > below.Y {
		t.Fatalf("drag mark %+v overlaps adjacent buttons %+v, %+v", mark, above, below)
	}
	h.drag(center(h.button(itemFind)), gfx.Point{X: center(below).X, Y: below.Y + 2})
	h.settleChain()
	items := h.zoneItems(zoneLeftTop)
	if slices.Index(items, itemFind)+1 != slices.Index(items, itemCommit) {
		t.Fatalf("compact stripe reorder failed: %v", items)
	}
	checkSASStripeButtons(t, h)
	h.click(center(h.button(itemGit)))
	if !h.buttonHit(itemScienceVariables).Selected || h.buttonHit(itemGit).Selected {
		t.Fatal("collapsing Git changed the selection of SAS Libraries")
	}
	h.click(center(h.button(itemGit)))
	checkSASStripeButtons(t, h)
}
