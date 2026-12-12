package settingswindow

import (
	"slices"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/scienceprefs"
)

func TestScienceRepositoriesDraft(t *testing.T) {
	w := scienceSettingsWindow(i18n.English, "light", pageR)
	var changes []scienceprefs.Preferences
	w.ctrl.opts.SetScience = func(before, next scienceprefs.Preferences) { changes = append(changes, next) }
	d := openWindow(t, w)
	label := func(key string) string { return i18n.Shared(i18n.English, "desktop.science.repositories."+key) }
	waitSettingsEffect(t, d, "R discovery", func() bool { return w.science.r.work == nil })
	if len(changes) != 0 || !d.hit(label("apply")).Disabled || !d.text(label("inherit")) {
		t.Fatal("opening R preferences changed the session's repositories")
	}
	d.click(label("mirror"))
	d.click(label("tuna"))
	d.pump()
	if w.science.repos.mirror.Text() != tunaCRAN || d.hit(label("apply")).Disabled || len(changes) != 0 {
		t.Fatal("mirror selection did not update the URL draft")
	}
	d.click(label("extra"))
	d.typeText("https://a.example/R/\nhttps://b.example")
	d.pump()
	if d.hit(label("apply")).Disabled || len(changes) != 0 {
		t.Fatal("valid repository draft disabled or committed early")
	}
	d.click(label("apply"))
	d.pump()
	if len(changes) != 1 || !d.hit(label("apply")).Disabled {
		t.Fatal("Apply should submit edits only once")
	}
	repos, err := changes[0].Repositories()
	if err != nil || !slices.Equal(repos, []string{tunaCRAN, "https://a.example/R", "https://b.example"}) {
		t.Fatalf("wrong source order: %v, %v", repos, err)
	}
	d.click(label("mirror"))
	d.click(label("custom"))
	d.pump()
	if d.focusedLabel() != label("mirrorURL") || !d.hit(label("apply")).Disabled {
		t.Fatal("selecting Custom must focus the URL editor and require a complete address")
	}
	d.typeText("http://unsupported.example")
	d.pump()
	if len(changes) != 1 || !d.hit(label("apply")).Disabled || !d.wrapped(label("invalid")) {
		t.Fatal("insecure URL did not show actionable validation")
	}
	d.click(label("discard"))
	d.pump()
	if len(changes) != 1 || w.science.repos.mirror.Text() != tunaCRAN {
		t.Fatal("discard did not restore the last applied mirror")
	}
	d.click(label("clearAll"))
	d.pump()
	if len(changes) != 1 || !d.text(label("inherit")) || d.hit(label("apply")).Disabled {
		t.Fatal("reset should remain a draft")
	}
	d.click(label("apply"))
	d.pump()
	if len(changes) != 2 || changes[1] != (scienceprefs.Preferences{}) {
		t.Fatal("applying reset must return to the session repositories")
	}
}

func TestScienceRepositoriesExternalEdit(t *testing.T) {
	w := scienceSettingsWindow(i18n.Chinese, "dark", pageR)
	w.ctrl.opts.SetScience = func(before, next scienceprefs.Preferences) { t.Fatal("external refresh wrote back a draft") }
	d := openWindow(t, w)
	label := func(key string) string { return i18n.Shared(i18n.Chinese, "desktop.science.repositories."+key) }
	waitSettingsEffect(t, d, "R discovery", func() bool { return w.science.r.work == nil })
	d.click(label("mirrorURL"))
	d.typeText("https://draft.example")
	other := scienceprefs.Preferences{RRepositories: "https://external.example"}
	w.ctrl.ScienceChanged(other)
	d.pump()
	if w.science.repos.mirror.Text() != "https://draft.example" || w.science.repos.extra.Text() != other.RRepositories || w.science.repos.conflict {
		t.Fatal("unrelated external change should merge")
	}
	other.CRANMirror = ustcCRAN
	w.ctrl.ScienceChanged(other)
	d.pump()
	if w.science.repos.mirror.Text() != "https://draft.example" || !d.hit(label("apply")).Disabled || !d.wrapped(label("conflict")) {
		t.Fatal("concurrent mirror edit must retain the draft and block overwrite")
	}
	d.click(label("discard"))
	d.pump()
	if w.science.repos.mirror.Text() != ustcCRAN || w.science.repos.conflict || !d.hit(label("apply")).Disabled {
		t.Fatal("discard did not load current values")
	}
}

func TestScienceRepositoriesHidden(t *testing.T) {
	w := scienceSettingsWindow(i18n.English, "light", pageR)
	w.sess.values.Science.CRANMirror = "https://private.invalid?key=not-for-display"
	w.ctrl.opts.SetScience = func(before, next scienceprefs.Preferences) { t.Fatal("opening settings overwrote invalid data") }
	d := openWindow(t, w)
	waitSettingsEffect(t, d, "R discovery", func() bool { return w.science.r.work == nil })
	if w.science.repos.mirror.Text() != "" || !d.wrapped(i18n.Shared(i18n.English, "desktop.science.repositories.hidden")) {
		t.Fatal("invalid stored mirror must be hidden")
	}
	for _, item := range d.driver.Snapshot().Labels {
		if strings.Contains(item.Value, "not-for-display") {
			t.Fatal("invalid URL echoed to the window")
		}
	}
}
