package workbench

import (
	"testing"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestScienceGridCatalogLimit(t *testing.T) {
	for _, tc := range []struct {
		name  string
		lang  i18n.Language
		sas   bool
		width int
	}{
		{"R", i18n.English, false, 920},
		{"SAS", i18n.Chinese, true, 260},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := recordReadFixture(tc.lang, tc.sas, tc.sas)
			g := &f.tab.grid
			g.catalog.columns = nil
			g.page.TotalColumns = 65008
			d, err := app.NewDriver(ui.Configure(f.page, app.Config{Width: tc.width, Height: 615}), nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(d.Close)
			analysisPaint(t, d)
			checkLimit := func() {
				t.Helper()
				label := i18n.Shared(tc.lang, "desktop.science.grid.catalog.limit")
				hit := gridScrollHit(t, d, label)
				if hit.Role != gfx.RoleStatus || hit.Hint != label || hit.Bounds.Width <= 0 || len(f.sent) != 0 {
					t.Fatal("wide catalog scope was inaccessible or fetched a partial dictionary")
				}
			}
			checkLimit()
			enterRecordSearch(t, d, g, "#65008")
			recordSearchKey(t, d, gfx.KeyEnter)
			if len(g.detail.index.matches) != 0 || g.detail.read != nil {
				t.Fatal("invented an off-window record")
			}
			enterRecordSearch(t, d, g, "#3")
			recordSearchKey(t, d, gfx.KeyEnter)
			if g.active != 3 || g.currentRow() != 7 || g.detail.outside {
				t.Fatal("lost a loaded match")
			}
			analysisClick(t, d, i18n.Shared(tc.lang, "desktop.scienceGrid.close"))
			analysisClick(t, d, i18n.Shared(tc.lang, "desktop.science.grid.overview"))
			checkLimit()
		})
	}
}
