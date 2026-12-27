package workbench

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/uistyle"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func scienceHelpTopicSample() *datasession.HelpDocument {
	return &datasession.HelpDocument{
		Kind: "topic", Package: "stats", Topic: "lm", Title: "Fitting Linear Models", Version: "4.5.0",
		Description: "Fit a linear model to a data frame using a formula.",
		Sections: []datasession.HelpSection{
			{Kind: "usage", Title: "Usage", Text: "lm(formula, data, subset, weights, na.action,\n   method = \"qr\", model = TRUE, ...)"},
			{Kind: "arguments", Title: "Arguments", Items: []datasession.HelpItem{
				{Name: "formula", Text: "A formula describing the response and its predictors."},
				{Name: "data", Text: "An optional data frame containing the variables in the formula."},
				{Name: "subset", Text: "A vector identifying the rows to include in the fit."},
				{Name: "weights", Text: "Optional weights for weighted least squares."},
				{Name: "na.action", Text: "A function describing how to handle missing values."},
				{Name: "method", Text: "The method used to fit the model."},
				{Name: "model", Text: "Whether to return the model frame."},
			}},
			{Kind: "details", Title: "Details", Text: "A formula such as distance ~ speed describes a model with one continuous predictor. By default the model includes an intercept."},
			{Kind: "value", Title: "Value", Text: "An object of class lm containing the coefficients, residuals and fitted values."},
			{Kind: "examples", Title: "Examples", Text: "fit <- lm(dist ~ speed, data = cars)\nsummary(fit)\n\npredict(fit, newdata = data.frame(speed = c(12, 18, 24)))\n"},
		},
		Links: []datasession.HelpLink{
			{Package: "stats", Topic: "predict.lm", Title: "Predict from a fitted linear model"},
			{Package: "stats", Topic: "residuals", Title: "Extract model residuals"},
			{Package: "datasets", Topic: "cars", Title: "Speed and stopping distances of cars"},
		},
	}
}

func scienceHelpTopicPage(doc *datasession.HelpDocument, lang i18n.Language, dark bool) (*App, *ui.Page) {
	a := &App{project: &project{}, systemLanguage: lang}
	if dark {
		a.theme, a.colors = darkLook()
	} else {
		a.theme, a.colors = lightLook()
	}
	a.project.science.provider = &integrations.R
	a.project.science.panels.docs.scienceHelpPage = &scienceHelpPage{}
	page := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
		ui.Column(c).Fill().Background(a.colors.Editor).Children(func() {
			a.scienceHelpTopic(c, a.project, doc)
		})
	}})
	return a, page
}

func scienceHelpTopicClick(t *testing.T, driver *app.Driver, label string) {
	t.Helper()
	var target gfx.Hit
	for _, hit := range driver.Snapshot().Hits {
		if !hit.IsLabel && !hit.Backdrop && hit.Label == label && hit.Layer >= target.Layer && !hit.Disabled {
			target = hit
		}
	}
	if target.ID.IsZero() {
		t.Fatalf("no enabled help control %q", label)
	}
	at := center(target.Bounds)
	if err := driver.Click(at.X, at.Y); err != nil {
		t.Fatal(err)
	}
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
}

func TestScienceHelpTopicRows(t *testing.T) {
	doc := scienceHelpTopicSample()
	doc.Sections = append(doc.Sections, datasession.HelpSection{Kind: "examples"})
	doc.Links = append(doc.Links, datasession.HelpLink{Topic: "  "})
	var v scienceHelpTopicState
	v.prepare(doc)
	if !slices.Equal(v.sections, []int{1, 2, 10, 11, 12, 13}) || len(v.rows) != 17 || v.rows[9].item != 6 {
		t.Fatalf("incorrect anchors %v in %d rows", v.sections, len(v.rows))
	}
	if v.heading(i18n.Chinese, 2) != "参数" || v.heading(i18n.English, 13) != "Related topics" {
		t.Fatal("the menu and headings must use the same translated titles")
	}
	v.menu = true
	v.prepare(doc)
	if !v.menu {
		t.Fatal("painting the same topic discarded the open section menu")
	}
	v.prepare(&datasession.HelpDocument{Topic: "other", Sections: []datasession.HelpSection{
		{Kind: "details", Title: "Model assumptions", Text: "Keep this custom heading."},
	}})
	if v.menu || len(v.sections) != 1 || v.heading(i18n.Chinese, 1) != "Model assumptions" {
		t.Fatal("changing topics retained stale anchors or translated custom content")
	}
}

