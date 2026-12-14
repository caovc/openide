package workbench

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/uistyle"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

func columnProfileFenceLine(q1, q3, lower, upper float64, outside int) string {
	return i18n.SharedFormat(i18n.English, "desktop.science.grid.columnProfile.fences", map[string]string{
		"q1": columnProfileMeanText(q1), "q3": columnProfileMeanText(q3),
		"lower": columnProfileMeanText(lower), "upper": columnProfileMeanText(upper),
		"outside": strconv.Itoa(outside),
	})
}

func TestScienceGridColumnProfileBeyondLoadedPage(t *testing.T) {
	for _, lang := range []i18n.Language{i18n.English, i18n.Chinese} {
		matches := i18n.SharedFormat(lang, "desktop.science.grid.columnProfile.matches", map[string]string{
			"rows": "120", "valid": "90", "missing": "30",
		})
		mean := i18n.SharedFormat(lang, "desktop.science.grid.columnProfile.mean", map[string]string{"mean": "16.6667"})
		stopped := i18n.SharedFormat(lang, "desktop.science.grid.columnProfile.truncated", map[string]string{"rows": "100001"})
		fences := i18n.SharedFormat(lang, "desktop.science.grid.columnProfile.fences", map[string]string{
			"q1": "2.75", "q3": "6.25", "lower": "-2.5", "upper": "11.5", "outside": "1",
		})
		outsideWord := "1 outside"
		if lang == i18n.Chinese {
			outsideWord = "越界 1"
		}
		if matches == "" || mean == "" || stopped == "" || fences == "" || strings.Contains(fences, "{") ||
			!strings.Contains(matches, "120") || !strings.Contains(mean, "16.6667") ||
			!strings.Contains(stopped, "100001") || strings.Contains(stopped, "16.6667") ||
			!strings.Contains(fences, "2.75") || !strings.Contains(fences, "6.25") ||
			!strings.Contains(fences, "-2.5") || !strings.Contains(fences, "11.5") ||
			!strings.Contains(fences, outsideWord) {
			t.Fatalf("%v column profile copy matches %q mean %q truncated %q fences %q", lang, matches, mean, stopped, fences)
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
	if full.ColumnProfile == nil || full.ColumnProfile.Rows != 120 || full.ColumnProfile.Mean == nil || full.ColumnProfile.Truncated || *full.ColumnProfile.Valid != 90 || *full.ColumnProfile.Missing != 30 ||
		full.ColumnProfile.Q1 != nil || full.ColumnProfile.Q3 != nil || full.ColumnProfile.LowerFence != nil || full.ColumnProfile.UpperFence != nil || full.ColumnProfile.Outside != nil {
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
		!profile.matched.hasCounts || !profile.matched.hasMean || profile.matched.hasFences || profile.matched.truncated || profile.matched.rows != 120 ||
		profile.matched.valid != 90 || profile.matched.missing != 30 || profile.matched.mean != *full.ColumnProfile.Mean ||
		len(g.page.Rows) != 4 || g.page != tab.page || len(sent) != 1 || a.project.science.console != "" || a.project.science.log != "" ||
		len(a.project.science.objects) != 0 || len(a.notifications.list) != 0 || a.project.science.client != client ||
		matches == "" || meanLine == "" || pageNote == "" || !strings.Contains(shown, matches) || !strings.Contains(shown, meanLine) ||
		!strings.Contains(shown, pageNote) || strings.Contains(shown, "should-not-run") || strings.Contains(shown, "secret") ||
		strings.Contains(shown, columnProfileFenceLine(0, 0, 0, 0, 0)) ||
		strings.Contains(shown, columnProfileFenceLine(profile.q1, profile.q3, profile.lowerFence, profile.upperFence, 0)) {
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
	const cappedReply = `{"ok":true,"columnProfile":{"column":1,"rows":100001,"truncated":true,"mean":16.6667,"valid":90,"missing":30,"minimum":10,"maximum":30,"q1":2.75,"q3":6.25,"lowerFence":-2.5,"upperFence":11.5,"outside":1},"output":"should-not-run","table":{"name":"secret","total":9},"objects":[{"name":"secret"}]}`
	var capped datasession.Response
	if err := json.Unmarshal([]byte(cappedReply), &capped); err != nil {
		t.Fatal(err)
	}
	if capped.ColumnProfile == nil || !capped.ColumnProfile.Truncated || capped.ColumnProfile.Rows != 100001 || capped.ColumnProfile.Mean == nil || *capped.ColumnProfile.Mean != *full.ColumnProfile.Mean ||
		capped.ColumnProfile.Q1 == nil || *capped.ColumnProfile.Q1 != 2.75 || capped.ColumnProfile.Q3 == nil || *capped.ColumnProfile.Q3 != 6.25 ||
		capped.ColumnProfile.LowerFence == nil || *capped.ColumnProfile.LowerFence != -2.5 || capped.ColumnProfile.UpperFence == nil || *capped.ColumnProfile.UpperFence != 11.5 ||
		capped.ColumnProfile.Outside == nil || *capped.ColumnProfile.Outside != 1 {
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
	if profile == nil || !profile.matched.truncated || profile.matched.hasMean || profile.matched.hasCounts || profile.matched.hasFences ||
		profile.matched.q1 != 0 || profile.matched.outside != 0 || profile.matched.rows != 100001 ||
		profile.rows != 4 || profile.mean != 10 || profile.valid != 4 || len(g.page.Rows) != 4 || len(sent) != 2 ||
		stopped == "" || !strings.Contains(flat, strings.Join(strings.Fields(stopped), " ")) || !strings.Contains(shown, pageNote) ||
		strings.Contains(shown, matches) || strings.Contains(shown, meanLine) || strings.Contains(shown, "16.6667") ||
		strings.Contains(shown, "2.75") || strings.Contains(shown, "6.25") || strings.Contains(shown, "-2.5") || strings.Contains(shown, "11.5") ||
		strings.Contains(shown, columnProfileFenceLine(2.75, 6.25, -2.5, 11.5, 1)) ||
		strings.Contains(shown, columnProfileFenceLine(0, 0, 0, 0, 0)) ||
		strings.Contains(shown, "should-not-run") || strings.Contains(shown, "secret") || a.project.science.console != "" {
		t.Fatalf("truncated reply invented a mean:\nmatched %+v page mean %v\n%s", profile.matched, profile.mean, shown)
	}
	a.receiveScienceFor(a.project, first, full, nil, tab)
	frame()
	shown = rendered()
	if len(sent) != 2 || g.overview.profile.matched.hasMean || g.overview.profile.matched.hasFences || !g.overview.profile.matched.truncated ||
		strings.Contains(shown, "16.6667") || strings.Contains(shown, "2.75") || strings.Contains(shown, "11.5") || strings.Contains(shown, matches) {
		t.Fatalf("stale columnProfile restored a mean:\n%s", shown)
	}
	for _, req := range sent {
		if req.Op != "columnProfile" || req.Code != "" || req.Limit != 0 || req.Offset != 0 {
			t.Fatalf("unexpected request %#v", req)
		}
	}
}

// The loaded page is four 10s. Fence figures come from that one columnProfile
// reply. The page keeps its own mean and fences, and outside 7 does not mark
// the loaded 10s. A reply that omits any fence field does not invent zeros.
func TestScienceGridColumnProfileFencesFromReply(t *testing.T) {
	ten := "10"
	rows := make([][]*string, 4)
	for i := range rows {
		rows[i] = []*string{&ten}
	}
	page := &datasession.Table{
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
			len(req.ObjectPath) != 0 || req.Environment != "" {
			t.Fatalf("columnProfile request = %s", text)
		}
		for _, bad := range []string{`"code"`, `"run"`, `"eval"`, `"render"`, `"knit"`, `"execute"`, `"limit"`, `"offset"`, "quantile", "columnToken"} {
			if strings.Contains(text, bad) {
				t.Fatalf("columnProfile request contains %s: %s", bad, text)
			}
		}
	}
	flat := func(text string) string { return strings.Join(strings.Fields(text), " ") }
	pageFences := i18n.SharedFormat(i18n.English, "desktop.science.grid.profile.fences", map[string]string{
		"q1": profileNumberText(10), "q3": profileNumberText(10),
		"lower": profileNumberText(10), "upper": profileNumberText(10),
	})
	histogram := i18n.SharedFormat(i18n.English, "desktop.science.grid.profile.histogram", map[string]string{"count": "4"})
	pageNote := i18n.SharedFormat(i18n.English, "desktop.science.grid.profile.scope", map[string]string{"rows": "4"})
	meanLine := func(mean string) string {
		return i18n.SharedFormat(i18n.English, "desktop.science.grid.columnProfile.mean", map[string]string{"mean": mean})
	}

	frame()
	open := i18n.Shared(i18n.English, "desktop.science.grid.profile.open")
	loaded := gridProfileScopeLabel(i18n.English, gridProfileScopeLoaded)
	click(i18n.Shared(i18n.English, "desktop.science.grid.overview"))
	click(open)
	if len(sent) != 0 || !g.overview.open || g.overview.profile == nil {
		t.Fatalf("SAS summary sent %d requests, overview %v", len(sent), g.overview.open)
	}
	a.project.science.provider = &integrations.R
	click(loaded)
	if len(sent) != 1 {
		t.Fatalf("column summary sent %d requests", len(sent))
	}
	requireProfile(sent[0])
	click(loaded)
	if len(sent) != 1 {
		t.Fatalf("redraw sent another columnProfile: %d", len(sent))
	}
	opened := g.overview.profile
	if opened == nil || opened.mean != 10 || !opened.fences || opened.q1 != 10 || len(opened.bins) == 0 {
		t.Fatalf("page summary before the reply: %+v", opened)
	}
	bins := make([]gridProfileBin, len(opened.bins))
	copy(bins, opened.bins)
	samePage := func(p *gridProfileView) {
		t.Helper()
		if p == nil || p.rows != 4 || p.valid != 4 || p.mean != 10 || !p.fences || p.q1 != 10 || p.q3 != 10 ||
			p.lowerFence != 10 || p.upperFence != 10 || len(p.outside) != 0 || len(p.bins) != len(bins) ||
			g.page != tab.page || len(g.page.Rows) != 4 || g.page.Total != 2000 || !g.overview.open {
			t.Fatalf("reply changed the loaded page summary: %+v rows %d", p, len(g.page.Rows))
		}
		for i := range bins {
			if p.bins[i].label != bins[i].label || p.bins[i].count != bins[i].count || p.bins[i].others != bins[i].others {
				t.Fatalf("histogram changed from %q/%d to %q/%d", bins[i].label, bins[i].count, p.bins[i].label, p.bins[i].count)
			}
		}
		for row := 0; row < 4; row++ {
			if g.outlierCell(row, 1) {
				t.Fatalf("loaded row %d was marked from columnProfile", row)
			}
		}
		for _, marked := range p.marked {
			if marked {
				t.Fatal("columnProfile fences marked a loaded cell")
			}
		}
	}
	accept := func(raw string) (string, *gridProfileView) {
		t.Helper()
		var reply datasession.Response
		if err := json.Unmarshal([]byte(raw), &reply); err != nil {
			t.Fatal(err)
		}
		before := len(sent)
		a.receiveScienceFor(a.project, sent[before-1], reply, nil, tab)
		frame()
		frame()
		if len(sent) != before || a.project.science.client != client || a.project.science.console != "" {
			t.Fatalf("columnProfile reply sent a follow-up: %d console %q", len(sent), a.project.science.console)
		}
		shown := rendered()
		profile := g.overview.profile
		samePage(profile)
		if pageNote == "" || histogram == "" || pageFences == "" ||
			!strings.Contains(flat(shown), flat(pageNote)) || !strings.Contains(flat(shown), flat(histogram)) ||
			!strings.Contains(flat(shown), flat(pageFences)) {
			t.Fatalf("loaded page summary disappeared:\n%s", shown)
		}
		return shown, profile
	}
	reopen := func(want int) {
		t.Helper()
		click(i18n.Shared(i18n.English, "desktop.science.grid.profile.back"))
		click(i18n.Shared(i18n.English, "desktop.science.grid.profile.open"))
		if len(sent) != want {
			t.Fatalf("reopen sent %d requests, want %d", len(sent), want)
		}
		requireProfile(sent[want-1])
	}

	shown, profile := accept(`{"ok":true,"columnProfile":{"column":1,"rows":8,"mode":"numbers","valid":8,"missing":0,"excluded":0,"q1":2.75,"q3":6.25,"lowerFence":-2.5,"upperFence":11.5,"outside":1,"mean":16.6667}}`)
	line := columnProfileFenceLine(2.75, 6.25, -2.5, 11.5, 1)
	matches := i18n.SharedFormat(i18n.English, "desktop.science.grid.columnProfile.matches", map[string]string{
		"rows": "8", "valid": "8", "missing": "0",
	})
	if !profile.matched.hasFences || profile.matched.q1 != 2.75 || profile.matched.q3 != 6.25 ||
		profile.matched.lowerFence != -2.5 || profile.matched.upperFence != 11.5 || profile.matched.outside != 1 ||
		!profile.matched.hasMean || profile.matched.mean == profile.mean ||
		line == "" || !strings.Contains(flat(shown), flat(line)) || !strings.Contains(shown, matches) ||
		!strings.Contains(shown, meanLine(columnProfileMeanText(profile.matched.mean))) {
		t.Fatalf("columnProfile fences were not shown:\nmatched %+v\n%s", profile.matched, shown)
	}

	reopen(2)
	shown, profile = accept(`{"ok":true,"columnProfile":{"column":1,"rows":20,"mode":"numbers","valid":20,"missing":0,"q1":4,"q3":4,"lowerFence":4,"upperFence":4,"outside":7,"mean":20}}`)
	line = columnProfileFenceLine(4, 4, 4, 4, 7)
	if !profile.matched.hasFences || profile.matched.outside != 7 || profile.matched.q1 != 4 ||
		profile.matched.lowerFence != 4 || profile.matched.upperFence != 4 || profile.mean != 10 ||
		profile.matched.mean != 20 || line == "" || !strings.Contains(flat(shown), flat(line)) ||
		strings.Contains(shown, "2.75") || strings.Contains(shown, "11.5") || strings.Contains(shown, "16.6667") ||
		!strings.Contains(shown, meanLine("20")) {
		t.Fatalf("source-column fences changed the page or marked 10:\nmatched %+v page q1 %v\n%s", profile.matched, profile.q1, shown)
	}

	reopen(3)
	shown, profile = accept(`{"ok":true,"columnProfile":{"column":1,"rows":8,"mode":"numbers","valid":5,"missing":3,"q1":1,"q3":3,"lowerFence":-2,"upperFence":6,"outside":0,"mean":3}}`)
	line = columnProfileFenceLine(1, 3, -2, 6, 0)
	if !profile.matched.hasFences || profile.matched.outside != 0 || line == "" || !strings.Contains(flat(shown), flat(line)) ||
		strings.Contains(flat(shown), flat(columnProfileFenceLine(0, 0, 0, 0, 0))) || !strings.Contains(shown, meanLine("3")) {
		t.Fatalf("outside 0 was hidden or replaced with zeros:\nmatched %+v\n%s", profile.matched, shown)
	}

	reopen(4)
	var partial datasession.Response
	const partialReply = `{"ok":true,"columnProfile":{"column":1,"rows":8,"mode":"numbers","valid":8,"missing":0,"mean":16.6667,"q1":2.75,"upperFence":11.5}}`
	if err := json.Unmarshal([]byte(partialReply), &partial); err != nil {
		t.Fatal(err)
	}
	if partial.ColumnProfile == nil || partial.ColumnProfile.Q1 == nil || *partial.ColumnProfile.Q1 != 2.75 ||
		partial.ColumnProfile.UpperFence == nil || *partial.ColumnProfile.UpperFence != 11.5 ||
		partial.ColumnProfile.Q3 != nil || partial.ColumnProfile.LowerFence != nil || partial.ColumnProfile.Outside != nil {
		t.Fatalf("partial fence reply = %#v", partial.ColumnProfile)
	}
	shown, profile = accept(partialReply)
	if profile.matched.hasFences || profile.matched.q1 != 0 || profile.matched.outside != 0 || !profile.matched.hasMean ||
		strings.Contains(shown, "2.75") || strings.Contains(shown, "11.5") ||
		strings.Contains(flat(shown), flat(columnProfileFenceLine(2.75, 0, 0, 11.5, 0))) ||
		strings.Contains(flat(shown), flat(columnProfileFenceLine(0, 0, 0, 0, 0))) ||
		!strings.Contains(shown, meanLine(columnProfileMeanText(profile.matched.mean))) {
		t.Fatalf("partial fence reply invented a line:\nmatched %+v\n%s", profile.matched, shown)
	}
	frame()
	if len(sent) != 4 || g.request.Limit != 100 || g.request.SortColumn != 1 || len(g.page.Rows) != 4 {
		t.Fatalf("fence display changed the page request: sent %d %+v", len(sent), g.request)
	}
	for _, req := range sent {
		requireProfile(req)
	}
}
