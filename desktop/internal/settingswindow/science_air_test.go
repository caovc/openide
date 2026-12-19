package settingswindow

import (
	"testing"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/scienceprefs"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
)

func TestScienceSettingsAir(t *testing.T) {
	w := scienceSettingsWindow(i18n.English, "light", pageR)
	var changes []scienceprefs.Preferences
	w.ctrl.opts.SetScience = func(before, next scienceprefs.Preferences) { changes = append(changes, next) }
	air := scienceSettingsExecutable(t, "air.exe")
	label := func(key string) string { return i18n.Shared(i18n.English, "desktop.science."+key) }
	w.science.browse = func(opts app.OpenFileOptions) ([]string, error) {
		if opts.Title != label("air.choose") {
			t.Errorf("unexpected picker title %q", opts.Title)
		}
		return []string{air}, nil
	}
	d := openWindow(t, w)
	waitSettingsEffect(t, d, "R discovery", func() bool { return w.science.r.work == nil })
	d.click(label("preferences.rTitle"))
	d.typeText("R draft")
	bottom := func() {
		t.Helper()
		if err := d.driver.Scroll(gfx.ScrollEvent{X: 700, Y: 400, DeltaY: 1800, Precise: true}); err != nil {
			t.Fatal(err)
		}
		d.pump()
	}
	bottom()
	d.click(label("air.title"))
	d.typeText("relative/air")
	d.click(label("preferences.apply"))
	waitSettingsEffect(t, d, "invalid Air executable", func() bool { return w.science.air.invalid })
	if len(changes) != 0 || w.science.r.invalid || w.science.r.input.Text() != "R draft" {
		t.Fatal("editing the formatter should preserve the R launcher draft")
	}
	bottom()
	d.click(label("preferences.browse"))
	d.pump()
	if len(changes) != 0 || w.science.air.input.Text() != air {
		t.Fatal("choosing Air should only update its draft")
	}
	d.click(label("preferences.apply"))
	waitSettingsEffect(t, d, "apply Air executable", func() bool { return w.science.air.work == nil && len(changes) > 0 })
	if len(changes) != 1 || changes[0] != (scienceprefs.Preferences{AirExecutable: air}) ||
		w.science.r.input.Text() != "R draft" || !d.text(label("air.applyHint")) {
		t.Fatal("Air must take effect independently from the next R session")
	}
	bottom()
	d.click(label("preferences.clear"))
	d.pump()
	if len(changes) != 1 {
		t.Fatal("clearing the formatter must require applying the edit")
	}
	d.click(label("preferences.apply"))
	waitSettingsEffect(t, d, "restore language service", func() bool { return w.science.air.work == nil && len(changes) > 1 })
	if len(changes) != 2 || changes[1] != (scienceprefs.Preferences{}) || !d.text(label("air.empty")) {
		t.Fatal("unconfigured formatter did not restore language service behavior")
	}
}
