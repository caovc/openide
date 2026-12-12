package workbench

import (
	"reflect"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
)

func TestScienceIconsFollowProvider(t *testing.T) {
	h, state := scienceConsoleHarness(t)
	a := h.app
	for _, tc := range []struct {
		id     string
		r, sas gfx.Icon
	}{
		{itemScienceVariables, icons.Variable, icons.Database},
		{itemSciencePackages, icons.Package, icons.ListChecks},
		{itemScienceHelp, icons.BookOpen, icons.Workflow},
		{itemScienceViewer, icons.AppWindow, icons.FileChartColumn},
		{itemScience, icons.RConsole, icons.SquareTerminal},
	} {
		i := catalogIndex[tc.id]
		state.provider = &integrations.SAS
		if !reflect.DeepEqual(a.chromeItemIcon(i), stripeLucide(tc.sas)) {
			t.Errorf("%s did not follow the SAS tool", tc.id)
		}
		state.provider = &integrations.R
		if !reflect.DeepEqual(a.chromeItemIcon(i), stripeLucide(tc.r)) {
			t.Errorf("%s did not return to the R tool", tc.id)
		}
	}
}

func TestScienceIconsConsoleTitles(t *testing.T) {
	for _, tc := range []struct{ lang, r, sas string }{{"en-US", "R Console", "SAS Console"}, {"zh-Hans", "R 控制台", "SAS 控制台"}} {
		t.Run(tc.lang, func(t *testing.T) {
			h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{tc.lang})
			h.open(t.TempDir())
			a, p := h.app, h.app.project
			terminal := a.toolTitle(catalog[catalogIndex[itemTerminal]])
			check := func(name string) {
				t.Helper()
				a.selectScienceTool(p, itemScience)
				h.settleChain()
				if got := a.toolTitle(catalog[catalogIndex[itemScience]]); got != name || got == terminal {
					t.Fatalf("console title %q, want %q, terminal %q", got, name, terminal)
				}
				if got := scienceDesktopActions(t, a)[toolCommandPrefix+itemScience].title; got != a.text.Commands.ShowTool(name) {
					t.Fatalf("inconsistent menu title %q for %q", got, name)
				}
				tab := h.tabHit(name)
				for _, label := range h.driver.Snapshot().Labels {
					y := center(label.Bounds).Y
					if y >= tab.Y && y < tab.Bottom() && label.Value == p.scienceProfile().Name {
						t.Fatalf("console header repeats %q", label.Value)
					}
				}
				if a.toolTitle(catalog[catalogIndex[itemTerminal]]) != terminal || p.science.client != nil {
					t.Fatal("switching views changed the terminal or launched an interpreter")
				}
			}
			check(tc.r)
			a.switchScienceProfile(p, &integrations.SAS)
			check(tc.sas)
			a.switchScienceProfile(p, &integrations.R)
			check(tc.r)
		})
	}
}

func TestScienceIconsIdentifyData(t *testing.T) {
	a := &App{}
	for _, tc := range []struct {
		item datasession.Object
		want gfx.Icon
	}{
		{datasession.Object{Table: true, Type: "data.frame"}, icons.Sheet},
		{datasession.Object{Table: true, Type: "custom_frame"}, icons.Sheet},
		{datasession.Object{Table: true, Type: "matrix"}, icons.Grid3x3},
		{datasession.Object{Widget: true, Type: "plotly"}, icons.AppWindow},
		{datasession.Object{Binding: "private"}, icons.Lock},
		{datasession.Object{Binding: "active"}, icons.Zap},
		{datasession.Object{Binding: "lazy"}, icons.Clock},
		{datasession.Object{Type: "list"}, icons.ListTree},
		{datasession.Object{Type: "function"}, icons.SquareFunction},
		{datasession.Object{Type: "factor"}, icons.Tag},
		{datasession.Object{Type: "numeric"}, icons.Hash},
	} {
		icon, _ := a.scienceObjectIcon(&tc.item)
		if !reflect.DeepEqual(icon, tc.want) {
			t.Errorf("unrecognized object %+v", tc.item)
		}
	}
	if !reflect.DeepEqual(a.tabIcon(shownTab{table: &scienceTableTab{}}), icons.Sheet) {
		t.Error("table tabs must match the table object glyph")
	}
}

func TestScienceIconsKeepClassAndStorageSeparate(t *testing.T) {
	a := &App{}
	for _, tc := range []struct {
		name string
		kind string
		want gfx.Icon
	}{
		{"tbl_df", "", icons.Sheet}, {"data.table", "", icons.Sheet},
		{"ordered", "", icons.ListOrdered}, {"haven_labelled", "", icons.Tag},
		{"raw", "", icons.Binary}, {"array", "", icons.Box}, {"NULL", "", icons.CircleSlash},
		{"POSIXct", "", icons.CalendarClock}, {"hms", "", icons.Clock}, {"difftime", "", icons.Timer},
		{"custom_forecast", "ts", icons.ChartLine}, {"my_fit", "lm", icons.TrendingUp},
		{"glm", "lm", icons.TrendingUp}, {"htest", "", icons.FlaskConical},
		{"formula", "", icons.SquareSigma}, {"expression", "", icons.Parentheses},
		{"ggplot2::ggplot", "ggplot", icons.ChartColumn}, {"Record", "r6", icons.Boxes},
		{"DataFrame", "s4", icons.Component}, {"cache", "environment", icons.Layers},
		{"unknown", "", icons.Braces},
	} {
		obj := datasession.Object{Type: tc.name, Kind: tc.kind}
		got, _ := a.scienceObjectIcon(&obj)
		if !reflect.DeepEqual(got, tc.want) || obj.Type != tc.name || obj.Table || obj.Widget {
			t.Errorf("wrong type glyph or changed capabilities for %s (%s)", tc.name, tc.kind)
		}
	}
	for _, tc := range []struct {
		typ, format string
		length      int
		want        gfx.Icon
	}{
		{"numeric", "PERCENT8.2", 8, icons.Percent},
		{"numeric", "percentn10.", 8, icons.Percent},
		{"numeric", "DOLLAR12.2", 8, icons.Banknote},
		{"numeric", "EUROX12.2", 8, icons.Banknote},
		{"numeric", "DOLLAR12.2", 0, icons.Hash},
		{"numeric", "MYPERCENT8.", 8, icons.Hash},
		{"numeric", "TIME8.", 8, icons.Clock},
		{"numeric", "YYMMDD10.", 8, icons.CalendarDays},
		{"numeric", "E8601DT26.6", 8, icons.CalendarClock},
		{"character", "$8.", 8, icons.Type},
		{"character", "DOLLAR12.2", 8, icons.Type},
	} {
		col := datasession.Column{Type: tc.typ, Format: tc.format, Length: tc.length}
		got, _ := a.scienceColumnIcon(col)
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("wrong format glyph for %+v", col)
		}
	}
	if !reflect.DeepEqual(sasMemberIcon(&datasession.Object{Type: "VIEW"}), icons.TableProperties) ||
		!reflect.DeepEqual(sasMemberIcon(&datasession.Object{Name: "WORK.VIEW", Type: "DATA"}), icons.Sheet) {
		t.Error("SAS catalog must distinguish DATA members from VIEW by metadata")
	}
}
