package workbench

import (
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/uistyle"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func gridQualityPtr(s string) *string { return &s }

func gridQualityPage(columns []datasession.Column, rows [][]*string) *datasession.Table {
	return &datasession.Table{
		Name: "jb", Columns: columns, Rows: rows,
		Total: len(rows), TotalColumns: len(columns),
	}
}

func gridQualityGrid(page *datasession.Table) *scienceGrid {
	g := &scienceGrid{}
	g.accept(page, datasession.Request{}, i18n.English)
	return g
}

func countedQuality(col datasession.Column, cells []*string) gridQualityColumn {
	rows := make([][]*string, len(cells))
	for i, cell := range cells {
		rows[i] = []*string{cell}
	}
	q := gridQualityOf(gridQualityGrid(gridQualityPage([]datasession.Column{col}, rows)))
	return q.columns[0]
}

func TestScienceGridQuality(t *testing.T) {
	t.Run("order", func(t *testing.T) {
		notes := []*string{nil, gridQualityPtr("NA"), gridQualityPtr(""), gridQualityPtr(" "), gridQualityPtr("上海"), gridQualityPtr("上海"), gridQualityPtr("a\nb"), gridQualityPtr("a\nc")}
		rows := make([][]*string, 8)
		names := make([]string, 8)
		for i := range rows {
			id, group, score := gridQualityPtr(string(rune('1'+i))), "A", gridQualityPtr(string(rune('1'+i)))
			if i == 7 {
				id = gridQualityPtr("8")
				score = gridQualityPtr("100")
			}
			if i%2 == 1 {
				group = "B"
			}
			rows[i] = []*string{id, gridQualityPtr(group), score, notes[i], gridQualityPtr("3"), nil}
			names[i] = "case-0" + string(rune('1'+i))
		}
		page := gridQualityPage([]datasession.Column{
			{Name: "id", Type: "integer"},
			{Name: "group", Type: "factor", Storage: "integer"},
			{Name: "score", Type: "numeric", Label: "评分"},
			{Name: "note", Type: "character"},
			{Name: "fixed", Type: "integer"},
			{Name: "blank", Type: "numeric"},
		}, rows)
		page.RowNames = names
		page.TotalColumns = 6
		g := gridQualityGrid(page)
		q := gridQualityOf(g)
		want := []struct{ name, share string }{
			{"blank", "8/8"}, {"note", "1/8"}, {"id", "0/8"}, {"group", "0/8"}, {"score", "0/8"}, {"fixed", "0/8"},
		}
		if q.rows != 8 || len(q.columns) != len(want) {
			t.Fatalf("quality = %+v", q.columns)
		}
		for i, item := range want {
			col := q.columns[i]
			if col.name != item.name || col.share != item.share || !col.defined {
				t.Fatalf("column %d = %s %s, want %s %s", i, col.name, col.share, item.name, item.share)
			}
		}
		note := q.columns[1]
		if note.first != 0 || page.RowNames[note.first] != "case-01" {
			t.Fatalf("note count does not start at case-01: %+v", note)
		}
	})

	t.Run("no denominator", func(t *testing.T) {
		page := gridQualityPage([]datasession.Column{{Name: "note", Type: "character"}, {Name: "blank", Type: "numeric"}}, nil)
		page.Total = 0
		q := gridQualityOf(gridQualityGrid(page))
		if q.rows != 0 {
			t.Fatalf("rows = %d", q.rows)
		}
		for _, col := range q.columns {
			if col.defined || col.share != "" || col.missing != 0 || strings.Contains(col.label, "0/") || strings.Contains(col.label, "%") {
				t.Fatalf("empty page invented a denominator: %+v", col)
			}
		}
		page.Total = 8
		q = gridQualityOf(gridQualityGrid(page))
		for _, col := range q.columns {
			if col.share != "" {
				t.Fatalf("unread total became a denominator: %+v", col)
			}
		}
	})

	t.Run("loaded window", func(t *testing.T) {
		value, missing := gridQualityPtr("1"), (*string)(nil)
		page := gridQualityPage([]datasession.Column{{Name: "id", Type: "integer"}, {Name: "note", Type: "character"}}, [][]*string{{value, missing}, {value, value}, {value, value}, {value, value}})
		page.ColumnOffset, page.Total, page.TotalColumns = 30, 120, 65
		g := gridQualityGrid(page)
		g.catalog.columns = make([]datasession.Column, 65)
		g.overview.showQuality(g)
		q := g.overview.quality
		if q == nil || len(q.columns) != 2 || q.columns[0].name != "note" || q.columns[0].share != "1/4" || q.columns[0].number != 32 || q.columns[1].share != "0/4" {
			t.Fatalf("window rates = %+v", q)
		}
		offset := g.request.ColumnOffset
		if !g.jumpQualityMissing(q.columns[0].index) || g.request.ColumnOffset != offset || g.rowName(g.currentRow()) != "" || g.active != 2 {
			t.Fatalf("jump changed the column window or missed the loaded cell: offset %d active %d", g.request.ColumnOffset, g.active)
		}
	})

	t.Run("semantics", func(t *testing.T) {
		p := gridQualityPtr
		for _, tc := range []struct {
			name    string
			col     datasession.Column
			cells   []*string
			missing int
			share   string
			defined bool
		}{
			{"text NA", datasession.Column{Type: "character"}, []*string{p("NA"), p(""), p(" "), nil}, 1, "1/4", true},
			{"R spaces", datasession.Column{Type: "character"}, []*string{p(" "), p("  "), p("\t"), p("\u00a0")}, 0, "0/4", true},
			{"numeric NaN", datasession.Column{Type: "double"}, []*string{nil, p("NaN"), p("NA"), p("Inf"), p("-Inf"), p(" ")}, 2, "2/6", true},
			{"integer NaN token", datasession.Column{Type: "integer"}, []*string{p("NaN"), nil}, 1, "1/2", true},
			{"SAS blank", datasession.Column{Type: "character", Length: 8}, []*string{p(" "), p(""), p("   "), p("NA"), p(" \t "), p("\u00a0"), nil, p(" A ")}, 4, "4/8", true},
			{"SAS numeric mark", datasession.Column{Type: "numeric", Length: 8}, []*string{p("."), p(".A"), p("NaN"), nil}, 1, "1/4", true},
			// A haven user-missing code arrives as nil. A code that is still text stays present.
			{"haven user missing", datasession.Column{Type: "haven_labelled_spss", Storage: "double"}, []*string{p("1"), p("2"), p("9"), nil, p("NaN")}, 2, "2/5", true},
			{"haven character", datasession.Column{Type: "haven_labelled", Storage: "character"}, []*string{p("NA"), p(" "), p("NaN"), nil}, 1, "1/4", true},
			{"nested", datasession.Column{Type: "list", Nested: true}, []*string{p("NA"), nil}, 0, "", false},
		} {
			t.Run(tc.name, func(t *testing.T) {
				got := countedQuality(tc.col, tc.cells)
				if got.defined != tc.defined || got.missing != tc.missing || got.share != tc.share {
					t.Fatalf("%s: got defined=%v missing=%d share=%q", tc.name, got.defined, got.missing, got.share)
				}
			})
		}
		short := gridQualityPage([]datasession.Column{{Name: "id", Type: "integer"}, {Name: "note", Type: "character"}}, [][]*string{{p("1"), p("a")}, {p("2")}})
		q := gridQualityOf(gridQualityGrid(short))
		if !q.columns[0].defined || q.columns[0].share != "0/2" || q.columns[1].defined || q.columns[1].share != "" {
			t.Fatalf("short row was counted as missing: %+v", q.columns)
		}
	})

	t.Run("jump", func(t *testing.T) {
		page := gridQualityJB()
		g := gridQualityGrid(page)
		before := g.request.ColumnOffset
		filters := len(g.request.Filters)
		g.overview.showQuality(g)
		q := g.overview.quality
		if q == nil || q.columns[0].share != "8/8" || q.columns[1].share != "1/8" {
			t.Fatalf("panel = %+v", q)
		}
		if !g.jumpQualityMissing(q.columns[1].index) || g.overview.open || g.overview.quality != nil {
			t.Fatal("clicking the note count did not leave the panel")
		}
		if g.rowName(g.currentRow()) != "case-01" || g.active != 4 || g.page != page || g.request.ColumnOffset != before || len(g.request.Filters) != filters {
			t.Fatalf("landed on %q column %d", g.rowName(g.currentRow()), g.active)
		}
		g.overview.showQuality(g)
		g.stale = true
		if g.jumpQualityMissing(3) || g.overview.quality.current(g) {
			t.Fatal("a stale page still jumped")
		}
	})

	t.Run("panel", func(t *testing.T) {
		a := &App{systemLanguage: i18n.English}
		a.theme, a.colors = lightLook()
		page := gridQualityJB()
		g := gridQualityGrid(page)
		sent := 0
		view := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
			a.scienceGridPage(c, g, false, func(datasession.Request) {
				sent++
				t.Fatal("the quality panel requested more rows")
			})
		}})
		d, err := app.NewDriver(ui.Configure(view, app.Config{Width: 760, Height: 548}), nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(d.Close)
		if err := d.Pump(); err != nil {
			t.Fatal(err)
		}
		clickLabel := func(label string) {
			t.Helper()
			text := i18n.Shared(i18n.English, label)
			for _, hit := range d.Snapshot().Hits {
				if !hit.IsLabel && hit.Label == text {
					point := center(hit.Bounds)
					if err := d.Click(point.X, point.Y); err != nil {
						t.Fatal(err)
					}
					if err := d.Pump(); err != nil {
						t.Fatal(err)
					}
					return
				}
			}
			t.Fatalf("missing control %q", text)
		}
		clickLabel("desktop.science.grid.overview")
		g.overview.showQuality(g)
		if err := d.Paint(); err != nil {
			t.Fatal(err)
		}
		rendered := func() string {
			var buf strings.Builder
			for _, line := range d.Snapshot().Texts {
				buf.WriteString(line.Value)
				buf.WriteByte('\n')
			}
			return buf.String()
		}
		hitShare := func(share string) gfx.Hit {
			t.Helper()
			for _, hit := range d.Snapshot().Hits {
				if hit.Label == share {
					r := hit.Bounds
					if r.Width <= 0 || r.Height <= 0 || r.X < 0 || r.Y < 0 || r.X+r.Width > 760 || r.Y+r.Height > 548 {
						t.Fatalf("%s outside the window: %+v", share, r)
					}
					return hit
				}
			}
			var labels []string
			for _, hit := range d.Snapshot().Hits {
				if hit.Label != "" {
					labels = append(labels, hit.Label)
				}
			}
			t.Fatalf("panel did not show %s\nopen=%v quality=%v\ntext:\n%s\nhits:\n%s", share, g.overview.open, g.overview.quality != nil, rendered(), strings.Join(labels, "\n"))
			return gfx.Hit{}
		}
		blank, note := hitShare("8/8"), hitShare("1/8")
		if blank.Bounds.Y >= note.Bounds.Y {
			t.Fatalf("missing rates are not sorted highest first: blank %v note %v", blank.Bounds, note.Bounds)
		}
		if text := rendered(); strings.Contains(text, "0/0") || strings.Contains(text, "0%") || !strings.Contains(text, "0/8") {
			t.Fatalf("denominator text = %s", text)
		}
		point := center(note.Bounds)
		if err := d.Click(point.X, point.Y); err != nil {
			t.Fatal(err)
		}
		if err := d.Pump(); err != nil {
			t.Fatal(err)
		}
		if g.overview.open || g.rowName(g.currentRow()) != "case-01" || g.active != 4 || sent != 0 {
			t.Fatalf("clicking 1/8 landed on %q open=%v sent=%d", g.rowName(g.currentRow()), g.overview.open, sent)
		}
	})
}

