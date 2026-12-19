package settingswindow

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/scienceprefs"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
)

func scienceSettingsWindow(lang i18n.Language, theme string, page pageID) *window {
	ctrl := NewController(Options{
		Text:               func() *i18n.Messages { return i18n.For(lang) },
		Language:           func() i18n.Language { return lang },
		SetScience:         func(before, next scienceprefs.Preferences) {},
		SetUseMagrittrPipe: func(bool) {},
	})
	w := newWindow(ctrl, Values{
		Language: lang.Code(), Theme: theme,
		Window: WindowState{Width: windowMinWidth, Height: windowMinHeight, Page: pageNames[page]},
	})
	ctrl.current = w
	w.science.find = func(ctx context.Context, provider *integrations.Provider) (string, error) {
		if provider == &integrations.R {
			return "/opt/R/bin/Rscript", nil
		}
		return "", datasession.ErrUnavailable
	}
	return w
}

func scienceSettingsExecutable(t *testing.T, name string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte("must never be launched"), 0700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestScienceSettingsNavigation(t *testing.T) {
	for _, tc := range []struct {
		lang  i18n.Language
		page  pageID
		query string
	}{
		{i18n.English, pageR, "Rscript"},
		{i18n.English, pageR, "Ark"},
		{i18n.English, pageR, "Air"},
		{i18n.English, pageR, "Start R automatically"},
		{i18n.Chinese, pageR, "自动启动"},
		{i18n.English, pageR, "CRAN"},
		{i18n.Chinese, pageR, "包源"},
		{i18n.English, pageSAS, "OpenIDE.Sas.exe"},
		{i18n.Chinese, pageR, "自动建议"},
		{i18n.Chinese, pageSAS, "桥接程序"},
	} {
		t.Run(tc.query, func(t *testing.T) {
			ctrl := NewController(Options{
				Text:               func() *i18n.Messages { return i18n.For(tc.lang) },
				Language:           func() i18n.Language { return tc.lang },
				SettingsNavigation: core.NewClient().SettingsNavigation,
			})
			w := newWindow(ctrl, Values{Language: tc.lang.Code()})
			w.science.find = func(context.Context, *integrations.Provider) (string, error) { return "", datasession.ErrUnavailable }
			d := openWindow(t, w)
			w.searchField.SetText(tc.query)
			var match row
			waitSettingsEffect(t, d, "built-in page in settings search", func() bool {
				for _, item := range w.rows {
					if item.page == tc.page && item.dynamic == "" {
						match = item
						return true
					}
				}
				return false
			})
			w.chooseRow(match)
			d.pump()
			crumbs := w.appendCrumbs(nil)
			if w.sess.page != tc.page || !w.sess.open[pageDataScience] || w.query != "" ||
				len(crumbs) != 2 || crumbs[0].title != w.text.Settings.DataScience || crumbs[1].title != titleOf(&w.text.Settings, tc.page) ||
				pageNamed(pageNames[tc.page]) != tc.page {
				t.Fatalf("wrong settings destination %v, crumbs %v", w.sess.page, crumbs)
			}
		})
	}
}

func TestScienceSettingsRAutoStart(t *testing.T) {
	w := scienceSettingsWindow(i18n.English, "light", pageR)
	var changes []scienceprefs.Preferences
	w.ctrl.opts.SetScience = func(before, next scienceprefs.Preferences) { changes = append(changes, next) }
	d := openWindow(t, w)
	waitSettingsEffect(t, d, "R discovery", func() bool { return w.science.r.work == nil })
	label := i18n.Shared(i18n.English, "desktop.science.preferences.autoStart")
	if !d.hit(label).Checked || len(changes) != 0 || !d.text(i18n.Shared(i18n.English, "desktop.science.preferences.nextLayout")) {
		t.Fatal("R startup should be enabled by default with the effective time visible")
	}
	d.click(i18n.Shared(i18n.English, "desktop.science.preferences.rTitle"))
	d.typeText("draft")
	d.click(label)
	d.pump()
	if d.hit(label).Checked || len(changes) != 1 || changes[0] != (scienceprefs.Preferences{DisableRAutoStart: true}) || w.science.r.input.Text() != "draft" {
		t.Fatal("disabling automatic startup should preserve the unapplied path and change only that switch")
	}
	d.click(w.text.Settings.RestoreDefaults)
	d.pump()
	if !d.hit(label).Checked || len(changes) != 2 || changes[1] != (scienceprefs.Preferences{}) {
		t.Fatal("restoring defaults should re-enable automatic R startup")
	}
	w.ctrl.ScienceChanged(scienceprefs.Preferences{DisableRAutoStart: true})
	d.pump()
	if d.hit(label).Checked || len(changes) != 2 {
		t.Fatal("an external edit must update the switch without writing it back")
	}
	w.requestPage(pageSAS)
	d.pump()
	if d.has(label) {
		t.Fatal("the R startup switch appeared on the SAS page")
	}
}

func TestScienceSettingsSeparateApplications(t *testing.T) {
	w := scienceSettingsWindow(i18n.English, "light", pageR)
	w.science.windows = true
	var changes [][2]scienceprefs.Preferences
	w.ctrl.opts.SetScience = func(before, next scienceprefs.Preferences) {
		changes = append(changes, [2]scienceprefs.Preferences{before, next})
	}
	rPath := scienceSettingsExecutable(t, "Custom Rscript.exe")
	sasPath := scienceSettingsExecutable(t, "OpenIDE.Sas.exe")
	w.science.browse = func(options app.OpenFileOptions) ([]string, error) {
		if len(options.Filters) != 1 || options.Filters[0].Pattern != "*.exe" {
			t.Fatal("Windows picker did not request an executable")
		}
		return []string{rPath}, nil
	}
	d := openWindow(t, w)
	label := func(key string) string { return i18n.Shared(i18n.English, "desktop.science.preferences."+key) }
	waitSettingsEffect(t, d, "R discovery", func() bool { return w.science.r.work == nil })
	if !d.text(i18n.SharedFormat(i18n.English, "desktop.science.preferences.auto", map[string]string{"path": "/opt/R/bin/Rscript"})) ||
		!d.hit(label("apply")).Disabled || len(changes) != 0 {
		t.Fatal("page did not start with the detected Rscript in read-only state")
	}
	d.click(label("rTitle"))
	d.typeText("relative.exe")
	d.click(label("apply"))
	waitSettingsEffect(t, d, "invalid path", func() bool { return w.science.r.invalid })
	if len(changes) != 0 || !d.wrapped(label("invalidWin")) || w.science.r.input.Text() != "relative.exe" {
		t.Fatal("invalid candidate was saved or discarded")
	}
	d.click(label("browse"))
	d.pump()
	if w.science.r.input.Text() != rPath || len(changes) != 0 || w.science.r.invalid {
		t.Fatal("browse should only edit the draft")
	}
	d.click(label("suggestions"))
	d.pump()
	if len(changes) != 1 || !changes[0][1].DisableRConsoleSuggestions || changes[0][1].Rscript != "" {
		t.Fatal("console preference committed an unrelated path")
	}
	w.requestPage(pageSAS)
	waitSettingsEffect(t, d, "SAS page", func() bool { return w.science.sas.ready && w.science.sas.work == nil })
	if !d.text(label("missing")) {
		t.Fatal("undetected bridge was not identified")
	}
	d.click(label("sasTitle"))
	d.typeText(sasPath)
	d.click(label("apply"))
	waitSettingsEffect(t, d, "SAS path application", func() bool { return w.sess.values.Science.SASExecutable == sasPath })
	d.click(label("stay"))
	d.pump()
	if len(changes) != 3 || changes[1][0] != changes[0][1] || changes[1][1].Rscript != "" || !changes[2][1].KeepSASConsole {
		t.Fatal("SAS settings replaced the independent R path or missed the panel change")
	}
	w.requestPage(pageR)
	d.pump()
	if w.science.r.input.Text() != rPath || !d.has(i18n.Shared(i18n.English, "desktop.science.pipe.label")) {
		t.Fatal("returning to R lost the path draft or pipe selector")
	}
	d.click(label("apply"))
	waitSettingsEffect(t, d, "Rscript application", func() bool { return w.sess.values.Science.Rscript == rPath })
	if len(changes) != 4 || changes[3][0] != changes[2][1] || changes[3][1].SASExecutable != sasPath {
		t.Fatal("R path application overwrote SAS settings")
	}
	d.click(label("clear"))
	d.pump()
	if w.sess.values.Science.Rscript != rPath {
		t.Fatal("clearing the field skipped explicit application")
	}
	d.click(label("apply"))
	waitSettingsEffect(t, d, "automatic mode", func() bool { return w.sess.values.Science.Rscript == "" })
	if len(changes) != 5 || w.science.r.resolved != "/opt/R/bin/Rscript" {
		t.Fatal("clear did not restore detected path")
	}
	d.click(w.text.Settings.RestoreDefaults)
	d.pump()
	if len(changes) != 6 || changes[5][1] != (scienceprefs.Preferences{}) {
		t.Fatal("restore left non-default science preferences")
	}
}

func TestScienceSettingsExternalEdit(t *testing.T) {
	w := scienceSettingsWindow(i18n.English, "dark", pageR)
	w.ctrl.opts.SetScience = func(before, next scienceprefs.Preferences) { t.Fatal("passive edit was written back") }
	w.science.browse = func(app.OpenFileOptions) ([]string, error) { return nil, app.ErrCanceled }
	d := openWindow(t, w)
	waitSettingsEffect(t, d, "initial discovery", func() bool { return w.science.r.work == nil })
	d.click(i18n.Shared(i18n.English, "desktop.science.preferences.rTitle"))
	d.typeText("draft")
	d.click(i18n.Shared(i18n.English, "desktop.science.preferences.browse"))
	other := scienceprefs.Preferences{Rscript: scienceSettingsExecutable(t, "new.exe"), KeepSASConsole: true}
	w.ctrl.ScienceChanged(other)
	waitSettingsEffect(t, d, "synchronized setting", func() bool {
		return w.sess.values.Science == other && w.science.r.work == nil
	})
	if !w.science.r.conflict || w.science.r.input.Text() != "draft" {
		t.Fatal("external path change erased draft")
	}
	d.click(i18n.Shared(i18n.English, "desktop.science.preferences.discard"))
	d.pump()
	if w.science.r.conflict || w.science.r.input.Text() != other.Rscript {
		t.Fatal("discard did not read the new stored value")
	}
}

func TestScienceSettingsExternalEditDuringApply(t *testing.T) {
	w := scienceSettingsWindow(i18n.English, "light", pageR)
	w.sess.values.Science.Rscript = scienceSettingsExecutable(t, "first.exe")
	w.ctrl.opts.SetScience = func(before, next scienceprefs.Preferences) { t.Fatal("superseded path was applied") }
	started, stopped := make(chan struct{}), make(chan struct{})
	w.science.find = func(ctx context.Context, _ *integrations.Provider) (string, error) {
		close(started)
		<-ctx.Done()
		close(stopped)
		return "", ctx.Err()
	}
	d := openWindow(t, w)
	waitSettingsEffect(t, d, "configured path", func() bool { return w.science.r.work == nil })
	d.click(i18n.Shared(i18n.English, "desktop.science.preferences.clear"))
	d.pump()
	d.click(i18n.Shared(i18n.English, "desktop.science.preferences.apply"))
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("clearing the path did not start discovery")
	}
	newPath := scienceSettingsExecutable(t, "second.exe")
	w.ctrl.ScienceChanged(scienceprefs.Preferences{Rscript: newPath})
	waitSettingsEffect(t, d, "replacement executable", func() bool {
		return w.sess.values.Science.Rscript == newPath && w.science.r.work == nil
	})
	select {
	case <-stopped:
	case <-time.After(3 * time.Second):
		t.Fatal("superseded discovery was not cancelled")
	}
	if !w.science.r.conflict || w.science.r.input.Text() != "" {
		t.Fatal("external change did not preserve the unapplied clear")
	}
}

func TestScienceSettingsSASUnavailable(t *testing.T) {
	w := scienceSettingsWindow(i18n.Chinese, "dark", pageSAS)
	w.science.windows = false
	w.science.find = func(context.Context, *integrations.Provider) (string, error) {
		return "", errors.New("bridge discovery must not run")
	}
	d := openWindow(t, w)
	d.pump()
	if !d.wrapped(i18n.Shared(i18n.Chinese, "desktop.science.preferences.windowsOnly")) || w.science.sas.effect != nil {
		t.Fatal("missing platform notice or unexpected discovery")
	}
	for _, key := range []string{"sasTitle", "browse", "stay"} {
		if !d.hit(i18n.Shared(i18n.Chinese, "desktop.science.preferences."+key)).Disabled {
			t.Fatalf("%s enabled on an unsupported platform", key)
		}
	}
}
