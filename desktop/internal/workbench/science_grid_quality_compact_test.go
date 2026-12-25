package workbench

import (
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func gridQualityLongPage() *datasession.Table {
	columns := []datasession.Column{
		{Name: "x", Type: "character"},
		{Name: strings.Repeat("测量值🌱", 60), Type: "character"},
		{Name: "empty", Type: "character"},
		{Name: "space", Type: "character"},
		{Name: "line", Type: "character"},
		{Name: "nested", Type: "list", Nested: true},
		{Name: "absent", Type: "numeric"},
	}
	rows := make([][]*string, 1500)
	repeated := strings.Repeat("高风险地区", 50)
	empty, space, line := "", " ", "first\n\t"
	for i := range rows {
		rows[i] = []*string{nil, nil, &empty, &space, &line, nil}
	}
	rows[0][1] = &repeated
	page := gridQualityPage(columns, rows)
	page.ColumnOffset, page.TotalColumns = 4030, 4037
	return page
}

func TestScienceGridQualityDescriptions(t *testing.T) {
	for _, lang := range []i18n.Language{i18n.English, i18n.Chinese} {
		g := gridQualityGrid(gridQualityLongPage())
		g.language = lang
		q := gridQualityOf(g)
		for i, want := range []string{"", "", "\"\"", "·", "first↵⇥", "", ""} {
			item := q.columns[i]
			if item.index != i || !strings.Contains(item.label, item.ordinal) || !strings.Contains(item.label, item.status) || item.status == "" || !utf8.ValidString(item.label) || len(item.label) > 800 {
				t.Fatalf("column %d has an incomplete or unbounded label %q", i, item.label)
			}
			if want != "" && (item.constantValue != want || !strings.Contains(item.label, want)) {
				t.Fatalf("constant %q missing in %q", want, item.label)
			}
		}
		if !strings.Contains(q.columns[1].label, "1499/1500 (99.9%)") || !strings.HasSuffix(q.columns[1].constantValue, "…") {
			t.Fatal("the loaded denominator or long constant was lost")
		}
		if q.columns[5].status != i18n.Shared(lang, "desktop.science.grid.profile.nested") || q.columns[6].status != i18n.Shared(lang, "desktop.science.grid.quality.unavailable") {
			t.Fatal("nested and unreturned values require different explanations")
		}
	}
}

func TestScienceGridQualityCompact(t *testing.T) {
	for _, width := range []int{160, 230, 320, 960} {
		t.Run(strconv.Itoa(width), func(t *testing.T) {
			lang := i18n.English
			if width == 320 {
				lang = i18n.Chinese
			}
			f := newAnalysisGrid(gridQualityLongPage(), datasession.Request{ColumnOffset: 4030}, lang, width == 320)
			g := &f.tab.grid
			d, err := app.NewDriver(ui.Configure(f.page, app.Config{Width: width, Height: 500}), nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(d.Close)
			analysisPaint(t, d)
			analysisClick(t, d, i18n.Shared(lang, "desktop.science.grid.overview"))
			analysisClick(t, d, i18n.Shared(lang, "desktop.science.grid.quality.open"))
			q := g.overview.quality
			if q == nil || len(q.columns) != 7 {
				t.Fatal("quality list did not open")
			}
			hint := i18n.Shared(lang, "desktop.science.grid.quality.selectAllHint")
			hasHelp := false
			for _, hit := range d.Snapshot().Hits {
				if hit.Label == i18n.Shared(lang, "native.moreInformation") && strings.Contains(hit.Hint, hint) {
					hasHelp = true
				}
			}
			if !hasHelp || gridScrollHit(t, d, i18n.Shared(lang, qualitySelectAll)).Hint == hint {
				t.Fatal("bulk selection help must be on the info button, away from the opening pointer")
			}
			checkText := func(key string) {
				t.Helper()
				text := i18n.Shared(lang, key)
				visible := false
				for _, item := range d.Snapshot().Texts {
					if item.Value == q.columns[0].label {
						t.Fatal("an automatic tooltip covered another row")
					}
					if item.Value == text {
						b := item.Bounds
						if b.X < 0 || b.Right() > float32(width) || item.HasClip && (b.X < item.ClipOf.X-1 || b.Right() > item.ClipOf.Right()+1) {
							t.Fatalf("clipped caption %q: %v in %v", text, b, item.ClipOf)
						}
						visible = true
					}
				}
				if !visible {
					t.Fatalf("no complete caption %q", text)
				}
			}
			if width == 160 {
				checkText("desktop.science.grid.quality.shortTitle")
			}
			if width < 250 {
				checkText("desktop.science.grid.quality.hideShort")
				analysisClick(t, d, i18n.Shared(lang, "desktop.science.grid.quality.hideConstants"))
				checkText("desktop.science.grid.quality.showShort")
				analysisClick(t, d, i18n.Shared(lang, "desktop.science.grid.quality.showConstants"))
				if len(g.suppressedConstants) != 0 || g.overview.quality != q {
					t.Fatal("constant actions lost the active quality page")
				}
			}
			for i := range 2 {
				item := q.columns[i]
				rect := gridScrollHit(t, d, item.share).Bounds
				row := gridScrollHit(t, d, item.label).Bounds
				if rect.Width < 55 || rect.Height < 16 || rect.X < 0 || rect.Right() > float32(width) || rect.Y+rect.Height > 500 || rect.Y < row.Y || rect.Y+rect.Height > row.Y+row.Height {
					t.Fatalf("missing count %s clipped: row %v, count %v", item.share, row, rect)
				}
			}
			if width == 230 {
				r := gridScrollHit(t, d, q.columns[0].label).Bounds
				if err := d.Click(r.X+15, r.Y+9); err != nil {
					t.Fatal(err)
				}
				analysisPaint(t, d)
				for _, key := range []gfx.Key{gfx.KeyDown, gfx.KeyEnter} {
					if err := d.Key(key, 0); err != nil {
						t.Fatal(err)
					}
					analysisPaint(t, d)
				}
			} else {
				analysisClick(t, d, "1499/1500")
			}
			if g.overview.open || g.overview.quality != nil || g.currentRow() != 1 || g.active != 2 || len(f.sent) != 0 {
				t.Fatalf("wrong jump %d/%d, open %v; sent %d", g.currentRow(), g.active, g.overview.open, len(f.sent))
			}
		})
	}
}
