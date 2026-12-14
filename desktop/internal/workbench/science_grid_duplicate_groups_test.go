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

func TestScienceGridDuplicateGroupsCopy(t *testing.T) {
	for _, lang := range []i18n.Language{i18n.English, i18n.Chinese} {
		summary := duplicateSummaryLine(lang, 2, 3, 5)
		rows := duplicateRowsLine(lang, []int{2, 9, 10})
		other := duplicateRowsLine(lang, []int{6, 11})
		noteOnly := duplicateRowsLine(lang, []int{5, 6, 11})
		off := duplicateOffPageLine(lang, &datasession.Table{
			TotalColumns: 6, ColumnOffset: 2, Columns: []datasession.Column{{Name: "score"}},
		}, []int{1, 2, 3, 4, 5, 6})
		wide := &datasession.Table{TotalColumns: 20, Columns: []datasession.Column{{Name: "id"}}}
		many := duplicateOffPageLine(lang, wide, duplicateKeyColumns(wide))
		stopped := duplicateStoppedLine(lang, 100001)
		pairs := duplicateStoppedLine(lang, 514)
		help := i18n.Shared(lang, "desktop.science.grid.duplicates.help")
		if summary == "" || rows == "" || other == "" || off == "" || many == "" || stopped == "" || pairs == "" || help == "" ||
			strings.Contains(summary, "{") || strings.Contains(rows, "{") || strings.Contains(off, "{") ||
			strings.Contains(many, "{") || strings.Contains(stopped, "{") || strings.Contains(help, "{") ||
			!strings.Contains(summary, "2") || !strings.Contains(summary, "3") || !strings.Contains(summary, "5") ||
			!strings.Contains(rows, "2") || !strings.Contains(rows, "9") || !strings.Contains(rows, "10") ||
			!strings.Contains(other, "6") || !strings.Contains(other, "11") ||
			!strings.Contains(off, "4") || strings.Contains(off, "3") ||
			!strings.Contains(many, "19") || !strings.Contains(many, "2") ||
			!strings.Contains(stopped, "100001") || strings.Contains(stopped, "2, 9, 10") ||
			!strings.Contains(pairs, "514") || noteOnly == rows {
			t.Fatalf("%v duplicate copy summary %q rows %q off %q many %q stopped %q", lang, summary, rows, off, many, stopped)
		}
	}
}

func TestScienceGridDuplicateGroupsTruncatedKeepsNoList(t *testing.T) {
	accept := func(payload string) *gridDuplicateScan {
		t.Helper()
		scan := &gridDuplicateScan{token: 7, keys: []int{1, 2, 3, 4, 5, 6}}
		var reply datasession.Response
		if err := json.Unmarshal([]byte(payload), &reply); err != nil {
			t.Fatal(err)
		}
		req := datasession.Request{Op: "duplicateGroups", DuplicateToken: 7, Name: "jb_dup"}
		if !scan.accept(req, reply) {
			t.Fatal("duplicate groups reply was ignored")
		}
		return scan
	}
	const pairs = `{"ok":true,"duplicateGroups":{"rows":514,"truncated":true,"groups":257,"extra":257,"involved":514,"duplicates":[{"rows":[1,2]}]}}`
	scan := accept(pairs)
	if !scan.truncated || scan.rows != 514 || scan.hasCounts || scan.lists != nil || scan.groups != 0 || scan.extra != 0 || scan.involved != 0 {
		t.Fatalf("257 groups kept a list: %+v", scan)
	}
	const over = `{"ok":true,"duplicateGroups":{"rows":100001,"truncated":true,"groups":2,"extra":3,"involved":5,"duplicates":[{"rows":[2,9,10]},{"rows":[6,11]}]}}`
	scan = accept(over)
	if !scan.truncated || scan.rows != 100001 || scan.hasCounts || scan.lists != nil || scan.groups != 0 {
		t.Fatalf("100001 rows kept a list: %+v", scan)
	}
	const partial = `{"ok":true,"duplicateGroups":{"rows":11,"columns":6,"groups":2}}`
	scan = accept(partial)
	if scan.truncated || scan.hasCounts || scan.lists != nil || scan.groups != 0 || scan.failed {
		t.Fatalf("partial reply invented counts: %+v", scan)
	}
}

