package workbench

import (
	"runtime"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
)

func checkScienceProfileTitle(t *testing.T, h *harness, width int) {
	t.Helper()
	project := h.pageHit(h.app.text.Title.ProjectMenu).Bounds
	r := h.pageHit(h.shared("desktop.science.profile.layoutR"))
	sas := h.pageHit(h.shared("desktop.science.profile.layoutSAS"))
	options := h.pageHit(h.shared("desktop.science.profile.options")).Bounds
	run, gear := h.button(itemRunConfig), h.button(itemTitleSettings)
	if r.Role != gfx.RoleRadio || sas.Role != gfx.RoleRadio || r.Checked == sas.Checked ||
		r.Bounds.Width < 34 || sas.Bounds.Width < 34 || r.Bounds.Height < 20 || sas.Bounds.Height < 20 ||
		project.X+project.Width > r.Bounds.X || r.Bounds.X+r.Bounds.Width > sas.Bounds.X ||
		sas.Bounds.X+sas.Bounds.Width > options.X || options.X+options.Width > run.X || gear.X+gear.Width > float32(width) {
		t.Fatalf("title at %d: project %v, R %v, SAS %v, options %v, run %v, settings %v",
			width, project, r.Bounds, sas.Bounds, options, run, gear)
	}
}

func checkScienceProfileStripes(t *testing.T, h *harness, height int) {
	t.Helper()
	c := h.app.chrome
	for _, z := range []zone{zoneLeftTop, zoneLeftBottom, zoneBottomLeft, zoneRightTop, zoneRightBottom, zoneBottomRight} {
		for _, i := range c.items[z] {
			rect := c.rects[i]
			if rect.Height < 24 || rect.Y < titleBarHeight || rect.Bottom() > float32(height)-statusBarHeight {
				t.Fatalf("stripe item %s outside %d-high workspace: %v", c.catalog[i].id, height, rect)
			}
		}
	}
}

func TestScienceProfileShortWindow(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(scienceLayoutProject(t))
	if err := h.driver.Resize(640, 520); err != nil {
		t.Fatal(err)
	}
	h.settleChain()
	for _, target := range []*integrations.Provider{&integrations.SAS, &integrations.R} {
		h.app.switchScienceProfile(h.app.project, target)
		h.redraw()
		h.settleChain()
		checkScienceProfileStripes(t, h, 520)
	}
}

func TestScienceProfileSwitchTitleAndMenus(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	a := h.app
	r := h.shared("desktop.science.profile.layoutR")
	sas := h.shared("desktop.science.profile.layoutSAS")
	if _, ok := h.findPageHit(sas); ok {
		t.Fatal("welcome screen offers a project layout")
	}
	h.open(t.TempDir()) // No analysis project marker or script is required.
	p := a.project
	for _, width := range []int{1280, minWindowWidth, 640} {
		if err := h.driver.Resize(width, 640); err != nil {
			t.Fatal(err)
		}
		h.settleChain()
		checkScienceProfileTitle(t, h, width)
	}
	if !h.pageHit(r).Checked || !a.nativeMenuItem(desktopMenuCommand(t, a, "science.layoutR")).checked {
		t.Fatal("title and native menu did not show the default R layout")
	}
	s := &p.science
	s.console = "> original <- data.frame(x = 1)\n"
	s.tables.recent = &scienceTableTab{page: &datasession.Table{Name: "original"}}
	oldTable := desktopMenuCommand(t, a, "science.table")
	h.clickNamed(sas)
	if p.scienceProfile() != &integrations.SAS || !h.pageHit(sas).Checked || h.pageHit(r).Checked ||
		s.active() != &integrations.R || s.client != nil || s.busy || len(a.prompts.queue) != 0 {
		t.Fatal("choosing SAS should only change the layout")
	}
	menu := scienceDesktopActions(t, a)
	if !a.nativeMenuItem(menu["science.layoutSAS"]).checked || a.nativeMenuItem(menu["science.layoutR"]).checked ||
		!menu["science.start"].runnable() || menu["science.table"].runnable() ||
		menu[toolCommandPrefix+itemSciencePlots].runnable() || menu[toolCommandPrefix+itemScienceHistory].runnable() {
		t.Fatal("menu mixed R data and panels into the SAS layout or hid the R session")
	}
	a.runCommand(oldTable, surfaceMenu)
	if len(s.tables.open) != 0 {
		t.Fatal("stale menu reopened a table from the previous layout")
	}
	s.busy = true
	a.runCommand(menu["science.layoutR"], surfaceMenu)
	if p.scienceProfile() != &integrations.SAS || scienceDesktopActions(t, a)["science.layoutR"].runnable() {
		t.Fatal("late layout choice bypassed a busy session")
	}
	s.busy = false
	if runtime.GOOS == "darwin" {
		a.runCommand(desktopMenuCommand(t, a, "science.layoutR"), surfaceMenu)
		a.invalidator.Invalidate()
		h.settleChain()
	} else {
		h.clickNamed(h.shared("desktop.menu.open"))
		h.popupClick(h.shared("desktop.science.title"))
		h.popupClick(r)
	}
	if p.scienceProfile() != &integrations.R || !h.pageHit(r).Checked || a.title.menuOpen ||
		!scienceDesktopActions(t, a)["science.table"].runnable() {
		t.Fatal("the menu did not restore the R layout and its previous table")
	}
}