func TestScienceHelpTopicHistoryPosition(t *testing.T) {
	a := &App{project: &project{}, systemLanguage: i18n.English}
	a.theme, a.colors = lightLook()
	s := &a.project.science
	s.provider = &integrations.R
	long := func(name string) *scienceHelpPage {
		doc := scienceHelpTopicSample()
		doc.Topic = name
		for i := 0; i < 90; i++ {
			doc.Sections = append(doc.Sections, datasession.HelpSection{Kind: "note", Title: "Note", Text: name + " " + strconv.Itoa(i)})
		}
		return &scienceHelpPage{query: name, document: doc}
	}
	first, second := long("first"), long("other")
	s.showHelpPage(first)
	page := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
		ui.Column(c).Fill().Children(func() { a.scienceHelpTopic(c, a.project, s.panels.docs.document) })
	}})
	driver, err := app.NewDriver(ui.Configure(page, app.Config{Width: 420, Height: 280}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	draw := func() int {
		t.Helper()
		for range 6 {
			if err := driver.Paint(); err != nil {
				t.Fatal(err)
			}
		}
		row, _ := s.panels.docs.topicState.list.Visible()
		return row
	}
	if row := draw(); row != 0 {
		t.Fatalf("initial row %d", row)
	}
	first.topicState.list.ScrollTo(44, ui.ListStart)
	left := draw()
	s.panels.docs.back = []*scienceHelpPage{first}
	s.showHelpPage(second)
	if row := draw(); row != 0 {
		t.Fatalf("new topic inherited row %d", row)
	}
	second.topicState.list.ScrollTo(100, ui.ListStart)
	right := draw()
	if left < 25 || right <= left {
		t.Fatalf("topics did not scroll: %d %d", left, right)
	}
	for range 2 {
		s.navigateHelp(false)
		if got := draw(); got != left {
			t.Fatalf("back went to row %d, want %d", got, left)
		}
		s.navigateHelp(true)
		if got := draw(); got != right {
			t.Fatalf("forward went to row %d, want %d", got, right)
		}
	}
}

func TestScienceHelpTopicHeldCopy(t *testing.T) {
	doc := scienceHelpTopicSample()
	a := &App{project: &project{}, systemLanguage: i18n.English}
	a.theme, a.colors = lightLook()
	a.project.science.provider = &integrations.R
	page := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
		ui.Column(c).Fill().Children(func() { a.scienceHelpTopic(c, a.project, doc) })
	}})
	driver, err := app.NewDriver(ui.Configure(page, app.Config{Width: 396, Height: 386}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	original := treeCopyText
	t.Cleanup(func() { treeCopyText = original })
	var copied string
	treeCopyText = func(text string) error { copied = text; return nil }
	var button gfx.Hit
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == "Copy usage" && !hit.IsLabel && !hit.Disabled {
			button = hit
		}
	}
	if button.ID.IsZero() {
		t.Fatal("no usage to copy")
	}
	at := center(button.Bounds)
	if err := driver.Press(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	doc = scienceHelpTopicSample()
	doc.Topic = "other"
	doc.Sections[0].Text = "other(x)"
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if err := driver.Release(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if copied != "" {
		t.Fatalf("topic navigation changed clipboard: %q", copied)
	}
	scienceHelpTopicClick(t, driver, "Copy usage")
	if copied != doc.Sections[0].Text {
		t.Fatalf("fresh click copied %q", copied)
	}
}

func TestScienceHelpTopicCopyAndNavigate(t *testing.T) {
	doc := scienceHelpTopicSample()
	doc.Sections[4].Text += "\n# stats::predict is text here\nstop('never run documentation')\n"
	a, page := scienceHelpTopicPage(doc, i18n.English, false)
	driver, err := app.NewDriver(ui.Configure(page, app.Config{Width: 396, Height: 386}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	original := treeCopyText
	t.Cleanup(func() { treeCopyText = original })
	var copied string
	treeCopyText = func(text string) error { copied = text; return nil }
	click := func(label string) { t.Helper(); scienceHelpTopicClick(t, driver, label) }
	click("Copy usage")
	if copied != doc.Sections[0].Text {
		t.Fatalf("usage changed in clipboard: %q", copied)
	}
	click("On this page")
	click("Examples")
	click("Copy examples")
	p := a.project
	if copied != doc.Sections[4].Text || p.science.client != nil || p.science.busy || p.trust.asking {
		t.Fatal("copy changed or executed the code")
	}
	click("On this page")
	click("Back to top")
	v := &p.science.panels.docs.topicState
	if first, _ := v.list.Visible(); first != 0 {
		t.Fatalf("top command left row %d first", first)
	}
	a.scienceHelpTopicNavigate(p, v, doc, "stats", "bad\nname")
	a.scienceHelpTopicNavigate(p, v, scienceHelpTopicSample(), "stats", "lm")
	if p.science.client != nil || p.science.busy || p.trust.asking {
		t.Fatal("invalid or stale links escaped the topic")
	}
}

func TestScienceHelpTopicExampleDraft(t *testing.T) {
	doc := scienceHelpTopicSample()
	doc.Sections[4].Text += "\nstop('never run documentation')\n"
	a, page := scienceHelpTopicPage(doc, i18n.English, false)
	const draft = "结果 <- iris"
	a.project.science.panels.prompt.SetText(draft)
	driver, err := app.NewDriver(ui.Configure(page, app.Config{Width: 420, Height: 320}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	v := &a.project.science.panels.docs.topicState
	row := -1
	for i, item := range v.rows {
		if strings.Contains(item.body, "stop('never run documentation')") {
			row = i
			break
		}
	}
	if row < 0 {
		t.Fatal("the example was not kept as its own text")
	}
	v.list.ScrollTo(row, ui.ListStart)
	v.list.Select(row)
	// The example row is below the first screen. Paint applies ScrollTo;
	// Pump does not repaint a change made outside an event.
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	clicked := false
	for _, hit := range driver.Snapshot().Hits {
		if strings.Contains(hit.Label, "stop('never run documentation')") && !hit.Disabled {
			at := center(hit.Bounds)
			if err := driver.Click(at.X, at.Y); err != nil {
				t.Fatal(err)
			}
			clicked = true
			break
		}
	}
	if !clicked {
		t.Fatal("example text was not clickable")
	}
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	p := a.project
	if p.science.panels.prompt.Text() != draft || len(p.science.panels.history) != 0 || p.science.client != nil ||
		p.science.busy || p.trust.asking {
		t.Fatal("scrolling or selecting an example changed the console draft or ran it")
	}
}
