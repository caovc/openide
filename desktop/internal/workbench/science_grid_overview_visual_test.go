//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
)

func TestVisualScienceGridProfile(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, style := range []struct{ theme, language, query string }{{"light", "zh-Hans", "净"}, {"dark", "en", "group"}} {
		t.Run(style.theme+"-"+style.language, func(t *testing.T) {
			h, window := scienceHarness(t, style.theme, style.language)
			p, data := h.app.project, gridProfileFixture()
			data.Rows = data.Rows[:100]
			h.app.showScienceTable(p, nil, data, datasession.Request{Op: "table", Name: data.Name})
			h.redraw()
			h.settleChain()
			h.sendNamed(h.shared("desktop.science.grid.overview"))
			h.settleChain()
			h.typeText(style.query)
			h.sendNamed(h.shared("desktop.science.grid.profile.open"))
			h.settleChain()
			v := p.science.tables.recent.grid.overview.profile
			if v == nil || len(v.bins) == 0 {
				t.Fatal("profile missing")
			}
			if err := window.Screenshot(filepath.Join(dir, "science-grid-profile-"+style.theme+"-"+style.language+".png")); err != nil {
				t.Fatal(err)
			}
		})
	}
}