func gridQualityJB() *datasession.Table {
	notes := []*string{nil, gridQualityPtr("NA"), gridQualityPtr(""), gridQualityPtr(" "), gridQualityPtr("上海"), gridQualityPtr("上海"), gridQualityPtr("a\nb"), gridQualityPtr("a\nc")}
	rows := make([][]*string, 8)
	names := make([]string, 8)
	for i := range rows {
		group := "A"
		if i%2 == 1 {
			group = "B"
		}
		score := "1"
		if i == 7 {
			score = "100"
		} else if i > 0 {
			score = string(rune('1' + i))
		}
		id := string(rune('1' + i))
		if i == 7 {
			id = "8"
		}
		rows[i] = []*string{gridQualityPtr(id), gridQualityPtr(group), gridQualityPtr(score), notes[i], gridQualityPtr("3"), nil}
		if i < 9 {
			names[i] = "case-0" + string(rune('1'+i))
		}
	}
	page := gridQualityPage([]datasession.Column{
		{Name: "id", Type: "integer"},
		{Name: "group", Type: "factor", Storage: "integer"},
		{Name: "score", Type: "numeric", Label: "评分"},
		{Name: "note", Type: "character"},
		{Name: "fixed", Type: "integer"},
		{Name: "blank", Type: "numeric"},
	}, rows)
	page.RowNames = names
	return page
}
