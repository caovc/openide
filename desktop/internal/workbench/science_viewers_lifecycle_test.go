package workbench

import (
	"testing"

	"github.com/1lck/Lithe-IDEA/desktop/internal/core"
)

// Replacing a widget can occur in a background result while another panel
// covers the Viewer. No later paint should be needed to retire the old site.
func TestScienceViewersReplaceHiddenWidget(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	pages := fakePreviews(h)
	root := t.TempDir()
	first := scienceWidgetFixture(t, root, "first")
	next := scienceWidgetFixture(t, root, "next")
	h.open(root)
	a, p := h.app, h.app.project
	a.setScienceWidget(p, first)
	a.openToolWindow(itemScienceViewer)
	h.settleChain()
	a.openToolWindow(itemSciencePlots)
	h.settleChain()
	if len(*pages) != 1 || (*pages)[0].closed {
		t.Fatal("switching panels should leave the current widget in the shared preview cache")
	}
	a.setScienceWidget(p, next)
	if !(*pages)[0].closed {
		t.Fatal("the old widget retained an open page after replacement")
	}
}
