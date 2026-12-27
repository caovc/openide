package workbench

import (
	"os"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
)

const constantMatchReply = `{"ok":true,"columnProfile":{"column":1,"rows":8,"mode":"values","valid":8,"missing":0,"distinct":1,"counts":[{"value":"A","count":8}]}}`

func profileConstantRendered(d *app.Driver, want string) bool {
	var b strings.Builder
	for _, line := range d.Snapshot().Texts {
		b.WriteString(line.Value)
	}
	return want != "" && strings.Contains(strings.ReplaceAll(b.String(), " ", ""), strings.ReplaceAll(want, " ", ""))
}

func TestScienceGridProfileConstant(t *testing.T) {
	for _, lang := range []i18n.Language{i18n.English, i18n.Chinese} {
		f := scoreAnalysisGrid(lang, lang == i18n.Chinese)
		g := &f.tab.grid
		page := g.page
		d := f.driver(t)
		f.inspectColumn(t, d, "group")
		f.reply(t, d, constantMatchReply)
		matches := i18n.Shared(lang, "desktop.science.grid.profileConstant.matches")
		source := i18n.Shared(lang, "desktop.science.grid.profileConstant.sourcePresent")

		check := func(want string) {
			t.Helper()
			if g.overview.profile.scopeConstantHint(lang) != want || profileConstantRendered(d, matches) != (want == matches) || profileConstantRendered(d, source) != (want == source) {
				t.Fatalf("expected only %q in scope %d", want, g.overview.profile.scope)
			}
		}
		check("")
		analysisClick(t, d, gridProfileScopeLabel(lang, gridProfileScopeMatches))
		check(matches)
		analysisClick(t, d, gridProfileScopeLabel(lang, gridProfileScopeSource))
		check("")
		analysisClick(t, d, gridProfileScopeLabel(lang, gridProfileScopeMatches))
		f.reply(t, d, `{"ok":true,"columnProfile":{"column":1,"rows":20,"mode":"values","valid":8,"missing":12,"distinct":1,"counts":[{"value":"A","count":8}]}}`)
		check(matches)
		analysisClick(t, d, gridProfileScopeLabel(lang, gridProfileScopeSource))
		check(source)
		analysisClick(t, d, gridProfileScopeLabel(lang, gridProfileScopeLoaded))
		check("")
		if len(f.sent) != 2 || g.page != page || len(g.request.Filters) != 1 || len(f.sent[0].Filters) != 1 || len(f.sent[1].Filters) != 0 {
			t.Fatal("constant hint changed the accepted page or issued an extra read")
		}
	}
}

func TestScienceGridProfileConstantGuards(t *testing.T) {
	for _, tc := range []struct{ name, kind, reply string }{
		{"excluded", "numeric", `"mode":"numbers","valid":7,"missing":0,"excluded":1,"minimum":3,"maximum":3,"histogram":[{"lower":3,"upper":3,"count":7}]`},
		{"old-bridge", "numeric", `"mode":"numbers","valid":8,"missing":0,"minimum":1,"maximum":1,"histogram":[{"lower":1,"upper":1,"count":8}]`},
		{"adjacent", "numeric", `"mode":"numbers","valid":8,"missing":0,"minimum":1,"maximum":1.0000000000000002,"histogram":[{"lower":1,"upper":1.0000000000000002,"count":8}]`},
		{"counts", "factor", `"mode":"values","valid":8,"missing":0,"distinct":1,"counts":[{"value":"A","count":7}]`},
		{"prefix", "character", `"mode":"values","valid":8,"missing":0,"distinct":1,"counts":[{"value":"A","truncated":true,"count":8}]`},
		{"rollback", "POSIXct", `"mode":"values","valid":8,"missing":0,"distinct":1,"counts":[{"value":"2024-11-03 01:30:00","count":8}]`},
		{"missing", "numeric", `"mode":"numbers","valid":0,"missing":8`},
		{"stopped", "numeric", `"mode":"numbers","truncated":true`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := scoreAnalysisGrid(i18n.English, false)
			g := &f.tab.grid
			g.page.Columns[1].Type = tc.kind
			d := f.driver(t)
			f.inspectColumn(t, d, "score")
			f.reply(t, d, `{"ok":true,"columnProfile":{"column":2,"rows":8,`+tc.reply+`}}`)
			analysisClick(t, d, gridProfileScopeLabel(g.language, gridProfileScopeMatches))
			p := g.overview.profile
			if p.remote == nil || p.scopeConstantHint(g.language) != "" {
				t.Fatalf("inconclusive reply must not report a constant: %s", tc.reply)
			}
			if tc.name == "missing" && (p.missing != 8 || !profileConstantRendered(d, i18n.Shared(g.language, "desktop.science.grid.analysis.missing"))) {
				t.Fatal("all missing needs its own message")
			}
		})
	}
}

func TestScienceGridProfileConstantRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises exact constant detection against R")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	a.sendScience(p, datasession.Request{Op: "execute", Code: `
constant_test <- data.frame(id=1:240, score=rep(1,240))
constant_test$score[120] <- NA_real_
constant_test$score[121] <- 1 + .Machine$double.eps`})
	h.settleChain()
	a.sendScience(p, datasession.Request{Op: "table", Name: "constant_test", Limit: 5, ColumnLimit: 2, Filters: []datasession.Filter{{Column: 1, Op: "le", Value: "120"}}})
	h.settleChain()
	tab := p.science.tables.recent
	if tab == nil || tab.page == nil || len(tab.page.Rows) != 5 || tab.page.Total != 120 {
		t.Fatal("missing filtered page")
	}
	g, page := &tab.grid, tab.page
	h.clickLabeled(h.shared("desktop.science.grid.overview"))
	h.typeText("score")
	h.clickLabeled(h.shared("desktop.science.grid.profile.open"))
	h.settleChain()
	h.clickLabeled(gridProfileScopeLabel(g.language, gridProfileScopeMatches))
	h.settleChain()
	view := g.overview.profile
	if view == nil || view.valid != 119 || view.missing != 1 || view.scopeConstantHint(g.language) != h.shared("desktop.science.grid.profileConstant.matchesPresent") {
		t.Fatal("missed a constant among non-missing matches beyond the loaded page")
	}
	h.clickLabeled(gridProfileScopeLabel(g.language, gridProfileScopeSource))
	h.settleChain()
	if view.rows != 240 || view.distinct == 1 || len(view.bins) != 1 || view.scopeConstantHint(g.language) != "" ||
		g.page != page || len(g.request.Filters) != 1 || p.science.busy {
		t.Fatal("adjacent source doubles in one bin were confused with a constant or the query changed")
	}
}
