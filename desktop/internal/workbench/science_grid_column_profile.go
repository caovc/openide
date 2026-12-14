package workbench

import (
	"strconv"
	"sync/atomic"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/ui"
)

// gridMatchedProfile is one columnProfile answer. It describes every matching
// row. The loaded page keeps its own summary. A truncated answer has no mean,
// and a later paint does not ask for another slice or copy the page mean.
type gridMatchedProfile struct {
	token                uint64
	answered             bool
	truncated, nested    bool
	failed               bool
	rows, valid, missing int
	hasCounts            bool
	mean                 float64
	hasMean              bool
}

// Column-profile replies stay on the desktop. The interpreter never sees the token.
var scienceColumnProfileToken atomic.Uint64

func columnProfileMeanText(mean float64) string {
	return strconv.FormatFloat(mean, 'g', 6, 64)
}

// columnProfileRequest is the one columnProfile for this open summary.
// The page limit and offset are not copied: those would describe the loaded
// window, and the session counts every matching row instead.
func (g *scienceGrid) columnProfileRequest() (datasession.Request, bool) {
	page, p := g.page, g.overview.profile
	if page == nil || p == nil || g.stale || page.Stale || p.nested || p.absolute < 1 {
		return datasession.Request{}, false
	}
	if p.matched.token != 0 || p.matched.answered {
		return datasession.Request{}, false
	}
	if page.Offset == 0 && page.Total >= 0 && len(page.Rows) == page.Total {
		return datasession.Request{}, false
	}
	p.matched.token = scienceColumnProfileToken.Add(1)
	return datasession.Request{
		Op: "columnProfile", Name: page.Name, PreviewID: page.PreviewID,
		ProfileColumn: p.absolute, ColumnToken: p.matched.token,
		Environment: g.request.Environment, ObjectPath: append([]int(nil), g.request.ObjectPath...),
		Query: g.request.Query, Filters: cloneQueryFilters(g.request.Filters),
		StableOnly: true, Silent: true,
	}, true
}

func (a *App) offerColumnProfile(g *scienceGrid, busy bool, send func(datasession.Request)) {
	if send == nil || busy || g == nil || !a.gridProfileCanRead() || a.project.science.active() != &integrations.R {
		return
	}
	if req, ok := g.columnProfileRequest(); ok {
		send(req)
	}
}

func (p *gridProfileView) acceptColumnProfile(req datasession.Request, reply datasession.Response) bool {
	if p == nil || req.Op != "columnProfile" || req.ColumnToken == 0 || req.ColumnToken != p.matched.token {
		return false
	}
	p.matched.token = 0
	p.matched.answered = true
	p.matched.truncated = false
	p.matched.nested = false
	p.matched.failed = false
	p.matched.hasCounts = false
	p.matched.hasMean = false
	p.matched.rows, p.matched.valid, p.matched.missing = 0, 0, 0
	if reply.Interrupted {
		return true
	}
	got := reply.ColumnProfile
	if !reply.OK || reply.Error != "" || got == nil || got.Column != req.ProfileColumn {
		p.matched.failed = true
		return true
	}
	p.matched.rows = got.Rows
	// The session stopped. A mean in the same payload is not the column.
	if got.Truncated {
		p.matched.truncated = true
		return true
	}
	if got.Nested {
		p.matched.nested = true
		return true
	}
	if got.Valid != nil && got.Missing != nil {
		p.matched.valid = *got.Valid
		p.matched.missing = *got.Missing
		p.matched.hasCounts = true
	}
	if got.Mean != nil {
		p.matched.mean = *got.Mean
		p.matched.hasMean = true
	}
	return true
}

func (a *App) receiveScienceColumnProfile(p *project, tab *scienceTableTab, req datasession.Request, reply datasession.Response) {
	if p == nil || p != a.project || tab == nil || p.science.tables.open[tab.member] != tab {
		return
	}
	g := &tab.grid
	profile := g.overview.profile
	if profile == nil || g.page == nil || g.stale || g.page.Stale || g.page.Name != req.Name || g.page.PreviewID != req.PreviewID {
		return
	}
	if !profile.acceptColumnProfile(req, reply) {
		return
	}
	if profile.matched.failed {
		a.operationFailed("grid_column_profile", errGridProfileRead)
	}
}

func (a *App) gridColumnProfileSummary(c ui.C, g *scienceGrid) {
	p := g.overview.profile
	if p == nil {
		return
	}
	m, lang := p.matched, g.language
	// A request still in flight keeps the page summary. Drawing a waiting line
	// here would reflow that summary before the session has answered.
	if !m.answered || (!m.failed && !m.truncated && !m.nested && !m.hasCounts) {
		return
	}
	note := func(text string) {
		ui.Paragraph(c, text, 0).FillWidth().Shrink(0).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle)
	}
	ui.Column(c.Part("column-profile")).FillWidth().Gap(4).Children(func() {
		switch {
		case m.failed:
			note(i18n.Shared(lang, "desktop.science.grid.profileScope.failed"))
		case m.truncated:
			note(i18n.SharedFormat(lang, "desktop.science.grid.columnProfile.truncated", map[string]string{
				"rows": strconv.Itoa(m.rows),
			}))
		case m.nested:
			note(i18n.Shared(lang, "desktop.science.grid.profile.nested"))
		case m.hasCounts:
			note(i18n.SharedFormat(lang, "desktop.science.grid.columnProfile.matches", map[string]string{
				"rows": strconv.Itoa(m.rows), "valid": strconv.Itoa(m.valid), "missing": strconv.Itoa(m.missing),
			}))
			if m.hasMean {
				note(i18n.SharedFormat(lang, "desktop.science.grid.columnProfile.mean", map[string]string{
					"mean": columnProfileMeanText(m.mean),
				}))
			}
		}
	})
	ui.Divider(c)
}
