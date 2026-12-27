//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
)

func TestVisualScienceGridTimeZone(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ theme, lang string }{{"light", "en"}, {"dark", "zh-Hans"}} {
		t.Run(tc.lang, func(t *testing.T) {
			h, win := scienceHarness(t, tc.theme, tc.lang)
			a, p := h.app, h.app.project
			seen, emitted := "2024-02-29 00:00:00", "2024-02-28 16:03:14"
			page := &datasession.Table{Name: "visits", Total: 1, TotalColumns: 2, Columns: []datasession.Column{
				{Name: "visit_time", Type: "POSIXct", Storage: "double", TimeZone: "Asia/Shanghai"},
				{Name: "transmitted", Type: "POSIXct", Storage: "double", TimeZone: "UTC"},
			}, Rows: [][]*string{{&seen, &emitted}}}
			req := datasession.Request{Op: "table", Name: page.Name, Limit: 100, Filters: []datasession.Filter{
				{Column: 1, Op: "between", Value: seen, Upper: "2024-02-29 23:59:59"},
				{Column: 2, Op: "ge", Value: "2024-02-28 16:00:00"},
			}}
			a.showScienceTable(p, nil, page, req)
			a.invalidator.Invalidate()
			h.settleChain()
			h.clickShared("desktop.scienceQuery.title")
			h.settleChain()
			if !p.science.tables.recent.grid.scienceQuery.open {
				t.Fatal("time-zone query not visible")
			}
			if err := win.Screenshot(filepath.Join(dir, "science-grid-time-zone-"+tc.lang+".png")); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func timePickerRendered(d *app.Driver, value string) bool {
	var all strings.Builder
	for _, text := range d.Snapshot().Texts {
		all.WriteString(text.Value)
	}
	return value != "" && strings.Contains(strings.ReplaceAll(all.String(), " ", ""), strings.ReplaceAll(value, " ", ""))
}

func TestVisualScienceGridTimeZonePicker(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name          string
		lang          i18n.Language
		width, height int
		duration      bool
	}{
		{"wide-en", i18n.English, 900, 620, false},
		{"narrow-zh", i18n.Chinese, 340, 456, false},
		{"duration-en", i18n.English, 900, 620, true},
		{"duration-zh", i18n.Chinese, 340, 456, true},
		{"long-en", i18n.English, 320, 540, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			value, other := "2024-11-03 01:30:00", "2024-11-03 01:15:00"
			var f *analysisGrid
			if tc.duration {
				value, other = "-1489:46:52.645053864", "-1489:46:52.645053863"
				if tc.name == "long-en" {
					value, other = "-1000000:00:00.123456789", "-1000000:00:00.123456788"
				}
				table := &datasession.Table{Name: "scores", Total: 1, TotalColumns: 1, QueryVersion: 1,
					Columns: []datasession.Column{{Name: "elapsed", Type: "hms", Storage: "double", Format: "TIME"}},
					Rows:    [][]*string{{new("00:00:00")}}}
				f = newAnalysisGrid(table, datasession.Request{Op: "table", Name: table.Name, Limit: 100, ColumnLimit: 1}, tc.lang, tc.lang == i18n.Chinese)
			} else {
				f = gridOrderFixture(tc.lang, tc.lang == i18n.Chinese, false)
			}
			p, g := f.app.project, &f.tab.grid
			p.docs.group = "grid"
			p.terms.bench.Groups = []core.EditorGroup{{ID: p.docs.group, Selected: f.tab.member, Members: []string{f.tab.member}}}
			g.openColumnQuery(0)
			g.filters = []datasession.Filter{{Column: 1, Op: "in", Values: []string{value}}}
			win, err := headless.Open(ui.Configure(f.page, app.Config{Width: tc.width, Height: tc.height}), nil, headless.Options{})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(win.Close)
			d := win.Driver()
			shot := func(stage string) {
				t.Helper()
				analysisPaint(t, d)
				if err := win.Screenshot(filepath.Join(dir, "science-grid-time-"+stage+"-"+tc.name+".png")); err != nil {
					t.Fatal(err)
				}
			}
			shot("filter")
			if !timePickerRendered(d, i18n.Shared(tc.lang, "desktop.scienceQuery.scope")) {
				t.Fatal("truncated query scope")
			}
			if tc.duration && !timePickerRendered(d, "1 elapsed") {
				t.Fatal("truncated duration column")
			}
			if !timePickerRendered(d, value) {
				t.Fatal("single value lost precision")
			}
			analysisClick(t, d, strconv.Quote(value))
			if len(f.sent) != 1 || f.sent[0].ValueColumn != 1 {
				t.Fatal("missing time lookup")
			}
			answerQueryValues(t, f, d, f.sent[0], datasession.Response{OK: true, Values: []string{value, other}})
			shot("picker")
			if tc.duration {
				if !timePickerRendered(d, value) || !timePickerRendered(d, other) {
					t.Fatal("could not distinguish adjacent durations")
				}
				analysisClick(t, d, other)
				analysisClick(t, d, value)
				analysisClick(t, d, i18n.Shared(tc.lang, "desktop.scienceQuery.values.use"))
				shot("changed")
				if !timePickerRendered(d, other) || len(f.sent) != 1 || len(g.filters[0].Values) != 1 || g.filters[0].Values[0] != other {
					t.Fatal("changing the last nanosecond lost its display or submitted the draft")
				}
				return
			}
			if !timePickerRendered(d, "America/New_York") || !timePickerRendered(d, i18n.Shared(tc.lang, "desktop.scienceQuery.values.timeGrouping")) {
				t.Fatal("missing time zone or grouping hint")
			}
		})
	}
}
