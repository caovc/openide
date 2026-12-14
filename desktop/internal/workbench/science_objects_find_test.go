package workbench

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/uistyle"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

func TestScienceObjectFindBeyondLoadedPage(t *testing.T) {
	items := []datasession.Object{
		{Name: "items", Type: "list", ChildCount: 120},
		{Name: "active", Type: "list", Binding: "active", ChildCount: 1},
	}
	p := &project{}
	p.science.provider = &integrations.SAS
	p.science.objects = items
	v := &p.science.panels.objects
	v.sync(items, false)
	page := make([]datasession.Object, scienceObjectPage)
	for i := range page {
		page[i] = datasession.Object{Name: "item", Type: "integer", Summary: "0"}
	}
	page[1].Name = "tail-early"
	parent := v.rows[0]
	v.pending = parent.key
	v.receive(parent.request("children"), datasession.Response{OK: true, Children: page}, nil)
	v.sync(items, false)
	if parent.item.ChildCount != 120 || v.rows[0].count != scienceObjectPage || v.rows[0].offset != 0 {
		t.Fatalf("loaded page is not the first %d of 120", scienceObjectPage)
	}
	for _, row := range v.rows {
		if row.item != nil && row.item.Name == "净额-tail" {
			t.Fatal("loaded page already contained the name past the page")
		}
	}
	for _, row := range v.rows {
		if len(row.path) == 0 && row.item.Binding == "active" {
			v.selected = row.key
		}
	}

	a := &App{project: p, systemLanguage: i18n.English, now: func() time.Time { return time.Unix(0, 0).UTC() }}
	a.theme, a.colors = lightLook()
	a.text = i18n.For(i18n.English)
	var sent []datasession.Request
	view := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
		a.scienceObjectList(c, p, scienceCatalogColumns{164, 104}, func(req datasession.Request) {
			sent = append(sent, req)
		})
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
	rendered := func() string {
		t.Helper()
		var b strings.Builder
		snap := driver.Snapshot()
		for _, line := range snap.Texts {
			b.WriteString(line.Value)
			b.WriteByte('\n')
		}
		for _, line := range snap.Labels {
			b.WriteString(line.Value)
			b.WriteByte('\n')
		}
		return b.String()
	}
	requireFind := func(req datasession.Request, query string) {
		t.Helper()
		wire, err := json.Marshal(req)
		if err != nil {
			t.Fatal(err)
		}
		var keys map[string]any
		if err := json.Unmarshal(wire, &keys); err != nil {
			t.Fatal(err)
		}
		allowed := map[string]bool{"id": true, "op": true, "name": true, "query": true, "limit": true}
		for key := range keys {
			if !allowed[key] {
				t.Fatalf("objectFind carried %q: %s", key, wire)
			}
		}
		text := string(wire)
		if req.Op != "objectFind" || !req.Silent || req.FindToken == 0 || req.ObjectKey == 0 || req.Code != "" ||
			req.Name != "items" || req.Query != query || req.Limit != scienceObjectPage || req.Offset != 0 ||
			req.Environment != "" || len(req.ObjectPath) != 0 || len(req.Names) != 0 ||
			keys["op"] != "objectFind" || keys["name"] != "items" || keys["query"] != query || keys["limit"] != float64(scienceObjectPage) {
			t.Fatalf("objectFind request = %s", text)
		}
		for _, bad := range []string{`"code"`, `"run"`, `"eval"`, `"render"`, `"knit"`, `"execute"`, `"children"`, `"inspect"`, `"resolveObject"`, `"objectPath"`, `"offset"`, `"names"`, "findToken", "objectKey", "active", "secret", "trap"} {
			if strings.Contains(text, bad) {
				t.Fatalf("objectFind request contains %s: %s", bad, text)
			}
		}
	}

	v.query.SetText("净额")
	frame()
	if len(sent) != 0 || p.science.client != nil {
		t.Fatalf("SAS variables search sent %#v", sent)
	}
	p.science.provider = &integrations.R
	frame()
	if len(sent) != 1 {
		t.Fatalf("search sent %d requests", len(sent))
	}
	requireFind(sent[0], "净额")
	first := sent[0]
	frame()
	if len(sent) != 1 || p.science.client != nil {
		t.Fatalf("redraw sent another request: %d client %v", len(sent), p.science.client != nil)
	}

	const foundReply = `{"ok":true,"objectFind":{"childCount":120,"matched":1,"matches":[{"name":"tail-early","position":2,"summary":"early"},{"name":"净额-tail","position":120,"type":"data.frame","summary":"2 × 2","table":true,"rows":2,"columns":2}]},"objects":[{"name":"secret","type":"character"}],"output":"should-not-run","table":{"name":"secret","total":9},"children":[{"name":"trap"}]}`
	var found datasession.Response
	if err := json.Unmarshal([]byte(foundReply), &found); err != nil {
		t.Fatal(err)
	}
	if found.ObjectFind == nil || found.ObjectFind.ChildCount != 120 || found.ObjectFind.Matched != 1 || found.ObjectFind.Truncated || found.ObjectFind.Matches[1].Position != 120 {
		t.Fatalf("objectFind reply = %#v", found.ObjectFind)
	}
	a.receiveScienceFor(p, first, found, nil, nil)
	frame()
	if len(sent) != 1 || p.science.client != nil || p.science.console != "" || p.science.log != "" || len(a.notifications.list) != 0 || len(p.science.objects) != 2 || p.science.objects[0].Name != "items" || p.science.objects[1].Name != "active" {
		t.Fatalf("objectFind published a page or replaced the catalog: console %q objects %+v notes %+v", p.science.console, p.science.objects, a.notifications.list)
	}
	pathCount := func(path []int) (int, string) {
		t.Helper()
		n, name := 0, ""
		for _, row := range v.rows {
			if slices.Equal(row.path, path) {
				n++
				name = row.item.Name
			}
		}
		return n, name
	}
	if n, name := pathCount([]int{2}); n != 1 || name != "tail-early" {
		t.Fatalf("loaded position 2 = %d %q", n, name)
	}
	if n, name := pathCount([]int{120}); n != 1 || name != "净额-tail" {
		t.Fatalf("name past the page = %d %q", n, name)
	}
	root := v.rows[0]
	if root.item.Name != "items" || root.count != scienceObjectPage || root.offset != 0 || root.item.ChildCount != 120 || v.matches != 1 || !slices.Equal(v.visible(1).path, []int{120}) {
		t.Fatalf("found row replaced the loaded page: %+v matches %d", root, v.matches)
	}
	shown := rendered()
	if !strings.Contains(shown, "净额-tail") || strings.Contains(shown, "should-not-run") || strings.Contains(shown, "secret") || strings.Contains(shown, "trap") {
		t.Fatalf("tree did not show only the found name: %s", shown)
	}
	for _, row := range v.rows {
		if row.item.Name == "trap" || row.item.Name == "secret" {
			t.Fatalf("extra reply became a row: %+v", row.item)
		}
	}

	v.query.SetText("tail-beyond")
	frame()
	if len(sent) != 2 {
		t.Fatalf("second search sent %d requests", len(sent))
	}
	requireFind(sent[1], "tail-beyond")
	if sent[1].FindToken == first.FindToken {
		t.Fatal("second objectFind reused the first token")
	}
	a.receiveScienceFor(p, first, found, nil, nil)
	if n, _ := pathCount([]int{120}); n != 0 || v.findTruncated {
		t.Fatal("stale objectFind restored the previous name")
	}
	const cappedReply = `{"ok":true,"objectFind":{"childCount":100001,"matched":0,"truncated":true,"more":true,"mean":16.6667,"matches":[{"name":"tail-beyond","position":100001,"summary":"invented"}]},"objects":[{"name":"secret","type":"character"}],"output":"should-not-run","children":[{"name":"trap"}]}`
	var capped datasession.Response
	if err := json.Unmarshal([]byte(cappedReply), &capped); err != nil {
		t.Fatal(err)
	}
	if capped.ObjectFind == nil || !capped.ObjectFind.Truncated || !capped.ObjectFind.More || capped.ObjectFind.ChildCount != 100001 || capped.ObjectFind.Matched != 0 || capped.ObjectFind.Matches[0].Position != 100001 {
		t.Fatalf("capped objectFind = %#v", capped.ObjectFind)
	}
	a.receiveScienceFor(p, sent[1], capped, nil, nil)
	frame()
	frame()
	if len(sent) != 2 || p.science.client != nil {
		t.Fatalf("truncated objectFind sent a follow-up: %d", len(sent))
	}
	nextLabel := i18n.Shared(a.language(), "desktop.science.objects.findNext")
	if nextLabel == "" {
		t.Fatal("missing next-page label")
	}
	for _, hit := range driver.Snapshot().Hits {
		if !hit.IsLabel && hit.Label == nextLabel {
			t.Fatal("truncated objectFind offered another page")
		}
	}
	notice := i18n.SharedFormat(a.language(), "desktop.science.objects.findTruncated", map[string]string{"total": "100001"})
	shown = rendered()
	if notice == "" || !strings.Contains(notice, "100001") || !strings.Contains(shown, notice) || strings.Contains(shown, "invented") || strings.Contains(shown, "16.6667") || strings.Contains(shown, "should-not-run") {
		t.Fatalf("truncated search invented a later name: notice %q\n%s", notice, shown)
	}
	for _, row := range v.rows {
		if row.found || row.item.Name == "tail-beyond" || row.item.Name == "净额-tail" || row.item.Position > scienceObjectFindLimit {
			t.Fatalf("name past the session cap was kept: %+v", row.item)
		}
	}
	if root = v.rows[0]; root.count != scienceObjectPage || root.offset != 0 || len(p.science.objects) != 2 || p.science.console != "" {
		t.Fatalf("truncated reply replaced the loaded page: %+v", root)
	}
	for _, req := range sent {
		if req.Op != "objectFind" || req.Code != "" || req.Limit != scienceObjectPage || req.Limit > scienceObjectFindLimit {
			t.Fatalf("unexpected request %#v", req)
		}
	}
}

