package workbench

import (
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/uistyle"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func sciencePlotSourcePage(lang i18n.Language, width int) (*App, *ui.Page) {
	a := &App{project: &project{}, systemLanguage: lang}
	a.theme, a.colors = lightLook()
	if lang == i18n.Chinese {
		a.theme, a.colors = darkLook()
	}
	p := a.project
	p.trust.codeAllowed.Store(true)
	p.science.provider, p.science.client = &integrations.R, &datasession.Client{}
	p.science.addPlots([]string{"plot-1.png"}, &datasession.PlotSource{Path: "analysis.R", Line: 3, Version: "recorded"})
	canvas := &imageCanvas{state: canvasReady}
	canvas.bitmap.Width, canvas.bitmap.Height = 640, 480
	page := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
		ui.Row(c).Fill().Children(func() {
			ui.Container(c).Width(float32(width)).FillHeight().Shrink(0).Clip().Background(a.colors.Editor).Children(func() {
				a.sciencePlotToolbar(c, p, "plot-1.png", canvas)
			})
		})
	}})
	return a, page
}

func sciencePlotSourceToolbarHit(t *testing.T, driver *app.Driver, label string) gfx.Hit {
	t.Helper()
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == label && !hit.IsLabel {
			return hit
		}
	}
	t.Fatalf("missing plot action %q", label)
	return gfx.Hit{}
}

func TestSciencePlotSourceToolbar(t *testing.T) {
	for _, width := range []int{154, 174, 202, 274, 320, 352, 379, 380, 452, 480} {
		a, page := sciencePlotSourcePage(i18n.English, width)
		driver, err := app.NewDriver(ui.Configure(page, app.Config{Width: 780, Height: 420}), nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(driver.Close)
		if err := driver.Pump(); err != nil {
			t.Fatal(err)
		}
		find := func(label string) gfx.Hit {
			t.Helper()
			hit := sciencePlotSourceToolbarHit(t, driver, label)
			if hit.Bounds.Width < 14 || hit.Bounds.X < 0 || hit.Bounds.Right() > float32(width) || hit.Disabled {
				t.Fatalf("plot action at width %d: %+v", width, hit)
			}
			return hit
		}
		copy := sciencePlotSourceToolbarHit(t, driver, i18n.Shared(a.language(), "desktop.science.viewer.copyPlot"))
		if !copy.Disabled || copy.Bounds.Width < 14 || copy.Bounds.X < 0 || copy.Bounds.Right() > float32(width) {
			t.Fatalf("copy without a loaded PNG at width %d: %+v", width, copy)
		}
		if width < 380 {
			more := find(i18n.Shared(a.language(), "desktop.science.viewer.more"))
			at := center(more.Bounds)
			if err := driver.Click(at.X, at.Y); err != nil {
				t.Fatal(err)
			}
			if err := driver.Pump(); err != nil {
				t.Fatal(err)
			}
			if !page.Overlay() {
				t.Fatalf("missing narrow toolbar menu at %d", width)
			}
			hit := sciencePlotSourceToolbarHit(t, driver, i18n.Shared(a.language(), "desktop.science.plotSource.open"))
			if hit.Disabled || hit.Bounds.Width < 30 {
				t.Fatalf("missing narrow action: %+v", hit)
			}
			continue
		}
		find(i18n.Shared(a.language(), "desktop.science.plotSource.open"))
		find(i18n.Shared(a.language(), "desktop.science.discard"))
	}
}