func TestScienceGridDuplicateGroupsBeyondLoadedPage(t *testing.T) {
	score := "100"
	page := &datasession.Table{
		Name: "jb_dup", Total: 11, TotalColumns: 6, ColumnOffset: 2,
		Columns: []datasession.Column{{Name: "score", Type: "numeric", Label: "评分"}},
		Rows:    [][]*string{{&score}},
	}
	a, tab := openScoreGrid(page, datasession.Request{
		Op: "table", Name: "jb_dup", Limit: 1, Offset: 0, ColumnOffset: 2, ColumnLimit: 1,
		SortColumn: 3, Descending: true, Query: "East",
		Filters: []datasession.Filter{{Column: 31, Op: "eq", Value: "A"}},
		Code:    `injected <- "secret-code"`,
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
	requireGroups := func(req datasession.Request) {
		t.Helper()
		wire, err := json.Marshal(req)
		if err != nil {
			t.Fatal(err)
		}
		var keys map[string]any
		if err := json.Unmarshal(wire, &keys); err != nil {
			t.Fatal(err)
		}
		allowed := map[string]bool{"id": true, "op": true, "name": true, "keyColumns": true, "stableOnly": true}
		for key := range keys {
			if !allowed[key] {
				t.Fatalf("duplicateGroups carried %q: %s", key, wire)
			}
		}
		text := string(wire)
		wantKeys := []int{1, 2, 3, 4, 5, 6}
		if req.Op != "duplicateGroups" || !req.Silent || !req.StableOnly || req.DuplicateToken == 0 || req.Code != "" ||
			req.Name != "jb_dup" || len(req.KeyColumns) != len(wantKeys) || req.Limit != 0 || req.Offset != 0 ||
			req.ColumnOffset != 0 || req.ColumnLimit != 0 || req.SortColumn != 0 || req.Descending ||
			req.PreviewID != "" || req.Query != "" || len(req.Filters) != 0 || len(req.SortKeys) != 0 ||
			len(req.ObjectPath) != 0 || req.Environment != "" || keys["op"] != "duplicateGroups" ||
			keys["name"] != "jb_dup" || keys["stableOnly"] != true {
			t.Fatalf("duplicateGroups request = %s", text)
		}
		for i, key := range wantKeys {
			if req.KeyColumns[i] != key {
				t.Fatalf("key columns = %v", req.KeyColumns)
			}
		}
		for _, bad := range []string{`"code"`, `"run"`, `"eval"`, `"render"`, `"knit"`, `"execute"`, `"limit"`, `"offset"`, `"columnOffset"`, `"columnLimit"`, `"sortColumn"`, `"descending"`, `"query"`, `"filters"`, `"profileColumn"`, `"rangeColumn"`, "duplicateToken", "secret-code", "East", "injected"} {
			if strings.Contains(text, bad) {
				t.Fatalf("duplicateGroups request contains %s: %s", bad, text)
			}
		}
	}

	frame()
	open := i18n.Shared(i18n.English, "desktop.science.grid.duplicates.open")
	back := i18n.Shared(i18n.English, "desktop.science.grid.profile.back")
	click(i18n.Shared(i18n.English, "desktop.science.grid.overview"))
	click(open)
	frame()
	if len(sent) != 0 || g.overview.duplicateOpen {
		t.Fatalf("SAS duplicate groups sent %#v open %v", sent, g.overview.duplicateOpen)
	}
	a.project.science.provider = &integrations.R
	frame()
	if !a.duplicateGroupsReady(g, false) {
		t.Fatalf("duplicate groups not ready provider %v client %v columns %d stale %v", a.project.science.active(), a.project.science.client != nil, g.page.TotalColumns, g.stale)
	}
	click(open)
	if len(sent) != 1 {
		t.Fatalf("duplicate groups sent %d open %v\n%s", len(sent), g.overview.duplicateOpen, rendered())
	}
	requireGroups(sent[0])
	first := sent[0]
	frame()
	if len(sent) != 1 || a.project.science.client != client {
		t.Fatalf("redraw sent another duplicateGroups: %d", len(sent))
	}
	if g.request.Limit != 1 || g.request.Offset != 0 || g.request.SortColumn != 3 || !g.request.Descending ||
		g.request.ColumnOffset != 2 || g.request.Query != "East" || len(g.request.Filters) != 1 ||
		g.request.Code == "" || len(g.page.Rows) != 1 || g.page.Total != 11 || g.page.TotalColumns != 6 ||
		g.page.ColumnOffset != 2 || len(g.page.Columns) != 1 || g.page.Rows[0][0] == nil || *g.page.Rows[0][0] != "100" {
		t.Fatalf("duplicateGroups rewrote the page request: %+v rows %d", g.request, len(g.page.Rows))
	}

	const fullReply = `{"ok":true,"duplicateGroups":{"rows":11,"columns":6,"groups":2,"extra":3,"involved":5,"duplicates":[{"rows":[2,9,10]},{"rows":[6,11]}]},"output":"should-not-run","table":{"name":"secret","total":9},"objects":[{"name":"secret","type":"character"}]}`
	var full datasession.Response
	if err := json.Unmarshal([]byte(fullReply), &full); err != nil {
		t.Fatal(err)
	}
	if full.DuplicateGroups == nil || full.DuplicateGroups.Rows != 11 || full.DuplicateGroups.Truncated ||
		full.DuplicateGroups.Groups == nil || *full.DuplicateGroups.Groups != 2 ||
		full.DuplicateGroups.Extra == nil || *full.DuplicateGroups.Extra != 3 ||
		full.DuplicateGroups.Involved == nil || *full.DuplicateGroups.Involved != 5 ||
		len(full.DuplicateGroups.Duplicates) != 2 || len(full.DuplicateGroups.Duplicates[0].Rows) != 3 {
		t.Fatalf("duplicateGroups reply = %#v", full.DuplicateGroups)
	}
	a.receiveScienceFor(a.project, first, full, nil, tab)
	frame()
	summary := duplicateSummaryLine(i18n.English, 2, 3, 5)
	firstGroup := duplicateRowsLine(i18n.English, []int{2, 9, 10})
	secondGroup := duplicateRowsLine(i18n.English, []int{6, 11})
	noteOnly := duplicateRowsLine(i18n.English, []int{5, 6, 11})
	off := duplicateOffPageLine(i18n.English, g.page, []int{1, 2, 3, 4, 5, 6})
	shown := rendered()
	scan := g.overview.duplicateScan
	if scan == nil || !scan.answered || scan.truncated || !scan.hasCounts || scan.groups != 2 || scan.extra != 3 ||
		scan.involved != 5 || len(scan.lists) != 2 || scan.rows != 11 || len(sent) != 1 ||
		a.project.science.console != "" || a.project.science.log != "" || len(a.project.science.objects) != 0 ||
		len(a.notifications.list) != 0 || a.project.science.client != client || g.page != tab.page ||
		summary == "" || firstGroup == "" || off == "" || !strings.Contains(off, "4") || strings.Contains(off, "3") ||
		!strings.Contains(shown, summary) || !strings.Contains(shown, firstGroup) || !strings.Contains(shown, secondGroup) ||
		!strings.Contains(shown, off) || strings.Contains(shown, noteOnly) || strings.Contains(shown, "should-not-run") ||
		strings.Contains(shown, "secret") || strings.Contains(shown, "secret-code") {
		t.Fatalf("one-row page hid the whole-table groups:\nscan %+v lists %v\n%s", scan, scanLists(scan), shown)
	}

	click(back)
	frame()
	click(open)
	frame()
	if len(sent) != 2 {
		t.Fatalf("reopened duplicate groups sent %d requests", len(sent))
	}
	requireGroups(sent[1])
	if sent[1].DuplicateToken == first.DuplicateToken {
		t.Fatal("second duplicateGroups reused the first token")
	}
	const cappedReply = `{"ok":true,"duplicateGroups":{"rows":100001,"truncated":true,"columns":6,"groups":2,"extra":3,"involved":5,"duplicates":[{"rows":[2,9,10]},{"rows":[6,11]}]},"output":"should-not-run","table":{"name":"secret","total":9},"objects":[{"name":"secret"}]}`
	var capped datasession.Response
	if err := json.Unmarshal([]byte(cappedReply), &capped); err != nil {
		t.Fatal(err)
	}
	if capped.DuplicateGroups == nil || !capped.DuplicateGroups.Truncated || capped.DuplicateGroups.Rows != 100001 ||
		capped.DuplicateGroups.Groups == nil || *capped.DuplicateGroups.Groups != 2 || len(capped.DuplicateGroups.Duplicates) != 2 {
		t.Fatalf("truncated duplicateGroups = %#v", capped.DuplicateGroups)
	}
	a.receiveScienceFor(a.project, sent[1], capped, nil, tab)
	frame()
	frame()
	if len(sent) != 2 || a.project.science.client != client {
		t.Fatalf("truncated duplicateGroups sent a follow-up: %d", len(sent))
	}
	stopped := duplicateStoppedLine(i18n.English, 100001)
	shown = rendered()
	scan = g.overview.duplicateScan
	if scan == nil || !scan.truncated || scan.hasCounts || scan.lists != nil || scan.groups != 0 || scan.rows != 100001 ||
		len(g.page.Rows) != 1 || g.page.Total != 11 || len(sent) != 2 || stopped == "" ||
		!strings.Contains(shown, stopped) || strings.Contains(shown, summary) || strings.Contains(shown, firstGroup) ||
		strings.Contains(shown, secondGroup) || strings.Contains(shown, off) || strings.Contains(shown, noteOnly) ||
		strings.Contains(shown, "should-not-run") || strings.Contains(shown, "secret") || a.project.science.console != "" {
		t.Fatalf("truncated reply kept a group list:\nscan %+v\n%s", scan, shown)
	}
	a.receiveScienceFor(a.project, first, full, nil, tab)
	frame()
	shown = rendered()
	if len(sent) != 2 || g.overview.duplicateScan == nil || !g.overview.duplicateScan.truncated ||
		g.overview.duplicateScan.hasCounts || strings.Contains(shown, summary) || strings.Contains(shown, firstGroup) {
		t.Fatalf("stale duplicateGroups restored a group list:\n%s", shown)
	}
	for _, req := range sent {
		if req.Op != "duplicateGroups" || req.Code != "" || req.Limit != 0 || req.Offset != 0 || req.SortColumn != 0 {
			t.Fatalf("unexpected request %#v", req)
		}
	}
}

func TestScienceGridDuplicateGroupsRepeatedRow(t *testing.T) {
	score := "100"
	page := &datasession.Table{
		Name: "jb_dup", Total: 11, TotalColumns: 6, ColumnOffset: 2,
		Columns: []datasession.Column{{Name: "score", Type: "numeric"}},
		Rows:    [][]*string{{&score}},
	}
	a, tab := openScoreGrid(page, datasession.Request{Op: "table", Name: "jb_dup", Limit: 1, SortColumn: 3, Descending: true})
	a.project.science.provider = &integrations.R
	a.project.science.client = new(datasession.Client)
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
		var b strings.Builder
		for _, line := range driver.Snapshot().Texts {
			b.WriteString(line.Value)
			b.WriteByte('\n')
		}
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
		t.Fatalf("missing control %q\n%s", label, b.String())
	}
	frame()
	click(i18n.Shared(i18n.English, "desktop.science.grid.overview"))
	click(i18n.Shared(i18n.English, "desktop.science.grid.duplicates.open"))
	frame()
	if len(sent) != 1 || sent[0].Op != "duplicateGroups" || sent[0].Code != "" {
		t.Fatalf("repeated groups sent %#v", sent)
	}
	const same = `{"ok":true,"duplicateGroups":{"rows":11,"columns":6,"groups":2,"extra":4,"involved":6,"duplicates":[{"rows":[2,9,10]},{"rows":[2,9,10]}]}}`
	var reply datasession.Response
	if err := json.Unmarshal([]byte(same), &reply); err != nil {
		t.Fatal(err)
	}
	a.receiveScienceFor(a.project, sent[0], reply, nil, tab)
	frame()
	line := duplicateRowsLine(i18n.English, []int{2, 9, 10})
	var shown strings.Builder
	for _, text := range driver.Snapshot().Texts {
		shown.WriteString(text.Value)
		shown.WriteByte('\n')
	}
	if strings.Count(shown.String(), line) != 2 || g.overview.duplicateScan == nil || len(g.overview.duplicateScan.lists) != 2 {
		t.Fatalf("repeated group row was collapsed:\n%s", shown.String())
	}
}

func scanLists(scan *gridDuplicateScan) [][]int {
	if scan == nil {
		return nil
	}
	return scan.lists
}
