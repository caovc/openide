package settingswindow

import (
	"slices"
	"testing"

	"github.com/1lck/Lithe-IDEA/desktop/internal/i18n"
)

func TestEditorRPipeOperator(t *testing.T) {
	var changes []bool
	ctrl := NewController(Options{SetUseMagrittrPipe: func(value bool) { changes = append(changes, value) }})
	w := newWindow(ctrl, Values{Language: "en"})
	ctrl.current = w
	w.sess.page = pageEditor
	d := openWindow(t, w)
	d.pump()
	lang := i18n.English
	if !d.text(RPipeLabel(lang, false)) || len(changes) != 0 {
		t.Fatal("opening the editor settings did not show the native pipe by default")
	}
	d.click(i18n.Shared(lang, "desktop.science.pipe.label"))
	d.click(RPipeLabel(lang, true))
	d.pump()
	if !slices.Equal(changes, []bool{true}) || !w.sess.values.UseMagrittrPipe {
		t.Fatalf("choosing magrittr did not reach the owner: %v", changes)
	}
	ctrl.MagrittrPipeChanged(false)
	d.pump()
	if !d.text(RPipeLabel(lang, false)) || len(changes) != 1 {
		t.Fatal("console change was lost or written back from the settings window")
	}
	ctrl.MagrittrPipeChanged(true)
	d.pump()
	d.click(w.text.Settings.RestoreDefaults)
	d.pump()
	if !slices.Equal(changes, []bool{true, false}) || w.sess.values.UseMagrittrPipe {
		t.Fatalf("restoring defaults did not select the native pipe: %v", changes)
	}
}

func TestRPipeOperatorOnLanguagePage(t *testing.T) {
	var enabled bool
	w, d := languagesWindow(t, func(opts *Options) {
		opts.SetUseMagrittrPipe = func(value bool) { enabled = value }
	}, "r")
	w.selectSettingsPage(pageLanguages, w.languagePages()[0].Key)
	label := i18n.Shared(i18n.English, "desktop.science.pipe.label")
	d.until("editor preference alongside language controls", func() bool {
		return d.has(label) && w.pluginSettings.loaded && d.wrapped("Run checks")
	})
	d.click(label)
	d.click(RPipeLabel(i18n.English, true))
	d.pump()
	if !enabled || w.pluginSettings.hasDraft() {
		t.Fatal("changing the pipe must only update the user preference")
	}
	w.selectSettingsPage(pageEditor, "")
	d.until("same pipe in the editor settings", func() bool { return d.text(RPipeLabel(i18n.English, true)) })
}
