package workbench

import (
	"slices"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestScienceObjectPickerSearchPath(t *testing.T) {
	var state scienceObjectPickerState
	names := []string{"package:stats", "package:datasets"}
	state.sync("", names, false)
	initial := state.selected
	*initial = names[0]
	state.sync("", names, false)
	if state.selected != initial || *state.selected != "" || !slices.Equal(state.choices, []string{"", "package:stats", "package:datasets"}) {
		t.Fatal("repainting lost the search binding or relabelled the current objects")
	}
	names[0] = "package:utils"
	state.sync("", names, false)
	if state.selected == initial || state.choices[1] != "package:utils" {
		t.Fatal("a reordered search path retained a stale option index")
	}
	next := state.selected
	state.sync("package:utils", names, true)
	if state.selected == next || *state.selected != "package:utils" {
		t.Fatal("a pending request kept the old popup")
	}
}

func scienceObjectPickerPage(lang i18n.Language, dark bool, width int, environment string) (*App, *ui.Page) {
	a, page := scienceCatalogPage(lang, dark, width, itemScienceVariables)
	s := &a.project.science
	s.provider = &integrations.R
	s.objects = []datasession.Object{
		{Name: "flowers", Type: "data.frame", Rows: 150, Columns: 5, Summary: "150 × 5", Table: true},
		{Name: "model", Type: "lm", Summary: "[12]", ChildCount: 12},
		{Name: "region", Type: "character", Summary: "North"},
		{Name: "sample_size", Type: "integer", Summary: "150"},
	}
	v := &s.panels.objects
	v.pending = 0
	v.environments = []string{"package:stats", "package:graphics", "package:grDevices", "package:utils", "package:datasets", "package:methods", "package:base"}
	v.environment = environment
	if environment != "" {
		v.packageObjects = []datasession.Object{
			{Name: "aggregate", Type: "function", Summary: "function (x, ...)", Builtin: true},
			{Name: "anova", Type: "function", Summary: "function (object, ...)", Builtin: true},
			{Name: "cor", Type: "function", Summary: "function (x, y = NULL, ...)", Builtin: true},
			{Name: "lm", Type: "function", Summary: "function (formula, data, ...)", Builtin: true},
			{Name: "predict", Type: "function", Summary: "function (object, ...)", Builtin: true},
		}
	}
	return a, page
}

func scienceObjectPickerHit(t *testing.T, driver *app.Driver, lang i18n.Language) gfx.Hit {
	t.Helper()
	label := i18n.Shared(lang, "desktop.science.objectPicker.environment")
	for _, h := range driver.Snapshot().Hits {
		if h.Role == gfx.RoleCombobox && h.Label == label && !h.IsLabel {
			return h
		}
	}
	t.Fatal("missing R environment combobox")
	return gfx.Hit{}
}

func TestScienceObjectPickerSearch(t *testing.T) {
	for _, width := range []int{160, 260, 480} {
		a, page := scienceObjectPickerPage(i18n.English, false, width, "package:stats")
		driver, err := app.NewDriver(ui.Configure(page, app.Config{Width: 850, Height: 440}), nil)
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
		must(driver.Pump())
		hit := scienceObjectPickerHit(t, driver, i18n.English)
		if hit.Bounds.Width < 16 || hit.Bounds.Right() > float32(width) || hit.Disabled {
			t.Fatalf("picker at width %d: %+v", width, hit)
		}
		at := center(hit.Bounds)
		must(driver.Click(at.X, at.Y))
		must(driver.Pump())
		must(driver.Type("package:DATA"))
		must(driver.Pump())
		if !page.Overlay() {
			t.Fatal("search closed the environment chooser")
		}
		var datasets bool
		for _, h := range driver.Snapshot().Hits {
			if h.Label == "datasets" || h.Label == "package:datasets" {
				datasets = true
			}
			if h.Label == "utils" || h.Label == "package:utils" {
				t.Fatal("unrelated package survived the search")
			}
		}
		if !datasets {
			t.Fatalf("full package names are not searchable at width %d", width)
		}
		must(driver.Key(gfx.KeyEscape, 0))
		must(driver.Pump())
		if page.Overlay() || a.project.science.panels.objects.environment != "package:stats" || a.project.science.client != nil {
			t.Fatal("cancelling a search changed the environment or opened a session")
		}
	}
}
