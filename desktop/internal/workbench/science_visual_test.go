//go:build vivahead && lithevisual

package workbench

import (
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/store"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"
)

func scienceHarness(t *testing.T, theme, language string) (*harness, *headless.Session) {
	t.Helper()
	return scienceHarnessAtScale(t, theme, language, 0)
}

func scienceHarnessAtScale(t *testing.T, theme, language string, scale float64) (*harness, *headless.Session) {
	t.Helper()
	prefs := store.At(t.TempDir())
	if err := prefs.Save(settingsFile, settings{Theme: themeChoice(theme), Language: language}); err != nil {
		t.Fatal(err)
	}
	var session *headless.Session
	h := newHarnessWithDriver(t, Options{Kernel: &testKernel{Client: core.NewClient()}, Store: prefs, Languages: []string{language}}, func(config app.Config) (*app.Driver, func(), error) {
		config.Width, config.Height = 1440, 900
		var err error
		session, err = headless.Open(config, nil, headless.Options{Scale: scale})
		if err != nil {
			return nil, nil, err
		}
		return session.Driver(), session.Close, nil
	})
	h.open(t.TempDir())
	h.app.ensureScienceLayout(h.app.project)
	h.settleChain()
	return h, session
}
