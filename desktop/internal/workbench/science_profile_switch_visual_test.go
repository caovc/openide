//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/store"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"
)

func TestScienceProfileSwitchHiDPI(t *testing.T) {
	prefs := store.At(t.TempDir())
	if err := prefs.Save(settingsFile, map[string]string{"theme": "light"}); err != nil {
		t.Fatal(err)
	}
	var session *headless.Session
	h := newHarnessWithDriver(t, Options{Kernel: core.NewClient(), Store: prefs, Languages: []string{"zh-Hans"}}, func(config app.Config) (*app.Driver, func(), error) {
		var err error
		config.Width, config.Height = minWindowWidth, minWindowHeight
		session, err = headless.Open(config, nil, headless.Options{Scale: 2})
		if err != nil {
			return nil, nil, err
		}
		return session.Driver(), session.Close, nil
	})
	root := filepath.Join(t.TempDir(), "长期随访研究与综合数据分析项目-Longitudinal-Study")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
	h.open(root)
	h.settleChain()
	checkScienceProfileTitle(t, h, minWindowWidth)
	sas := h.shared("desktop.science.profile.layoutSAS")
	h.clickNamed(sas)
	if !h.pageHit(sas).Checked {
		t.Fatal("SAS layout was not selectable at 2x scale")
	}
	h.redraw()
	h.settleChain()
	h.frames()
	checkScienceProfileTitle(t, h, minWindowWidth)
	checkScienceProfileStripes(t, h, minWindowHeight)
	if out := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); out != "" {
		if err := os.MkdirAll(out, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := session.Screenshot(filepath.Join(out, "science-profile-switch-2x.png")); err != nil {
			t.Fatal(err)
		}
	}
}
