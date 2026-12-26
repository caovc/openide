package workbench

import (
	"testing"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// One edit adds a letter to a common label prefix and deletes it again.
// Both queries examine every name and label in the 4096-column dictionary.
func BenchmarkScienceGridRecordTyping(b *testing.B) {
	for _, mode := range []string{"match", "ui"} {
		b.Run(mode, func(b *testing.B) {
			f := wideRecordFixture()
			g := &f.tab.grid
			g.catalog.columns[gridCatalogLimit-1].Label = "SCORE"
			g.showDetail()
			check := func(query string) {
				index := &g.detail.index
				if index.query != query || len(index.matches) != gridCatalogLimit || len(f.sent) != 0 {
					b.Fatalf("query %q, got %q with %d fields and %d extra reads", query, index.query, len(index.matches), len(f.sent))
				}
			}
			edit := func() {
				g.matchRecordColumns("sco")
				check("sco")
				g.matchRecordColumns("sc")
				check("sc")
			}
			if mode == "ui" {
				d, err := app.NewDriver(ui.Configure(f.page, app.Config{Width: 1120, Height: 660}), nil)
				if err != nil {
					b.Fatal(err)
				}
				b.Cleanup(d.Close)
				must := func(err error) {
					if err != nil {
						b.Fatal(err)
					}
				}
				must(d.Pump())
				for _, hit := range d.Snapshot().Hits {
					if !hit.IsLabel && hit.Label == i18n.Shared(g.language, "desktop.science.grid.record.search") {
						at := center(hit.Bounds)
						must(d.Click(at.X, at.Y))
						break
					}
				}
				must(d.Type("sc"))
				edit = func() {
					must(d.Type("o"))
					must(d.Pump())
					check("sco")
					must(d.Key(gfx.KeyBackspace, 0))
					must(d.Pump())
					check("sc")
				}
			}
			edit()
			b.ReportAllocs()
			for b.Loop() {
				edit()
			}
		})
	}
}
