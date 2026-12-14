package workbench

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/uistyle"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

func TestScienceGridColumnRangeUnfiltered(t *testing.T) {
	for _, lang := range []i18n.Language{i18n.English, i18n.Chinese} {
		span := i18n.SharedFormat(lang, "desktop.science.grid.columnRange.span", map[string]string{
			"minimum": "-4", "maximum": "100",
		})
		pageSpan := i18n.SharedFormat(lang, "desktop.science.grid.columnRange.span", map[string]string{
			"minimum": "9", "maximum": "9",
		})
		stopped := i18n.SharedFormat(lang, "desktop.science.grid.columnRange.truncated", map[string]string{"rows": "100001"})
		none := i18n.Shared(lang, "desktop.science.grid.columnRange.none")
		open := i18n.Shared(lang, "desktop.science.grid.columnRange.open")
		hint := i18n.Shared(lang, "desktop.science.grid.columnRange.hint")
		failed := i18n.Shared(lang, "desktop.science.grid.columnRange.failed")
		if open == "" || hint == "" || failed == "" || none == "" || span == "" || stopped == "" || pageSpan == "" ||
			!strings.Contains(span, "-4") || !strings.Contains(span, "100") || strings.Contains(span, "9") || span == pageSpan ||
			!strings.Contains(stopped, "100001") || strings.Contains(stopped, "-4") || strings.Contains(none, "-4") ||
			strings.Contains(none, "100") {
			t.Fatalf("%v column range copy span %q page %q truncated %q none %q", lang, span, pageSpan, stopped, none)
		}
	}
	if profileNumberText(-4) != "-4" || profileNumberText(100) != "100" || profileNumberText(9) != "9" {
		t.Fatalf("endpoint text -4=%q 100=%q 9=%q", profileNumberText(-4), profileNumberText(100), profileNumberText(9))
	}

	score := "9"
	source := 8
	page := &datasession.Table{
		Name: "jb", Total: 1, SourceTotal: &source, TotalColumns: 3,
		Columns: []datasession.Column{{Name: "score", Type: "numeric", Label: "评分"}},
		Rows:    [][]*string{{&score}},
	}
	a, tab := openScoreGrid(page, datasession.Request{
		Op: "table", Name: "jb", Limit: 1, ColumnLimit: 30, SortColumn: 2, Descending: true,
		Query: "zzzz-no-match",
		Filters: []datasession.Filter{
			{Column: 2, Op: "eq", Value: "A"},
			{Column: 99, Op: "eq", Value: "nope"},
		},
	})
	client := new(datasession.Client)
	a.project.science.provider = &integrations.SAS
	a.project.science.client = client
	g := &tab.grid
	var sent []datasession.Request
	view := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
		a.scienceGridPage(c, g, false, func(req datasession.Request) { sent = append(sent, req) })
	}})
	driver, err := app.NewDriver(ui.Configure(view, app.Config{Width: 840, Height: 720}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	rendered := func() string {
		t.Helper()
		var b strings.Builder
		for _, line := range driver.Snapshot().Texts {
			b.WriteString(line.Value)
			b.WriteByte('\n')
		}
		return b.String()
	}
	frame := func() {
		t.Helper()
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
		if err := driver.Pump(); err != nil {
			t.Fatal(err)
		}
	}
	click := func(label string) {
		t.Helper()
		for _, hit := range driver.Snapshot().Hits {
			if !hit.IsLabel && hit.Label == label && hit.Bounds.Width > 0 && hit.Bounds.Height > 0 {
				if err := driver.Click(hit.Bounds.X+hit.Bounds.Width/2, hit.Bounds.Y+hit.Bounds.Height/2); err != nil {
					t.Fatal(err)
				}
				if err := driver.Pump(); err != nil {
					t.Fatal(err)
				}
				return
			}
		}
		t.Fatalf("missing control %q\n%s", label, rendered())
	}
	requireRange := func(req datasession.Request) {
		t.Helper()
		wire, err := json.Marshal(req)
		if err != nil {
			t.Fatal(err)
		}
		var keys map[string]any
		if err := json.Unmarshal(wire, &keys); err != nil {
			t.Fatal(err)
		}
		allowed := map[string]bool{"id": true, "op": true, "name": true, "rangeColumn": true, "stableOnly": true}
		for key := range keys {
			if !allowed[key] {
				t.Fatalf("columnRange carried %q: %s", key, wire)
			}
		}
		text := string(wire)
		if req.Op != "columnRange" || !req.Silent || !req.StableOnly || req.RangeToken == 0 || req.Code != "" ||
			req.Name != "jb" || req.RangeColumn != 1 || req.ProfileColumn != 0 || req.Limit != 0 || req.Offset != 0 ||
			req.ColumnOffset != 0 || req.ColumnLimit != 0 || req.SortColumn != 0 || req.Descending || req.PreviewID != "" ||
			req.Query != "" || len(req.Filters) != 0 || len(req.ObjectPath) != 0 || req.Environment != "" ||
			keys["op"] != "columnRange" || keys["name"] != "jb" || keys["rangeColumn"] != float64(1) || keys["stableOnly"] != true {
			t.Fatalf("columnRange request = %s", text)
		}
		for _, bad := range []string{`"code"`, `"run"`, `"eval"`, `"render"`, `"knit"`, `"execute"`, `"limit"`, `"offset"`, `"columnOffset"`, `"columnLimit"`, `"sortColumn"`, `"descending"`, `"filters"`, `"query"`, `"profileColumn"`, `"columnProfile"`, "rangeToken", "zzzz", "nope", `"eq"`, `"A"`} {
			if strings.Contains(text, bad) {
				t.Fatalf("columnRange request contains %s: %s", bad, text)
			}
		}
	}

	frame()
	overview := i18n.Shared(i18n.English, "desktop.science.grid.overview")
	open := i18n.Shared(i18n.English, "desktop.science.grid.profile.open")
	back := i18n.Shared(i18n.English, "desktop.science.grid.profile.back")
	rangeLabel := i18n.Shared(i18n.English, "desktop.science.grid.columnRange.open")
	click(overview)
	click(open)
	if len(sent) != 0 || g.overview.profile == nil || g.overview.profile.minimum != 9 || g.overview.profile.maximum != 9 ||
		g.Cell(0, 1) != "9" || strings.Contains(rendered(), rangeLabel) || len(g.request.Filters) != 2 || g.request.Query != "zzzz-no-match" {
		t.Fatalf("filtered page before columnRange: profile %+v sent %d\n%s", g.overview.profile, len(sent), rendered())
	}
	a.project.science.provider = &integrations.R
	frame()
	click(rangeLabel)
	if len(sent) != 1 || a.project.science.client != client {
		t.Fatalf("column range sent %d requests", len(sent))
	}
	requireRange(sent[0])
	first := sent[0]
	frame()
	if len(sent) != 1 || g.request.Limit != 1 || g.request.SortColumn != 2 || !g.request.Descending || len(g.request.Filters) != 2 ||
		g.request.Query != "zzzz-no-match" || len(g.page.Rows) != 1 || g.page.Total != 1 || g.Cell(0, 1) != "9" {
		t.Fatalf("columnRange rewrote the filtered page: %+v rows %d", g.request, len(g.page.Rows))
	}

	const fullReply = `{"ok":true,"columnRange":{"column":1,"rows":8,"numeric":true,"valid":4,"missing":2,"excluded":2,"minimum":-4,"maximum":100},"output":"should-not-run","table":{"name":"secret","total":3},"objects":[{"name":"secret","type":"character"}]}`
	var full datasession.Response
	if err := json.Unmarshal([]byte(fullReply), &full); err != nil {
		t.Fatal(err)
	}
	if full.ColumnRange == nil || full.ColumnRange.Column != 1 || full.ColumnRange.Rows != 8 || full.ColumnRange.Truncated ||
		full.ColumnRange.Minimum == nil || *full.ColumnRange.Minimum != -4 || full.ColumnRange.Maximum == nil || *full.ColumnRange.Maximum != 100 {
		t.Fatalf("columnRange reply = %#v", full.ColumnRange)
	}
	a.receiveScienceFor(a.project, first, full, nil, tab)
	frame()
	span := i18n.SharedFormat(i18n.English, "desktop.science.grid.columnRange.span", map[string]string{
		"minimum": profileNumberText(*full.ColumnRange.Minimum),
		"maximum": profileNumberText(*full.ColumnRange.Maximum),
	})
	pageSpan := i18n.SharedFormat(i18n.English, "desktop.science.grid.columnRange.span", map[string]string{
		"minimum": "9", "maximum": "9",
	})
	shown := rendered()
	profile := g.overview.profile
	if profile == nil || profile.minimum != 9 || profile.maximum != 9 || !profile.columnRange.hasEndpoints ||
		profile.columnRange.truncated || profile.columnRange.minimum != -4 || profile.columnRange.maximum != 100 ||
		profile.columnRange.rows != 8 || g.Cell(0, 1) != "9" || g.page.Total != 1 || len(g.request.Filters) != 2 ||
		len(sent) != 1 || a.project.science.console != "" || a.project.science.log != "" || len(a.project.science.objects) != 0 ||
		len(a.notifications.list) != 0 || a.project.science.client != client || span == "" || pageSpan == "" ||
		!strings.Contains(shown, span) || strings.Contains(shown, pageSpan) || strings.Contains(shown, "should-not-run") ||
		strings.Contains(shown, "secret") {
		t.Fatalf("filtered page used its own maximum:\nrange %+v page min %v max %v\n%s", profile.columnRange, profile.minimum, profile.maximum, shown)
	}

	click(back)
	click(open)
	click(rangeLabel)
	if len(sent) != 2 {
		t.Fatalf("reopened range sent %d requests", len(sent))
	}
	requireRange(sent[1])
	if sent[1].RangeToken == first.RangeToken {
		t.Fatal("second columnRange reused the first token")
	}
	const cappedReply = `{"ok":true,"columnRange":{"column":1,"rows":100001,"truncated":true,"numeric":true,"valid":4,"minimum":-4,"maximum":100},"output":"should-not-run","table":{"name":"secret","total":3},"objects":[{"name":"secret"}]}`
	var capped datasession.Response
	if err := json.Unmarshal([]byte(cappedReply), &capped); err != nil {
		t.Fatal(err)
	}
	if capped.ColumnRange == nil || !capped.ColumnRange.Truncated || capped.ColumnRange.Rows != 100001 ||
		capped.ColumnRange.Minimum == nil || *capped.ColumnRange.Minimum != -4 || capped.ColumnRange.Maximum == nil || *capped.ColumnRange.Maximum != 100 {
		t.Fatalf("truncated columnRange = %#v", capped.ColumnRange)
	}
	a.receiveScienceFor(a.project, sent[1], capped, nil, tab)
	frame()
	frame()
	if len(sent) != 2 || a.project.science.client != client {
		t.Fatalf("truncated columnRange sent a follow-up: %d", len(sent))
	}
	stopped := i18n.SharedFormat(i18n.English, "desktop.science.grid.columnRange.truncated", map[string]string{"rows": "100001"})
	shown = rendered()
	flat := strings.Join(strings.Fields(shown), " ")
	profile = g.overview.profile
	if profile == nil || !profile.columnRange.truncated || profile.columnRange.hasEndpoints || profile.columnRange.minimum != 0 ||
		profile.columnRange.maximum != 0 || profile.columnRange.rows != 100001 || profile.minimum != 9 || profile.maximum != 9 ||
		g.Cell(0, 1) != "9" || len(g.page.Rows) != 1 || len(g.request.Filters) != 2 || len(sent) != 2 ||
		stopped == "" || !strings.Contains(flat, strings.Join(strings.Fields(stopped), " ")) || strings.Contains(shown, span) ||
		strings.Contains(shown, pageSpan) || strings.Contains(shown, "-4") || strings.Contains(shown, "should-not-run") ||
		strings.Contains(shown, "secret") || a.project.science.console != "" {
		t.Fatalf("truncated reply kept endpoints or the page maximum:\nrange %+v page max %v\n%s", profile.columnRange, profile.maximum, shown)
	}
	a.receiveScienceFor(a.project, first, full, nil, tab)
	frame()
	shown = rendered()
	if len(sent) != 2 || g.overview.profile.columnRange.hasEndpoints || !g.overview.profile.columnRange.truncated ||
		strings.Contains(shown, "-4") || strings.Contains(shown, span) {
		t.Fatalf("stale columnRange restored endpoints:\n%s", shown)
	}

	click(back)
	click(open)
	click(rangeLabel)
	if len(sent) != 3 {
		t.Fatalf("range without endpoints sent %d requests", len(sent))
	}
	requireRange(sent[2])
	const bareReply = `{"ok":true,"columnRange":{"column":1,"rows":8,"numeric":true,"valid":0,"missing":2,"excluded":2},"output":"should-not-run","table":{"name":"secret","total":3},"objects":[{"name":"secret"}]}`
	var bare datasession.Response
	if err := json.Unmarshal([]byte(bareReply), &bare); err != nil {
		t.Fatal(err)
	}
	if bare.ColumnRange == nil || bare.ColumnRange.Truncated || bare.ColumnRange.Minimum != nil || bare.ColumnRange.Maximum != nil {
		t.Fatalf("columnRange without endpoints = %#v", bare.ColumnRange)
	}
	a.receiveScienceFor(a.project, sent[2], bare, nil, tab)
	frame()
	frame()
	none := i18n.Shared(i18n.English, "desktop.science.grid.columnRange.none")
	shown = rendered()
	profile = g.overview.profile
	if len(sent) != 3 || profile == nil || profile.columnRange.truncated || profile.columnRange.hasEndpoints ||
		!profile.columnRange.known || profile.columnRange.minimum != 0 || profile.columnRange.maximum != 0 ||
		profile.minimum != 9 || profile.maximum != 9 || g.Cell(0, 1) != "9" || len(g.request.Filters) != 2 ||
		none == "" || !strings.Contains(shown, none) || strings.Contains(shown, span) || strings.Contains(shown, pageSpan) ||
		strings.Contains(shown, "-4") || strings.Contains(shown, "should-not-run") || strings.Contains(shown, "secret") {
		t.Fatalf("missing endpoints substituted the page maximum:\nrange %+v page max %v\n%s", profile.columnRange, profile.maximum, shown)
	}
	for _, req := range sent {
		if req.Op != "columnRange" || req.Code != "" || req.Limit != 0 || req.Offset != 0 || req.Query != "" || len(req.Filters) != 0 || req.SortColumn != 0 {
			t.Fatalf("unexpected request %#v", req)
		}
	}
}
