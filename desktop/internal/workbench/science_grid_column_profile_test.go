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

func TestScienceGridColumnProfileBeyondLoadedPage(t *testing.T) {
	for _, lang := range []i18n.Language{i18n.English, i18n.Chinese} {
		matches := i18n.SharedFormat(lang, "desktop.science.grid.columnProfile.matches", map[string]string{
			"rows": "120", "valid": "90", "missing": "30",
		})
		mean := i18n.SharedFormat(lang, "desktop.science.grid.columnProfile.mean", map[string]string{"mean": "16.6667"})
		stopped := i18n.SharedFormat(lang, "desktop.science.grid.columnProfile.truncated", map[string]string{"rows": "100001"})
		if matches == "" || mean == "" || stopped == "" || !strings.Contains(matches, "120") || !strings.Contains(mean, "16.6667") ||
			!strings.Contains(stopped, "100001") || strings.Contains(stopped, "16.6667") {
			t.Fatalf("%v column profile copy matches %q mean %q truncated %q", lang, matches, mean, stopped)
		}
	}

	ten := "10"
	rows := make([][]*string, 4)
	for i := range rows {
		rows[i] = []*string{&ten}
	}
	page := &datasession.Table{
		// Above the one-read source summary, so opening statistics does not
		// also fetch a table page. The session count is still the whole column.
		Name: "demo", Total: 2000, TotalColumns: 1,
		Columns: []datasession.Column{{Name: "净 额", Type: "numeric", Label: "Net amount"}},
		Rows:    rows,
	}
	a, tab := openScoreGrid(page, datasession.Request{
		Op: "table", Name: "demo", Limit: 100, Offset: 40, ColumnOffset: 2, ColumnLimit: 1, SortColumn: 1,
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
	requireProfile := func(req datasession.Request) {
		t.Helper()
		wire, err := json.Marshal(req)
		if err != nil {
			t.Fatal(err)
		}
		var keys map[string]any
		if err := json.Unmarshal(wire, &keys); err != nil {
			t.Fatal(err)
		}
		allowed := map[string]bool{"id": true, "op": true, "name": true, "profileColumn": true, "stableOnly": true}
		for key := range keys {
			if !allowed[key] {
				t.Fatalf("columnProfile carried %q: %s", key, wire)
			}
		}
		text := string(wire)
		if req.Op != "columnProfile" || !req.Silent || !req.StableOnly || req.ColumnToken == 0 || req.Code != "" ||
			req.Name != "demo" || req.ProfileColumn != 1 || req.Limit != 0 || req.Offset != 0 || req.ColumnOffset != 0 ||
			req.ColumnLimit != 0 || req.SortColumn != 0 || req.PreviewID != "" || req.Query != "" || len(req.Filters) != 0 ||
			len(req.ObjectPath) != 0 || req.Environment != "" || keys["op"] != "columnProfile" || keys["name"] != "demo" ||
			keys["profileColumn"] != float64(1) || keys["stableOnly"] != true {
			t.Fatalf("columnProfile request = %s", text)
		}
		for _, bad := range []string{`"code"`, `"run"`, `"eval"`, `"render"`, `"knit"`, `"execute"`, `"limit"`, `"offset"`, `"columnOffset"`, `"columnLimit"`, `"sortColumn"`, `"rangeColumn"`, `"columnRange"`, "columnToken", "secret"} {
			if strings.Contains(text, bad) {
				t.Fatalf("columnProfile request contains %s: %s", bad, text)
			}
		}
	}

	frame()
	open := i18n.Shared(i18n.English, "desktop.science.grid.profile.open")
	back := i18n.Shared(i18n.English, "desktop.science.grid.profile.back")
	loaded := gridProfileScopeLabel(i18n.English, gridProfileScopeLoaded)
	click(i18n.Shared(i18n.English, "desktop.science.grid.overview"))
	click(open)
	if len(sent) != 0 || a.project.science.client != client || g.overview.profile == nil {
		t.Fatalf("SAS column summary sent %#v profile %v", sent, g.overview.profile != nil)
	}
	a.project.science.provider = &integrations.R
	click(loaded)
	if len(sent) != 1 {
		t.Fatalf("column summary sent %d requests", len(sent))
	}
	requireProfile(sent[0])
	first := sent[0]
	click(loaded)
	if len(sent) != 1 || a.project.science.client != client {
		t.Fatalf("redraw sent another request: %d", len(sent))
	}
	if g.request.Limit != 100 || g.request.SortColumn != 1 || len(g.page.Rows) != 4 || g.page.Total != 2000 {
		t.Fatalf("columnProfile rewrote the page request: %+v rows %d", g.request, len(g.page.Rows))
	}

	const fullReply = `{"ok":true,"columnProfile":{"column":1,"rows":120,"mode":"numbers","valid":90,"missing":30,"excluded":0,"missingRate":0.25,"minimum":10,"maximum":30,"mean":16.6667},"output":"should-not-run","table":{"name":"secret","total":9},"objects":[{"name":"secret","type":"character"}]}`
	var full datasession.Response
	if err := json.Unmarshal([]byte(fullReply), &full); err != nil {
		t.Fatal(err)
	}
	if full.ColumnProfile == nil || full.ColumnProfile.Rows != 120 || full.ColumnProfile.Mean == nil || full.ColumnProfile.Truncated || *full.ColumnProfile.Valid != 90 || *full.ColumnProfile.Missing != 30 {
		t.Fatalf("columnProfile reply = %#v", full.ColumnProfile)
	}
	meanText := columnProfileMeanText(*full.ColumnProfile.Mean)
	if meanText != "16.6667" {
		t.Fatalf("session mean text = %q", meanText)
	}
	a.receiveScienceFor(a.project, first, full, nil, tab)
	frame()
	matches := i18n.SharedFormat(i18n.English, "desktop.science.grid.columnProfile.matches", map[string]string{
		"rows": "120", "valid": "90", "missing": "30",
	})
	meanLine := i18n.SharedFormat(i18n.English, "desktop.science.grid.columnProfile.mean", map[string]string{"mean": meanText})
	pageNote := i18n.SharedFormat(i18n.English, "desktop.science.grid.profile.scope", map[string]string{"rows": "4"})
	shown := rendered()
	profile := g.overview.profile
	if profile == nil || profile.rows != 4 || profile.valid != 4 || profile.missing != 0 || profile.mean != 10 ||
		!profile.matched.hasCounts || !profile.matched.hasMean || profile.matched.truncated || profile.matched.rows != 120 ||
		profile.matched.valid != 90 || profile.matched.missing != 30 || profile.matched.mean != *full.ColumnProfile.Mean ||
		len(g.page.Rows) != 4 || g.page != tab.page || len(sent) != 1 || a.project.science.console != "" || a.project.science.log != "" ||
		len(a.project.science.objects) != 0 || len(a.notifications.list) != 0 || a.project.science.client != client ||
		matches == "" || meanLine == "" || pageNote == "" || !strings.Contains(shown, matches) || !strings.Contains(shown, meanLine) ||
		!strings.Contains(shown, pageNote) || strings.Contains(shown, "should-not-run") || strings.Contains(shown, "secret") {
		t.Fatalf("full column hidden behind the page:\nprofile %+v matched %+v\n%s", profile.gridColumnProfile, profile.matched, shown)
	}

	click(back)
	click(open)
	if len(sent) != 2 {
		t.Fatalf("reopened summary sent %d requests", len(sent))
	}
	requireProfile(sent[1])
	if sent[1].ColumnToken == first.ColumnToken {
		t.Fatal("second columnProfile reused the first token")
	}
	const cappedReply = `{"ok":true,"columnProfile":{"column":1,"rows":100001,"truncated":true,"mean":16.6667,"valid":90,"missing":30,"minimum":10,"maximum":30},"output":"should-not-run","table":{"name":"secret","total":9},"objects":[{"name":"secret"}]}`
	var capped datasession.Response
	if err := json.Unmarshal([]byte(cappedReply), &capped); err != nil {
		t.Fatal(err)
	}
	if capped.ColumnProfile == nil || !capped.ColumnProfile.Truncated || capped.ColumnProfile.Rows != 100001 || capped.ColumnProfile.Mean == nil || *capped.ColumnProfile.Mean != *full.ColumnProfile.Mean {
		t.Fatalf("truncated columnProfile = %#v", capped.ColumnProfile)
	}
	a.receiveScienceFor(a.project, sent[1], capped, nil, tab)
	frame()
	frame()
	if len(sent) != 2 || a.project.science.client != client {
		t.Fatalf("truncated columnProfile sent a follow-up: %d", len(sent))
	}
	stopped := i18n.SharedFormat(i18n.English, "desktop.science.grid.columnProfile.truncated", map[string]string{"rows": "100001"})
	shown = rendered()
	flat := strings.Join(strings.Fields(shown), " ")
	profile = g.overview.profile
	if profile == nil || !profile.matched.truncated || profile.matched.hasMean || profile.matched.hasCounts || profile.matched.rows != 100001 ||
		profile.rows != 4 || profile.mean != 10 || profile.valid != 4 || len(g.page.Rows) != 4 || len(sent) != 2 ||
		stopped == "" || !strings.Contains(flat, strings.Join(strings.Fields(stopped), " ")) || !strings.Contains(shown, pageNote) ||
		strings.Contains(shown, matches) || strings.Contains(shown, meanLine) || strings.Contains(shown, "16.6667") ||
		strings.Contains(shown, "should-not-run") || strings.Contains(shown, "secret") || a.project.science.console != "" {
		t.Fatalf("truncated reply invented a mean:\nmatched %+v page mean %v\n%s", profile.matched, profile.mean, shown)
	}
	a.receiveScienceFor(a.project, first, full, nil, tab)
	frame()
	shown = rendered()
	if len(sent) != 2 || g.overview.profile.matched.hasMean || !g.overview.profile.matched.truncated || strings.Contains(shown, "16.6667") || strings.Contains(shown, matches) {
		t.Fatalf("stale columnProfile restored a mean:\n%s", shown)
	}
	for _, req := range sent {
		if req.Op != "columnProfile" || req.Code != "" || req.Limit != 0 || req.Offset != 0 {
			t.Fatalf("unexpected request %#v", req)
		}
	}
}
