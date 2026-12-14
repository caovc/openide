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
