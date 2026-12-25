package workbench

import (
	"slices"
	"strconv"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestScienceGridProfileBrowse(t *testing.T) {
	for _, tc := range []struct {
		width int
		lang  i18n.Language
		sas   bool
	}{{160, i18n.English, false}, {230, i18n.Chinese, true}, {320, i18n.English, true}, {860, i18n.Chinese, false}} {
		t.Run(strconv.Itoa(tc.width), func(t *testing.T) {
			f := gridProfileRangeFixture(tc.lang, tc.sas, tc.width == 230)
			g := &f.tab.grid
			d, err := app.NewDriver(ui.Configure(f.page, app.Config{Width: tc.width, Height: 590}), nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(d.Close)
			analysisPaint(t, d)
			f.inspectColumn(t, d, "#32")
			next := i18n.Shared(g.language, "desktop.science.grid.profile.next")
			previous := i18n.Shared(g.language, "desktop.science.grid.profile.previous")
			for _, label := range []string{previous, next} {
				h := gridScrollHit(t, d, label)
				if h.Disabled || h.Bounds.Width < 18 || h.Bounds.X < 0 || h.Bounds.Right() > float32(tc.width) {
					t.Fatalf("clipped %q at %v", label, h.Bounds)
				}
			}
			analysisClick(t, d, previous)
			if p := g.overview.profile; p == nil || p.absolute != 31 || p.valid != 11 || p.span != nil || !gridScrollHit(t, d, previous).Disabled {
				t.Fatal("expected the first loaded field, not the first source field")
			}
			analysisClick(t, d, next)
			if p := g.overview.profile; p == nil || p.absolute != 32 || p.valid != 7 || p.span == nil || p.span.interval != "[0, 10)" {
				t.Fatal("lost the hidden score field")
			}
			if tc.width == 860 {
				h := gridScrollHit(t, d, next)
				if h.ID != d.Snapshot().Focused {
					t.Fatal("the next button no longer owns focus")
				}
				if err := d.Key(gfx.KeyEnter, 0); err != nil {
					t.Fatal(err)
				}
				analysisPaint(t, d)
			} else {
				analysisClick(t, d, next)
			}
			if p := g.overview.profile; p == nil || p.absolute != 33 || p.valid != 11 || p.minimum != 1 || p.maximum != 11 || !gridScrollHit(t, d, next).Disabled {
				t.Fatal("wrong last loaded field")
			}
			if len(f.sent) != 0 || g.columnShown(2) || g.active != 1 || !slices.Equal(g.selectedFields().rows, []int{6}) || g.overview.search.Text() != "#32" {
				t.Fatal("browsing changed the selection, catalog search, or visible columns")
			}
		})
	}
}

func TestScienceGridProfileBrowseCategory(t *testing.T) {
	f := newAnalysisGrid(gridFindData(8), datasession.Request{}, i18n.English, false)
	g := &f.tab.grid
	d := f.driver(t)
	f.inspectColumn(t, d, "city")
	next := i18n.Shared(g.language, "desktop.science.grid.profile.next")
	analysisClick(t, d, next)
	if p := g.overview.profile; p == nil || p.absolute != 3 || p.bars.Selected() != 0 || p.preview >= 0 ||
		d.Snapshot().Focused != gridScrollHit(t, d, next).ID {
		t.Fatal("first category not selected independently of arrow focus")
	}
	analysisClick(t, d, gridProfileSelectLabel(g.language, 4))
	if !slices.Equal(g.selectedFields().rows, []int{0, 1, 4, 5}) || g.active != 3 || len(f.sent) != 0 {
		t.Fatal("wrong category selected after browsing")
	}
}

func TestScienceGridProfileBrowsePending(t *testing.T) {
	f := scoreAnalysisGrid(i18n.English, false)
	g := &f.tab.grid
	d := f.driver(t)
	profileHeaderMenu(t, d, g, 2)
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.analysis.summary"))
	previous := i18n.Shared(g.language, "desktop.science.grid.profile.previous")
	if len(f.sent) != 1 || !gridScrollHit(t, d, previous).Disabled {
		t.Fatal("navigation available during a profile read")
	}
	old := f.sent[0]
	f.reply(t, d, analysisScoreReply)
	analysisClick(t, d, previous)
	if len(f.sent) != 2 || f.sent[1].ProfileColumn != 1 || f.sent[1].ColumnToken == old.ColumnToken || g.overview.search.Text() != "#1" {
		t.Fatal("wrong adjacent field or request identity")
	}
	f.app.receiveScienceFor(f.app.project, old, datasession.Response{Interrupted: true}, nil, f.tab)
	analysisPaint(t, d)
	p := g.overview.profile
	if p == nil || p.absolute != 1 || p.rows != 3 || p.matched.token != f.sent[1].ColumnToken || len(f.sent) != 2 {
		t.Fatal("old response affected the new column")
	}
}
