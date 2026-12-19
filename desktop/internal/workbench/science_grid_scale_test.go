package workbench

import (
	"math"
	"slices"
	"strconv"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
)

const gridScaleReply = `{"ok":true,"columnRange":{"column":2,"rows":20,"numeric":true,"valid":17,"missing":1,"excluded":2,"minimum":-4,"maximum":100}}`

func gridScaleHeader(t *testing.T, d *app.Driver, g *scienceGrid) {
	t.Helper()
	point := center(g.headings[2].rect)
	if err := d.ClickButton(point.X, point.Y, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	analysisPaint(t, d)
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.analysis.scaleOn"))
}

func TestScienceGridScaleHeader(t *testing.T) {
	f := scoreAnalysisGrid(i18n.English, false)
	g := &f.tab.grid
	d := f.driver(t)
	before := gridQuerySnapshot(g.request)
	gridScaleHeader(t, d, g)
	if len(f.sent) != 1 || f.sent[0].Op != "columnRange" || f.sent[0].RangeColumn != 2 || f.sent[0].RangeToken == 0 || f.sent[0].Offset != 0 || f.sent[0].Limit != 0 ||
		len(f.sent[0].Filters) > 0 || f.sent[0].SortColumn != 0 || f.sent[0].Query != "" || g.scale != nil {
		t.Fatalf("expected exactly one unfiltered read: %+v", f.sent)
	}
	f.reply(t, d, gridScaleReply)
	if g.scale == nil || g.scaleColumn() != 2 || g.scale.valid != 17 || g.scale.rows != 20 || !slices.Equal(g.scale.levels, []float32{1, 9.0 / 104, 7.0 / 104}) ||
		!sameGridQuery(g.request, before) || g.Cell(0, 2) != "100" || len(f.sent) != 1 {
		t.Fatalf("wrong scale or changed page: %+v", g.scale)
	}
	if _, ok := f.app.gridScaleCell(g, 0, 2); !ok {
		t.Fatal("maximum was unshaded")
	}
	g.startCells(0, 2, false)
	if _, ok := f.app.gridScaleCell(g, 0, 2); ok {
		t.Fatal("scale covered the selection")
	}
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.analysis.scaleOff"))
	if g.scale != nil || !g.selected.Has(0) || len(f.sent) != 1 {
		t.Fatal("reset changed the selection or queried the source")
	}
	gridScaleHeader(t, d, g)
	f.reply(t, d, `{"ok":true,"columnRange":{"column":2,"rows":100001,"truncated":true,"valid":20,"minimum":1,"maximum":9}}`)
	notice := i18n.SharedFormat(g.language, "desktop.science.grid.columnRange.truncated", map[string]string{"rows": "100001"})
	if g.scale != nil || g.scaleRead.token != 0 || len(f.sent) != 2 || f.app.notice != notice {
		t.Fatalf("incomplete source endpoints installed a scale or omitted the warning: %q", f.app.notice)
	}
}

func TestScienceGridScaleScopeAndReuse(t *testing.T) {
	f := scoreAnalysisGrid(i18n.English, false)
	g := &f.tab.grid
	d := f.driver(t)
	f.inspectColumn(t, d, "score")
	f.reply(t, d, analysisScoreReply)
	analysisClick(t, d, gridProfileScopeLabel(g.language, gridProfileScopeMatches))
	if r := g.profileScaleRange(); r.hasEndpoints {
		t.Fatal("a filtered summary became the source scale")
	}
	analysisClick(t, d, gridProfileScopeLabel(g.language, gridProfileScopeSource))
	f.reply(t, d, `{"ok":true,"columnProfile":{"column":2,"rows":20,"mode":"numbers","valid":17,"missing":1,"excluded":2,"mean":8,"minimum":-4,"maximum":100}}`)
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.analysis.scaleOn"))
	if len(f.sent) != 2 || g.scale == nil || g.scale.minimum != -4 || g.scale.maximum != 100 {
		t.Fatal("source summary was fetched twice or ignored")
	}
	next, req := scoreTable([]int{0}, 1, 20, []datasession.Filter{{Column: 2, Op: "eq", Value: "1"}})
	g.accept(next, req, i18n.English)
	if g.scale == nil || !slices.Equal(g.scale.levels, []float32{5.0 / 104}) || g.scale.rows != 20 || g.scale.minimum != -4 {
		t.Fatal("filter rescaled the visible cell")
	}
	other := *next
	other.ColumnOffset, other.Columns = 0, next.Columns[:1]
	g.accept(&other, req, i18n.English)
	if g.scaleColumn() != 0 || g.scale == nil || g.scale.levels != nil {
		t.Fatal("an absent column illuminated an unrelated field")
	}
	g.accept(next, req, i18n.English)
	if g.scaleColumn() != 2 || g.scale.minimum != -4 {
		t.Fatal("returning to the column lost its source scale")
	}
	changed := *next
	changed.Columns = slices.Clone(next.Columns)
	changed.Columns[1].Name = "renamed"
	g.accept(&changed, req, i18n.English)
	if g.scale != nil {
		t.Fatal("a different field inherited the same color scale")
	}
}

func TestScienceGridScaleExtremes(t *testing.T) {
	s := gridColorScale{minimum: -math.MaxFloat64, maximum: math.MaxFloat64}
	for _, tc := range []struct {
		value float64
		want  float32
	}{{-math.MaxFloat64, 0}, {0, .5}, {math.MaxFloat64, 1}, {math.NaN(), -1}, {math.Inf(1), -1}, {math.Inf(-1), -1}} {
		raw := strconv.FormatFloat(tc.value, 'g', -1, 64)
		if got := s.level(&raw); got != tc.want {
			t.Errorf("level(%q) = %v, want %v", raw, got, tc.want)
		}
	}
	s.minimum, s.maximum = 3, 3
	constant := "3"
	if s.level(nil) != -1 || s.level(&constant) != 0.5 {
		t.Fatal("missing or constant value used a variable scale")
	}
}

func TestScienceGridScaleScroll(t *testing.T) {
	tab := newGridScrollTab(0)
	g := &tab.grid
	r := gridColumnRange{hasEndpoints: true, minimum: 1, maximum: float64(g.page.Total), rows: g.page.Total, valid: g.page.Total}
	if !g.enableScale(g.page.ColumnOffset+1, r) {
		t.Fatal("failed to arm test scale")
	}
	g.state.Scroll.Offset = float32(g.Len()-5) * g.rowHeight()
	req := requireGridScroll(t, g, 30)
	tab.receiveScrollRows(req, datasession.Response{OK: true, Table: gridScrollRows(req.Offset, req.Limit)})
	if g.scale == nil || len(g.scale.levels) != g.Len() || g.scale.maximum != r.maximum || g.scale.levels[g.Len()-1] != g.scale.level(g.raw(g.Len()-1, 1)) {
		t.Fatal("merged page used the stale intensities or moved the endpoints")
	}
	next := *g.page
	req = g.request
	req.Refresh = true
	g.accept(&next, req, i18n.English)
	if g.scale != nil {
		t.Fatal("refresh retained old source endpoints")
	}
}
