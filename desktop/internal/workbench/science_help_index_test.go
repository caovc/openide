package workbench

import (
	"slices"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/uistyle"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestScienceHelpIndexTopics(t *testing.T) {
	var v scienceHelpIndex
	doc := &datasession.HelpDocument{Kind: "package", Package: "base"}
	v.prepare(doc, strings.Join([]string{
		"base::mean\tArithmetic Mean\r", "base::::\tNamespace operators", "base::[[<-\tReplacement", "base::+\t",
		"stats::lm\tForeign entry", "example\tstats::ls", "base::\tMissing topic", "base::stats::lm\tTwo packages",
		"base::x\x00\tControl", "base::mean", "See base::test\tUnqualified comment",
	}, "\n"))
	if len(v.rows) != 4 || len(v.matches) != 4 || v.rows[0].title != "Arithmetic Mean" {
		t.Fatalf("unexpected help rows: %+v", v.rows)
	}
	for i, topic := range []string{"mean", "::", "[[<-", "+"} {
		req, ok := v.request(i)
		if !ok || req.Op != "help" || req.Name != "base" || req.Query != topic || req.Code != "" {
			t.Fatalf("wrong topic %d: %+v", i, req)
		}
	}
	for _, i := range []int{-1, 4} {
		if _, ok := v.request(i); ok {
			t.Fatalf("out-of-bounds request for %d", i)
		}
	}
	v.prepare(&datasession.HelpDocument{Kind: "topic"}, "base::mean\tExample")
	if _, ok := v.request(0); ok {
		t.Fatal("body text became an index link")
	}
}

func TestScienceHelpIndexSearch(t *testing.T) {
	var v scienceHelpIndex
	doc := &datasession.HelpDocument{Kind: "search", Topic: "model"}
	text := "stats::lm\tFit linear models\nsurvey::lm\tSurvey model\nutils::sample\t抽样统计"
	v.prepare(doc, text)
	first := &v.rows[0]
	for _, step := range []struct {
		query string
		want  []int
	}{
		{" lm ", []int{0, 1}}, {"LINEAR", []int{0}}, {"抽样", []int{2}},
		{"absent", nil}, {"SURVEY::LM", []int{1}},
	} {
		v.search.SetText(step.query)
		v.filter()
		if !slices.Equal(v.matches, step.want) {
			t.Fatalf("filter %q matched %v", step.query, v.matches)
		}
	}
	v.prepare(doc, text)
	if &v.rows[0] != first || v.list.Key(0) != 1 || v.list.Name(0) != "survey::lm" || v.list.Label(0) != "lm" {
		t.Fatal("repainting rebuilt the list or confused same-named topics")
	}
	if req, ok := v.request(0); !ok || req.Name != "survey" || req.Query != "lm" {
		t.Fatal("filtered result lost its package")
	}
	v.prepare(doc, "")
	if len(v.matches) != 0 || v.search.Text() != "" {
		t.Fatal("empty response retained stale topics")
	}
}

func TestScienceHelpIndexNarrow(t *testing.T) {
	a := &App{project: &project{}, systemLanguage: i18n.English}
	a.theme, a.colors = lightLook()
	doc := &datasession.HelpDocument{
		Kind: "package", Package: "stats", Version: "4.5.0", Title: "The R Stats Package",
		Description: "A long description of statistical functions, distributions and tests.",
	}
	text := "stats::lm\tFitting Linear Models\nstats::predict.lm\tPredict a linear model\nstats::sd\tStandard Deviation"
	var index scienceHelpIndex
	page := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
		ui.Column(c).Fill().Children(func() { a.scienceHelpIndex(c, a.project, doc, text, &index) })
	}})
	driver, err := app.NewDriver(ui.Configure(page, app.Config{Width: 160, Height: 360}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	hit := func(name string) gfx.Rect {
		t.Helper()
		for _, h := range driver.Snapshot().Hits {
			if !h.IsLabel && h.Label == name && !h.ID.IsZero() {
				return h.Bounds
			}
		}
		t.Fatalf("missing help control %q", name)
		return gfx.Rect{}
	}
	must(driver.Pump())
	first := hit("stats::lm")
	if first.X < 0 || first.Right() > 160 || first.Height < 36 {
		t.Fatalf("narrow topic should fill a stacked row: %+v", first)
	}
	at := center(hit(i18n.Shared(i18n.English, "desktop.science.helpIndex.filter")))
	must(driver.Click(at.X, at.Y))
	must(driver.Type("linear"))
	must(driver.Pump())
	if len(index.matches) != 2 || index.list.Selected() != 0 {
		t.Fatal("filtering by title did not select the first match")
	}
	must(driver.Key(gfx.KeyDown, 0))
	must(driver.Pump())
	if index.list.Selected() != 1 || a.project.science.client != nil || a.project.trust.asking {
		t.Fatal("moving the selection should not request help")
	}
	must(driver.Key(gfx.KeyEscape, 0))
	must(driver.Resize(620, 300))
	must(driver.Pump())
	if index.search.Text() != "" || len(index.matches) != 3 || hit("stats::sd").Height >= first.Height {
		t.Fatal("clearing the filter or changing the layout lost an entry")
	}
}
