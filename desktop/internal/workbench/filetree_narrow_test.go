package workbench

import (
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/vivaui/viva/gfx"
)

func TestProjectTreeNarrowActions(t *testing.T) {
	root := t.TempDir()
	writeTreeFiles(t, root, "src/model.R")
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	p := h.openTree(t, root)
	a := h.app
	title := a.toolTitle(a.chrome.catalog[catalogIndex[itemProject]])
	for _, tc := range []struct {
		width float32
		shown int
	}{{160, 0}, {176, 1}, {208, 2}, {320, 4}, {176, 1}} {
		a.layout.left = tc.width
		h.redraw()
		h.settleChain()
		var header gfx.Rect
		hits := h.driver.Snapshot().Hits
		for _, hit := range hits {
			if hit.Label == h.shared("desktop.panel.header") && hit.Value == title {
				header = hit.Bounds
			}
		}
		if header.Width < tc.width-1 || header.Width > tc.width+1 {
			t.Fatalf("wanted %gpt project header, got %+v", tc.width, header)
		}
		options := h.treeAction(treeActionOptions)
		first := options.Bounds.X
		for i := 0; i < tc.shown; i++ {
			button := h.treeAction(i)
			first = min(first, button.Bounds.X)
		}
		if first-header.X < 54 {
			t.Fatalf("buttons leave no room for title at %gpt: %+v, x=%g", tc.width, header, first)
		}
		var hide gfx.Rect
		for _, hit := range hits {
			b := hit.Bounds
			if hit.Label == a.text.Panel.Hide && !hit.IsLabel && b.Y >= header.Y && b.Bottom() <= header.Bottom() && b.X >= options.Bounds.Right() && b.Right() <= header.Right() {
				hide = b
			}
		}
		if hide.Width < shellHideSize || options.Bounds.Width < shellHideSize {
			t.Fatalf("clipped controls at %gpt: menu=%+v, hide=%+v", tc.width, options.Bounds, hide)
		}
		if tc.shown == 4 {
			continue
		}
		h.click(center(options.Bounds))
		for i := tc.shown; i < 4; i++ {
			h.popupHit(treeActionLabel(h, i))
		}
		h.popupHit(h.shared("desktop.files.compactFolders"))
		if tc.width == 160 {
			h.popupClick(treeActionLabel(h, treeActionExpand))
			awaitDocumentState(t, h, func() bool { return !p.tree.expandingAll })
			if n := p.tree.find("src"); n == nil || !n.expanded || !n.listed {
				t.Fatal("Expand All from the compact menu did not open src")
			}
		} else {
			h.popupClick(treeActionLabel(h, treeActionCollapse))
			if n := p.tree.find("src"); n == nil || n.expanded {
				t.Fatal("Collapse All from the compact menu did not close src")
			}
		}
	}
}

func TestProjectTreeMenuResize(t *testing.T) {
	for _, keyboard := range []bool{false, true} {
		name := "pointer"
		if keyboard {
			name = "keyboard"
		}
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			writeTreeFiles(t, root, "src/model.R")
			h := newHarness(t, &testKernel{Client: core.NewClient()})
			p := h.openTree(t, root)
			compact := h.app.compactFolders()
			h.app.layout.left = 176
			h.redraw()
			h.settleChain()
			h.click(center(h.treeAction(treeActionOptions).Bounds))
			at := center(h.popupHit(treeActionLabel(h, treeActionRefresh)))
			if keyboard {
				h.key(gfx.KeyDown)
			} else if err := h.driver.Press(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
				t.Fatal(err)
			}
			h.app.layout.left = 208
			h.redraw()
			h.settleChain()
			if p.tree.optionsOpen || h.hasPopupItem(treeActionLabel(h, treeActionExpand)) {
				t.Fatal("menu retained the selection when its first command changed")
			}
			if keyboard {
				h.key(gfx.KeyEnter)
			} else if err := h.driver.Release(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
				t.Fatal(err)
			}
			h.settleChain()
			if n := p.tree.find("src"); n == nil || n.expanded || compact != h.app.compactFolders() {
				t.Fatal("resizing retargeted the pressed menu item")
			}
		})
	}
}