func TestScienceObjectFindTypeAndSummaryPages(t *testing.T) {
	items := []datasession.Object{
		{Name: "items", Type: "list", ChildCount: 120},
	}
	p := &project{}
	p.science.provider = &integrations.R
	p.science.objects = items
	v := &p.science.panels.objects
	v.sync(items, false)
	page := make([]datasession.Object, scienceObjectPage)
	for i := range page {
		page[i] = datasession.Object{Name: "item", Type: "integer", Summary: "0"}
	}
	parent := v.rows[0]
	v.pending = parent.key
	v.receive(parent.request("children"), datasession.Response{OK: true, Children: page}, nil)
	v.sync(items, false)
	if parent.item.ChildCount != 120 || v.rows[0].count != scienceObjectPage || v.rows[0].offset != 0 {
		t.Fatalf("loaded page is not the first %d of 120", scienceObjectPage)
	}

	a := &App{project: p, systemLanguage: i18n.English, now: func() time.Time { return time.Unix(0, 0).UTC() }}
	a.theme, a.colors = lightLook()
	a.text = i18n.For(i18n.English)
	var sent []datasession.Request
	view := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
		a.scienceObjectList(c, p, scienceCatalogColumns{164, 104}, func(req datasession.Request) {
			sent = append(sent, req)
		})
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
	shown := func(name string) bool {
		t.Helper()
		for _, row := range v.rows {
			if row.item != nil && row.item.Name == name {
				return true
			}
		}
		return false
	}
	nextLabel := i18n.Shared(a.language(), "desktop.science.objects.findNext")
	if nextLabel == "" {
		t.Fatal("missing next-page label")
	}
	nextShown := func() bool {
		t.Helper()
		n := 0
		for _, hit := range driver.Snapshot().Hits {
			if !hit.IsLabel && !hit.Disabled && hit.Label == nextLabel && hit.Bounds.Width > 0 && hit.Bounds.Height > 0 {
				n++
			}
		}
		return n == 1
	}
	clickNext := func() {
		t.Helper()
		for _, hit := range driver.Snapshot().Hits {
			if hit.IsLabel || hit.Disabled || hit.Label != nextLabel || hit.Bounds.Width <= 0 || hit.Bounds.Height <= 0 {
				continue
			}
			if err := driver.Click(hit.Bounds.X+hit.Bounds.Width/2, hit.Bounds.Y+hit.Bounds.Height/2); err != nil {
				t.Fatal(err)
			}
			if err := driver.Pump(); err != nil {
				t.Fatal(err)
			}
			return
		}
		t.Fatalf("missing next-page control %q", nextLabel)
	}
	requireFind := func(req datasession.Request, query string, offset int) {
		t.Helper()
		wire, err := json.Marshal(req)
		if err != nil {
			t.Fatal(err)
		}
		var keys map[string]any
		if err := json.Unmarshal(wire, &keys); err != nil {
			t.Fatal(err)
		}
		allowed := map[string]bool{"id": true, "op": true, "name": true, "query": true, "limit": true}
		if offset > 0 {
			allowed["offset"] = true
		}
		for key := range keys {
			if !allowed[key] {
				t.Fatalf("objectFind carried %q: %s", key, wire)
			}
		}
		text := string(wire)
		if req.Op != "objectFind" || !req.Silent || req.FindToken == 0 || req.ObjectKey == 0 || req.Code != "" ||
			req.Name != "items" || req.Query != query || req.Limit != scienceObjectPage || req.Offset != offset ||
			req.Environment != "" || len(req.ObjectPath) != 0 || len(req.Names) != 0 ||
			keys["op"] != "objectFind" || keys["name"] != "items" || keys["query"] != query || keys["limit"] != float64(scienceObjectPage) {
			t.Fatalf("objectFind request = %s", text)
		}
		if offset == 0 {
			if _, ok := keys["offset"]; ok || strings.Contains(text, `"offset"`) {
				t.Fatalf("first page carried an offset: %s", text)
			}
		} else if keys["offset"] != float64(offset) {
			t.Fatalf("next page offset = %s", text)
		}
		for _, bad := range []string{`"code"`, `"run"`, `"eval"`, `"render"`, `"knit"`, `"execute"`, `"children"`, `"inspect"`, `"resolveObject"`, `"objectPath"`, `"names"`, "findToken", "objectKey", "secret", "trap"} {
			if strings.Contains(text, bad) {
				t.Fatalf("objectFind request contains %s: %s", bad, text)
			}
		}
	}
	decode := func(resp datasession.Response) datasession.Response {
		t.Helper()
		raw, err := json.Marshal(resp)
		if err != nil {
			t.Fatal(err)
		}
		var out datasession.Response
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	noise := datasession.Response{
		OK:       true,
		Objects:  []datasession.Object{{Name: "secret", Type: "character"}},
		Output:   "should-not-run",
		Children: []datasession.Object{{Name: "trap"}},
	}
	reply := func(find datasession.ObjectFind) datasession.Response {
		t.Helper()
		noise.ObjectFind = &find
		return decode(noise)
	}
	quiet := func(want int) {
		t.Helper()
		frame()
		if len(sent) != want || p.science.client != nil || p.science.console != "" || len(p.science.objects) != 1 || p.science.objects[0].Name != "items" {
			t.Fatalf("follow-up or published reply: sent %d console %q objects %+v", len(sent), p.science.console, p.science.objects)
		}
		root := v.rows[0]
		if root.count != scienceObjectPage || root.offset != 0 || root.item.ChildCount != 120 {
			t.Fatalf("objectFind replaced the loaded page: %+v", root)
		}
		if shown("trap") || shown("secret") {
			t.Fatal("extra reply became a row")
		}
	}

	if shown("keep") || shown("int-past") {
		t.Fatal("loaded page already contained a match past the page")
	}
	v.query.SetText("DATA.FRAME")
	frame()
	if len(sent) != 1 {
		t.Fatalf("type search sent %d requests", len(sent))
	}
	requireFind(sent[0], "DATA.FRAME", 0)
	quiet(1)
	if nextShown() {
		t.Fatal("type search offered a page before the reply")
	}
	typeReply := reply(datasession.ObjectFind{
		ChildCount: 120,
		Matched:    1,
		Matches:    []datasession.Object{{Name: "keep", Position: 80, Type: "data.frame", Summary: "2 \u00d7 2", Table: true, Rows: 2, Columns: 2}},
	})
	if typeReply.ObjectFind == nil || typeReply.ObjectFind.More || typeReply.ObjectFind.Matches[0].Position != 80 {
		t.Fatalf("type reply = %#v", typeReply.ObjectFind)
	}
	a.receiveScienceFor(p, sent[0], typeReply, nil, nil)
	quiet(1)
	if !shown("keep") || nextShown() {
		t.Fatal("type reply without more sent a page or hid keep")
	}

	v.query.SetText("integer")
	frame()
	if len(sent) != 2 {
		t.Fatalf("integer search sent %d requests", len(sent))
	}
	requireFind(sent[1], "integer", 0)
	if sent[1].FindToken == sent[0].FindToken {
		t.Fatal("integer search reused the type token")
	}
	if shown("keep") || shown("int-past") {
		t.Fatal("changing the query kept the previous match")
	}
	hits := make([]datasession.Object, scienceObjectPage)
	for i := range hits {
		hits[i] = datasession.Object{Name: "item", Type: "integer", Summary: "0", Position: i + 1}
	}
	integerReply := reply(datasession.ObjectFind{ChildCount: 120, Matched: 77, More: true, Matches: hits})
	if !integerReply.ObjectFind.More || len(integerReply.ObjectFind.Matches) != scienceObjectPage {
		t.Fatalf("integer reply = %#v", integerReply.ObjectFind)
	}
	a.receiveScienceFor(p, sent[1], integerReply, nil, nil)
	quiet(2)
	if !nextShown() || shown("int-past") {
		t.Fatal("more did not offer the next page, or a loaded child was treated as the next page")
	}
	clickNext()
	if len(sent) != 3 {
		t.Fatalf("next page sent %d requests", len(sent))
	}
	requireFind(sent[2], "integer", scienceObjectPage)
	if sent[2].FindToken == sent[1].FindToken {
		t.Fatal("next page reused the first integer token")
	}
	frame()
	if len(sent) != 3 {
		t.Fatalf("next page sent a follow-up before its reply: %d", len(sent))
	}
	nextReply := reply(datasession.ObjectFind{
		ChildCount: 120,
		Matched:    77,
		Matches:    []datasession.Object{{Name: "int-past", Position: 77, Type: "integer", Summary: "0"}},
	})
	if nextReply.ObjectFind.More {
		t.Fatal("next reply unexpectedly set more")
	}
	a.receiveScienceFor(p, sent[2], nextReply, nil, nil)
	quiet(3)
	if !shown("int-past") || nextShown() {
		t.Fatal("reply without more hid the match or offered another page")
	}

	const summary = "2 \u00d7 2"
	v.query.SetText(summary)
	frame()
	if len(sent) != 4 {
		t.Fatalf("summary search sent %d requests", len(sent))
	}
	requireFind(sent[3], summary, 0)
	if sent[3].FindToken == sent[2].FindToken {
		t.Fatal("summary search reused the next-page token")
	}
	a.receiveScienceFor(p, sent[2], nextReply, nil, nil)
	if shown("int-past") {
		t.Fatal("stale objectFind page restored a match after the query changed")
	}
	summaryReply := reply(datasession.ObjectFind{
		ChildCount: 120,
		Matched:    1,
		Matches:    []datasession.Object{{Name: "keep", Position: 80, Type: "data.frame", Summary: summary, Table: true}},
	})
	a.receiveScienceFor(p, sent[3], summaryReply, nil, nil)
	quiet(4)
	if !shown("keep") || shown("int-past") || nextShown() {
		t.Fatal("summary reply without more did not replace the previous page")
	}
	for _, req := range sent {
		if req.Op != "objectFind" || req.Code != "" || req.Limit != scienceObjectPage {
			t.Fatalf("unexpected request %#v", req)
		}
	}
}
