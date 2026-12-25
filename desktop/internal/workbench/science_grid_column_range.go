package workbench

import (
	"errors"
	"math"
	"strconv"
	"sync/atomic"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/ui"
)

// errGridColumnRange is the logged failure when the session does not return
// the column's endpoints. The loaded page is left as it was.
var errGridColumnRange = errors.New("grid column range was not returned")

// gridColumnRange is one columnRange answer for the open column. It is the
// whole column. A truncated answer, and an answer without finite endpoints,
// has nothing to paint. A later paint does not ask again or copy the page.
type gridColumnRange struct {
	token        uint64
	answered     bool
	known        bool
	truncated    bool
	failed       bool
	hasEndpoints bool
	rows, valid  int
	minimum      float64
	maximum      float64
}

// The interpreter never sees the token.
var scienceColumnRangeToken atomic.Uint64

func finiteColumnEndpoint(value *float64) (float64, bool) {
	if value == nil || math.IsNaN(*value) || math.IsInf(*value, 0) {
		return 0, false
	}
	return *value, true
}

func (a *App) columnRangeReady(g *scienceGrid) bool {
	return g != nil && g.overview.profile != nil && a.gridProfileCanRead() && a.project.science.active() == &integrations.R
}

// columnRangeRequest is the one columnRange for this open column. The page
// limit, offset, sort, query and filters stay out of it: each of those would
// describe a smaller set than the column. A page that already holds every
// filtered row is still not that column.
func (g *scienceGrid) columnRangeRequest() (datasession.Request, bool) {
	page, p := g.page, g.overview.profile
	if page == nil || p == nil || g.stale || page.Stale || p.absolute < 1 {
		return datasession.Request{}, false
	}
	if p.columnRange.token != 0 || p.columnRange.answered {
		return datasession.Request{}, false
	}
	return g.newColumnRangeRequest(&p.columnRange, p.absolute), true
}

func (g *scienceGrid) newColumnRangeRequest(r *gridColumnRange, absolute int) datasession.Request {
	r.token = scienceColumnRangeToken.Add(1)
	return datasession.Request{
		Op: "columnRange", Name: g.page.Name, PreviewID: g.page.PreviewID,
		RangeColumn: absolute, RangeToken: r.token,
		Environment: g.request.Environment, ObjectPath: append([]int(nil), g.request.ObjectPath...), ObjectMembers: append([]string(nil), g.request.ObjectMembers...),
		StableOnly: true, Silent: true,
	}
}

func (a *App) offerColumnRange(g *scienceGrid, busy bool, send func(datasession.Request)) {
	if send == nil || busy || !a.columnRangeReady(g) {
		return
	}
	if req, ok := g.columnRangeRequest(); ok {
		send(req)
	}
}

func (r *gridColumnRange) accept(req datasession.Request, reply datasession.Response) bool {
	if r == nil || req.Op != "columnRange" || req.RangeToken == 0 || req.RangeToken != r.token {
		return false
	}
	*r = gridColumnRange{answered: true}
	if reply.Interrupted {
		return true
	}
	got := reply.ColumnRange
	if !reply.OK || reply.Error != "" || got == nil || got.Column != req.RangeColumn {
		r.failed = true
		return true
	}
	r.rows = got.Rows
	r.known = true
	// The session stopped. Endpoints in the same payload are not the column.
	if got.Truncated {
		r.truncated = true
		return true
	}
	minimum, minOK := finiteColumnEndpoint(got.Minimum)
	maximum, maxOK := finiteColumnEndpoint(got.Maximum)
	if !minOK || !maxOK || minimum > maximum {
		return true
	}
	if got.Numeric && got.Valid != nil && *got.Valid > 0 && *got.Valid <= r.rows {
		r.valid = *got.Valid
	}
	r.minimum, r.maximum = minimum, maximum
	r.hasEndpoints = true
	return true
}

func (a *App) receiveScienceColumnRange(p *project, tab *scienceTableTab, req datasession.Request, reply datasession.Response) {
	if p == nil || p != a.project || tab == nil || p.science.tables.open[tab.member] != tab {
		return
	}
	g := &tab.grid
	profile := g.overview.profile
	if g.page == nil || g.page != tab.page || g.stale || g.page.Stale || g.page.Name != req.Name || g.page.PreviewID != req.PreviewID {
		return
	}
	if req.RangeToken != 0 && req.RangeToken == g.scaleRead.token {
		a.acceptScaleRead(g, req, reply)
		return
	}
	if profile == nil || profile.absolute != req.RangeColumn || !profile.columnRange.accept(req, reply) {
		return
	}
	if profile.columnRange.failed {
		a.operationFailed("grid_column_range", errGridColumnRange)
	}
}

// A scale requires an explicit opt-in, even after a successful source read.
func (a *App) gridColumnRange(c ui.C, g *scienceGrid, busy bool, send func(datasession.Request)) {
	if !a.columnRangeReady(g) {
		return
	}
	lang := g.language
	label := i18n.Shared(lang, "desktop.science.grid.columnRange.open")
	hint := i18n.Shared(lang, "desktop.science.grid.columnRange.hint")
	asked := g.overview.profile.columnRange.token != 0 || g.overview.profile.columnRange.answered
	ui.Column(c.Part("column-range")).FillWidth().Gap(4).Shrink(0).Children(func() {
		if ui.Button(c.Part("ask"), label).Small().Tooltip(hint).Disabled(busy || asked).Clicked() {
			if source := g.profileScaleRange(); source.hasEndpoints {
				g.overview.profile.columnRange = source
			} else {
				a.offerColumnRange(g, busy, send)
			}
		}
		a.gridColumnRangeNote(c, g)
		a.gridScaleButton(c, g)
	})
}

func (a *App) gridColumnRangeNote(c ui.C, g *scienceGrid) {
	r, lang := g.overview.profile.columnRange, g.language
	if !r.answered {
		return
	}
	var text string
	switch {
	case r.failed:
		text = i18n.Shared(lang, "desktop.science.grid.columnRange.failed")
	case r.truncated:
		text = i18n.SharedFormat(lang, "desktop.science.grid.columnRange.truncated", map[string]string{
			"rows": strconv.Itoa(r.rows),
		})
	case r.hasEndpoints:
		text = i18n.SharedFormat(lang, "desktop.science.grid.columnRange.span", map[string]string{
			"minimum": profileNumberText(r.minimum),
			"maximum": profileNumberText(r.maximum),
		})
	case r.known:
		text = i18n.Shared(lang, "desktop.science.grid.columnRange.none")
	default:
		return
	}
	ui.Paragraph(c, text, 0).FillWidth().Shrink(0).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle)
}
