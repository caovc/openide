package workbench

import (
	"testing"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestSciencePlotHistoryKeys(t *testing.T) {
	a, page := sciencePlotSourcePage(i18n.English, 490)
	v := &a.project.science.scienceViewers
	v.addPlots([]string{"plot-2.png", "plot-3.png", "plot-4.png"}, nil)
	d, err := app.NewDriver(ui.Configure(page, app.Config{Width: 660, Height: 360}), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	press := func(key gfx.Key) {
		t.Helper()
		if err := d.Key(key, 0); err != nil {
			t.Fatal(err)
		}
		if err := d.Pump(); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.Pump(); err != nil {
		t.Fatal(err)
	}
	arrow := sciencePlotSourceToolbarHit(t, d, i18n.Shared(i18n.English, "desktop.science.previous"))
	for range 18 {
		if d.Snapshot().Focused == arrow.ID {
			break
		}
		press(gfx.KeyTab)
	}
	if d.Snapshot().Focused != arrow.ID {
		t.Fatal("could not focus Previous")
	}
	for _, want := range []int{2, 1} {
		press(gfx.KeyEnter)
		if v.plotIndex != want || d.Snapshot().Focused != arrow.ID {
			t.Fatalf("previous: selected %d, want %d, retained focus=%v", v.plotIndex, want, d.Snapshot().Focused == arrow.ID)
		}
	}
}
