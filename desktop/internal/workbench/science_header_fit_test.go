package workbench

import (
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
)

func checkScienceHeaderFit(t *testing.T, h *harness, inline bool) {
	t.Helper()
	a, p := h.app, h.app.project
	hits := scienceConsoleHeaderHits(t, h)
	header := hits[h.shared("desktop.panel.header")].Bounds
	visible := func(title string) bool {
		for _, text := range h.driver.Snapshot().Labels {
			mid := center(text.Bounds)
			if text.Value == title && mid.X >= header.X && mid.X < header.Right() && mid.Y >= header.Y && mid.Y < header.Bottom() {
				return true
			}
		}
		return false
	}
	title := a.toolTitle(catalog[catalogIndex[itemScience]])
	if !visible(title) {
		t.Fatalf("clipped console name %q at width %.0f", title, header.Width)
	}
	for _, hit := range hits {
		if hit.Role == gfx.RoleTab && !visible(hit.Label) {
			t.Fatalf("clipped tab %q at width %.0f", hit.Label, header.Width)
		}
	}
	status, _ := a.scienceSessionStatus(p)
	if !visible(status) && hits[status].Role != gfx.RoleStatus {
		t.Fatalf("incomplete status without a tooltip for %q", status)
	}
	var right float32
	for _, button := range a.scienceSessionButtons(p) {
		hit, found := hits[button.label]
		if inline != found || found && (hit.Bounds.X < right || hit.Bounds.Width != shellHideSize || hit.Bounds.Right() > header.Right()) {
			t.Fatalf("inline=%v but %q has bounds %+v in %.0fpt dock", inline, button.label, hit.Bounds, header.Width)
		}
		right = hit.Bounds.Right()
	}
}

func TestScienceHeaderFit(t *testing.T) {
	for _, provider := range []*integrations.Provider{&integrations.R, &integrations.SAS} {
		for _, language := range []string{"en-US", "zh-Hans"} {
			t.Run(provider.Name+"/"+language, func(t *testing.T) {
				h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{language})
				if err := h.driver.Resize(1440, 900); err != nil {
					t.Fatal(err)
				}
				h.open(t.TempDir())
				a, p := h.app, h.app.project
				a.switchScienceProfile(p, provider)
				s := &p.science
				if s.active() != provider {
					a.changeScience(p, provider, nil)
				}
				if provider == &integrations.R {
					openAgentContextFile(t, h, "fit.R", "mean(1:3)\n")
				} else {
					openAgentContextFile(t, h, "fit.sas", "proc print; run;\n")
				}
				a.selectScienceTool(p, itemScience)
				h.settleChain()
				s.client = datasession.New(p.ctx, provider, p.root)
				t.Cleanup(func() { s.client.Close(); s.client = nil })
				s.activeRRecord().name = "Statistical analysis"
				s.activeRRecord().version = "4.6.2"
				h.redraw()
				checkScienceHeaderFit(t, h, true)
				dock := func(width float32) {
					t.Helper()
					a.layout.right = width
					a.reduceChrome(core.MoveChrome(itemScience, core.ZoneRightBottom, ""))
					a.selectScienceTool(p, itemScience)
					h.redraw()
					h.settleChain()
					if got := scienceConsoleHeaderHits(t, h)[h.shared("desktop.panel.header")].Bounds.Width; got < width-2 || got > width+2 {
						t.Fatalf("expected %.0fpt right dock, got %.0fpt", width, got)
					}
				}
				// The relocated console shares this dock with multiple existing panes.
				dock(430)
				checkScienceHeaderFit(t, h, true)
				dock(240)
				checkScienceHeaderFit(t, h, false)
				h.click(center(scienceConsoleHeaderHits(t, h)[h.shared("desktop.science.panelOptions")].Bounds))
				h.popupHit(h.shared("desktop.science.restart"))
				h.popupHit(h.shared("desktop.science.stop"))
				h.key(gfx.KeyEscape)
				dock(560)
				checkScienceHeaderFit(t, h, true)
			})
		}
	}
}
