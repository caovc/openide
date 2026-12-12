package workbench

import (
	"strings"
	"testing"

	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
	"github.com/1lck/Lithe-IDEA/desktop/internal/i18n"
	"github.com/1lck/Lithe-IDEA/desktop/internal/uistyle"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestScienceGridProfileFormats(t *testing.T) {
	serial, missingText := "730", "NA"
	for _, tc := range []struct {
		col  datasession.Column
		mode gridProfileMode
	}{
		{datasession.Column{Type: "numeric", Length: 8, Format: "DATE9."}, gridProfileValues},
		{datasession.Column{Type: "numeric", Length: 8, Format: "E8601DT19."}, gridProfileValues},
		{datasession.Column{Type: "hms"}, gridProfileValues},
		{datasession.Column{Type: "Date"}, gridProfileValues},
		{datasession.Column{Type: "POSIXct"}, gridProfileValues},
		{datasession.Column{Type: "logical"}, gridProfileValues},
		{datasession.Column{Type: "complex"}, gridProfileCounts},
		{datasession.Column{Type: "custom"}, gridProfileCounts},
	} {
		g := &scienceGrid{page: &datasession.Table{Columns: []datasession.Column{tc.col}, Rows: [][]*string{{&serial}, {&missingText}, {nil}}}}
		g.overview.showProfile(g, 0)
		p := g.overview.profile
		if p.mode != tc.mode || p.valid != 2 || p.missing != 1 || (len(p.bins) > 0) != (tc.mode == gridProfileValues) {
			t.Fatalf("incorrect summary for %+v: %+v", tc.col, p.gridColumnProfile)
		}
	}
}

func TestScienceGridProfileInteraction(t *testing.T) {
	for _, tc := range []struct {
		style string
		width int
		lang  i18n.Language
	}{
		{"light-en", 760, i18n.English}, {"dark-zh-Hans-narrow", 280, i18n.Chinese},
	} {
		t.Run(tc.style, func(t *testing.T) {
			a := &App{systemLanguage: tc.lang}
			a.theme, a.colors = lightLook()
			if tc.lang == i18n.Chinese {
				a.theme, a.colors = darkLook()
			}
			data := gridProfileFixture()
			data.Rows = data.Rows[:100]
			data.ColumnOffset, data.TotalColumns = 30, 33
			g := &scienceGrid{}
			g.accept(data, datasession.Request{}, tc.lang)
			page := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
				a.scienceGridPage(c, g, false, func(datasession.Request) { t.Fatal("a page summary requested interpreter data") })
			}})
			d, err := app.NewDriver(ui.Configure(page, app.Config{Width: tc.width, Height: 548}), nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(d.Close)
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			action := func(key string) gfx.Hit {
				t.Helper()
				text := i18n.Shared(tc.lang, key)
				for _, hit := range d.Snapshot().Hits {
					if !hit.IsLabel && hit.Label == text {
						r := hit.Bounds
						if r.Width <= 0 || r.Height <= 0 || r.X < 0 || r.X+r.Width > float32(tc.width) || r.Y < 0 || r.Y+r.Height > 548 {
							t.Fatalf("control %q outside the window: %+v", text, r)
						}
						return hit
					}
				}
				t.Fatalf("missing overview control %q", text)
				return gfx.Hit{}
			}
			click := func(key string) {
				t.Helper()
				point := center(action(key).Bounds)
				must(d.Click(point.X, point.Y))
				must(d.Pump())
			}
			rendered := func() string {
				var buf strings.Builder
				for _, line := range d.Snapshot().Texts {
					buf.WriteString(line.Value)
					buf.WriteByte('\n')
				}
				return buf.String()
			}
			const overview = "desktop.science.grid.overview"
			const open = "desktop.science.grid.profile.open"
			const back = "desktop.science.grid.profile.back"
			const selectColumn = "desktop.science.grid.selectColumn"
			must(d.Pump())
			click(overview)
			must(d.Type("net"))
			must(d.Pump())
			if len(g.overview.matches) != 1 || g.overview.matches[0] != 2 || g.overview.profile != nil {
				t.Fatal("schema search should not calculate a profile")
			}
			stats, pick := action(open).Bounds, action(selectColumn).Bounds
			if stats.X != pick.X || stats.Width != pick.Width || stats.Height != pick.Height || stats.Y+stats.Height > pick.Y {
				t.Fatalf("overview actions not aligned: %+v %+v", stats, pick)
			}
			click(open)
			p := g.overview.profile
			if p == nil || p.column != 2 || p.rows != 100 || !strings.Contains(rendered(), profileShare(25, 100)) || !strings.Contains(rendered(), "16.6667") {
				t.Fatalf("missing page statistics: %s", rendered())
			}
			action(back)
			var left, width float32
			hits := 0
			for _, hit := range d.Snapshot().Hits {
				if hit.IsLabel || hit.Role != gfx.RoleOption || !strings.Contains(hit.Label, " / 75 ") {
					continue
				}
				if hits == 0 {
					left, width = hit.Bounds.X, hit.Bounds.Width
				}
				if left < 0 || left+width > float32(tc.width) || hit.Bounds.X != left || hit.Bounds.Width != width {
					t.Fatalf("distribution rows shifted or exceeded the popover: %+v", hit.Bounds)
				}
				hits++
			}
			if hits != gridProfileBars {
				t.Fatalf("expected %d accessible bins, got %d", gridProfileBars, hits)
			}
			must(d.Key(gfx.KeyDown, 0))
			must(d.Pump())
			if g.overview.profile != p || p.bars.Selected() != 1 || !strings.Contains(rendered(), p.bars.Label(1)) {
				t.Fatalf("keyboard selection should expose frequency, range and share on the same profile: %s", rendered())
			}
			click(back)
			if !g.overview.open || g.overview.profile != nil || g.overview.search.Text() != "net" || g.selected.Len() != 0 {
				t.Fatal("back changed the search or table selection")
			}
			must(d.Key(gfx.KeyEnter, 0))
			must(d.Pump())
			if g.overview.open || g.active != 3 || g.selected.Len() != 100 {
				t.Fatal("did not restore column search focus and selection")
			}
			click(overview)
			click(open)
			next := *data
			next.Rows = nil
			next.Total = 0
			g.accept(&next, datasession.Request{}, tc.lang)
			must(d.Paint())
			if g.overview.open || g.overview.profile != nil {
				t.Fatal("a different page retained an old summary")
			}
			click(overview)
			if !action(selectColumn).Disabled || action(open).Disabled {
				t.Fatal("an empty page should permit inspection only")
			}
			click(open)
			if g.overview.profile == nil || g.overview.profile.rows != 0 || strings.Contains(rendered(), "0%") {
				t.Fatal("empty page reported a percentage")
			}
		})
	}
}
