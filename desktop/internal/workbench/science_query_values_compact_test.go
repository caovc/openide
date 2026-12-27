package workbench

import (
	"strconv"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
)

func queryValuesAtLimit(t *testing.T, lang i18n.Language, sas bool) *analysisGrid {
	t.Helper()
	f := queryValuesFlow(lang, sas)
	g := &f.tab.grid
	g.openQueryValues(0)
	req, ok := g.queryValuesRequest()
	if !ok {
		t.Fatal("missing value lookup")
	}
	values := []string{"A"}
	for len(values) < queryMaxValues {
		values = append(values, "A"+strconv.Itoa(len(values)))
	}
	f.app.receiveScienceValues(f.app.project, f.tab, req, datasession.Response{OK: true, Values: values, MoreValues: true})
	g.values.selectShown()
	return f
}

func checkQueryValuesWidth(t *testing.T, d *app.Driver, lang i18n.Language, width int) {
	t.Helper()
	if err := d.Resize(width, 510); err != nil {
		t.Fatal(err)
	}
	analysisPaint(t, d)
	analysisPaint(t, d)
	label := func(key string) string { return i18n.Shared(lang, key) }
	title := label("desktop.scienceQuery.values.title")
	visible := false
	for _, item := range d.Snapshot().Texts {
		if item.Value == title {
			visible = true
			break
		}
	}
	if title == "" || !visible {
		t.Fatalf("missing picker title %q in %d pixels", title, width)
	}
	check := func(names ...string) {
		t.Helper()
		var previous gfx.Rect
		for _, name := range names {
			current := gridScrollHit(t, d, name).Bounds
			if current.Width < 20 || current.Height < 16 || current.X < previous.Right() || current.Right() > float32(width) || current.Y < 0 || current.Bottom() > 510 {
				t.Fatalf("picker %q in %d px has bounds %+v after %+v", name, width, current, previous)
			}
			previous = current
		}
	}
	only := i18n.SharedFormat(lang, "desktop.scienceQuery.values.selected", map[string]string{"count": "100", "limit": "100"})
	check(label("desktop.scienceQuery.values.find"), label("desktop.scienceQuery.values.search"))
	check(only, label("desktop.scienceQuery.values.deselectShown"))
	check(label("ui.clear"), label("ui.cancel"), label("desktop.scienceQuery.values.use"))
	queryValuesStatus(t, d, i18n.SharedFormat(lang, "desktop.scienceQuery.values.full", map[string]string{"limit": "100"}))
}

func TestScienceQueryValuesCompact(t *testing.T) {
	for _, lang := range []i18n.Language{i18n.English, i18n.Chinese} {
		f := queryValuesAtLimit(t, lang, lang == i18n.Chinese)
		d := f.driver(t)
		for _, width := range []int{960, 500, 320} {
			checkQueryValuesWidth(t, d, lang, width)
		}
		g := &f.tab.grid
		click := func(key string) { t.Helper(); analysisClick(t, d, i18n.Shared(lang, key)) }
		click("desktop.scienceQuery.values.deselectShown")
		if len(g.values.selected) != 0 || !gridScrollHit(t, d, i18n.Shared(lang, "desktop.scienceQuery.values.use")).Disabled {
			t.Fatal("empty result remained applicable after deselecting all shown values")
		}
		click("desktop.scienceQuery.values.selectAll")
		click("ui.clear")
		if len(g.values.selected) != 0 {
			t.Fatal("compact clear did not empty the draft")
		}
		click("desktop.scienceQuery.values.selectAll")
		if len(g.values.selected) != queryMaxValues {
			t.Fatal("compact select-shown did not restore the draft")
		}
		click("desktop.scienceQuery.values.search")
		if len(f.sent) != 1 || f.sent[0].Op != "columnValues" {
			t.Fatal("compact search dispatch")
		}
		click("ui.cancel")
		if g.values != nil || !g.open || len(g.filters[0].Values) != 1 {
			t.Fatal("compact cancel affected the parent condition")
		}
	}
}
