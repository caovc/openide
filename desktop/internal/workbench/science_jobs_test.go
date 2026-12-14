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
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestScienceJobProgressAndRerun(t *testing.T) {
	p := &project{}
	p.science.provider = &integrations.SAS
	p.science.objects = []datasession.Object{{Name: "demo", Type: "data.frame", Summary: "120 × 1"}}
	p.science.jobs.current = &datasession.ScienceJob{
		ID: 3, Name: "tick", State: "finished", Path: "tick.R", Log: "secret-log-token",
	}
	p.science.panels.pending = datasession.Request{Op: "execute", Code: "print(1)", Name: "secret-object"}
	a := &App{project: p, systemLanguage: i18n.English, now: func() time.Time { return time.Unix(0, 0).UTC() }}
	a.theme, a.colors = lightLook()

	var sent []datasession.Request
	view := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
		a.scienceJobBar(c, p, func(req datasession.Request) { sent = append(sent, req) })
	}})
	driver, err := app.NewDriver(ui.Configure(view, app.Config{Width: 720, Height: 160}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	paint := func() {
		t.Helper()
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
	}
	pump := func() {
		t.Helper()
		if err := driver.Pump(); err != nil {
			t.Fatal(err)
		}
	}
	find := func(label string) (gfx.Hit, bool) {
		t.Helper()
		hits := driver.Snapshot().Hits
		for i := len(hits) - 1; i >= 0; i-- {
			if hit := hits[i]; hit.Label == label && hit.Bounds.Width > 0 && hit.Bounds.Height > 0 {
				return hit, true
			}
		}
		return gfx.Hit{}, false
	}
	shown := func(want string) bool {
		t.Helper()
		for _, line := range driver.Snapshot().Texts {
			if line.Value == want {
				return true
			}
		}
		return false
	}
	rendered := func() string {
		t.Helper()
		var b strings.Builder
		for _, line := range driver.Snapshot().Texts {
			b.WriteString(line.Value)
			b.WriteByte('\n')
		}
		return b.String()
	}
	click := func(label string) {
		t.Helper()
		hit, ok := find(label)
		if !ok || hit.Disabled {
			t.Fatalf("control %q missing or disabled", label)
		}
		if err := driver.Click(center(hit.Bounds).X, center(hit.Bounds).Y); err != nil {
			t.Fatal(err)
		}
		pump()
	}
	progress := func(percent string) string {
		return i18n.SharedFormat(a.language(), "desktop.science.job.progress", map[string]string{"percent": percent})
	}
	none := i18n.Shared(a.language(), "desktop.science.job.noProgress")
	refresh := i18n.Shared(a.language(), "desktop.science.job.refresh")
	rerun := i18n.Shared(a.language(), "desktop.science.job.rerun")
	running := i18n.Shared(a.language(), "desktop.science.job.running")
	finished := i18n.Shared(a.language(), "desktop.science.job.finished")

	paint()
	if _, ok := find(rerun); ok {
		t.Fatal("SAS console offered an R job rerun")
	}
	p.science.provider = &integrations.R
	paint()
	if shown(progress("0")) || shown(progress("40")) || !shown(none) || strings.Contains(rendered(), "secret-log-token") || strings.Contains(rendered(), "secret-object") {
		t.Fatalf("missing progress was invented or the log was shown: %s", rendered())
	}
	click(refresh)
	if len(sent) != 1 {
		t.Fatalf("status sent %d requests", len(sent))
	}
	status := sent[0]
	wire, err := json.Marshal(status)
	if err != nil {
		t.Fatal(err)
	}
	text := string(wire)
	if status.Op != "jobStatus" || !status.Silent || status.Job != 3 || status.JobToken == 0 || status.Code != "" ||
		status.Name != "" || len(status.Names) != 0 || len(status.ObjectPath) != 0 || status.Environment != "" ||
		!strings.Contains(text, `"op":"jobStatus"`) || !strings.Contains(text, `"job":3`) ||
		strings.Contains(text, `"code"`) || strings.Contains(text, "import") || strings.Contains(text, "print(1)") ||
		strings.Contains(text, "secret") || strings.Contains(text, "jobToken") || strings.Contains(text, `"path"`) ||
		strings.Contains(text, `"op":"table"`) || strings.Contains(text, "execute") {
		t.Fatalf("status request would run or copy objects: %s", text)
	}

	var reported datasession.Response
	if err := json.Unmarshal([]byte(`{"ok":true,"job":{"id":3,"name":"tick","state":"finished","path":"tick.R","progress":40,"log":"secret-log-token"},"objects":[{"name":"secret","type":"character"}],"table":{"name":"secret","total":9},"output":"should-not-run"}`), &reported); err != nil {
		t.Fatal(err)
	}
	if reported.Job == nil || reported.Job.Progress == nil || *reported.Job.Progress != 40 {
		t.Fatalf("status percent = %#v", reported.Job)
	}
	a.receiveScienceFor(p, status, reported, nil, nil)
	paint()
	if !shown(progress("40")) || !shown(finished) || shown(none) || !strings.Contains(rendered(), "secret-log-token") || p.science.console != "" || len(p.science.objects) != 1 || p.science.objects[0].Name != "demo" || p.science.jobs.current.ID != 3 || p.science.jobs.current.Progress == nil || *p.science.jobs.current.Progress != 40 {
		t.Fatalf("status did not stay on the job percent: %s objects %+v", rendered(), p.science.objects)
	}

	click(refresh)
	if len(sent) != 2 || sent[1].Op != "jobStatus" || sent[1].Job != 3 || sent[1].JobToken == status.JobToken {
		t.Fatal("second status reused the first token or the job id")
	}
	failed := datasession.Response{OK: false, Error: "Cannot read this job"}
	a.receiveScienceFor(p, sent[1], failed, nil, nil)
	paint()
	if !shown(progress("40")) || p.science.console != "" || len(a.notifications.list) != 1 || a.notifications.list[0].text != failed.Error || len(p.science.objects) != 1 {
		t.Fatalf("failed status cleared the percent or the object list: %s %+v", rendered(), a.notifications.list)
	}

	click(rerun)
	if len(sent) != 3 {
		t.Fatalf("rerun sent %d requests", len(sent))
	}
	again := sent[2]
	wire, err = json.Marshal(again)
	if err != nil {
		t.Fatal(err)
	}
	text = string(wire)
	if again.Op != "jobRerun" || !again.Silent || again.Job != 3 || again.JobToken == 0 || again.Code != "" ||
		again.Name != "" || len(again.Names) != 0 || len(again.ObjectPath) != 0 || again.Environment != "" ||
		!strings.Contains(text, `"op":"jobRerun"`) || !strings.Contains(text, `"job":3`) ||
		strings.Contains(text, `"code"`) || strings.Contains(text, "import") || strings.Contains(text, "print(1)") ||
		strings.Contains(text, "secret") || strings.Contains(text, `"path"`) || strings.Contains(text, `"names"`) ||
		strings.Contains(text, `"op":"table"`) || strings.Contains(text, "execute") || strings.Contains(text, "jobImport") {
		t.Fatalf("rerun request would run or copy objects: %s", text)
	}

	var spawned datasession.Response
	if err := json.Unmarshal([]byte(`{"ok":true,"jobRerun":{"source":3,"job":4,"imported":false},"job":{"id":4,"name":"tick","state":"running","path":"tick.R","log":"secret-log-token"},"objects":[{"name":"secret","type":"character"}],"output":"should-not-run"}`), &spawned); err != nil {
		t.Fatal(err)
	}
	if spawned.JobRerun == nil || spawned.JobRerun.Imported || spawned.Job == nil || spawned.Job.Progress != nil {
		t.Fatalf("rerun reply copied a percent or objects: %#v", spawned.JobRerun)
	}
	a.receiveScienceFor(p, again, spawned, nil, nil)
	paint()
	hit, ok := find(rerun)
	if !ok || !hit.Disabled || !shown(none) || shown(progress("40")) || !shown(running) || p.science.jobs.current.ID != 4 || p.science.jobs.current.State != "running" || p.science.jobs.current.Progress != nil || p.science.console != "" || len(p.science.objects) != 1 || p.science.objects[0].Name != "demo" {
		t.Fatalf("new job kept the old percent or copied objects: %s job %#v", rendered(), p.science.jobs.current)
	}
	if err := driver.Click(center(hit.Bounds).X, center(hit.Bounds).Y); err != nil {
		t.Fatal(err)
	}
	pump()
	if len(sent) != 3 {
		t.Fatal("running job sent a rerun")
	}
	if _, ok := p.science.jobRerunRequest(); ok || p.science.jobs.token != 0 {
		t.Fatal("running job built a rerun request")
	}

	stale := reported
	stale.Job.Progress = intPtr(99)
	a.receiveScienceFor(p, status, stale, nil, nil)
	paint()
	if shown(progress("99")) || shown(progress("40")) || p.science.jobs.current.ID != 4 || p.science.jobs.current.Progress != nil {
		t.Fatalf("stale status restored an old percent: %s", rendered())
	}

	click(refresh)
	if len(sent) != 4 || sent[3].Op != "jobStatus" || sent[3].Job != 4 {
		t.Fatalf("refresh did not follow the new job: %+v", sent)
	}
	var stopped datasession.Response
	if err := json.Unmarshal([]byte(`{"ok":true,"job":{"id":4,"name":"tick","state":"finished","path":"tick.R"}}`), &stopped); err != nil {
		t.Fatal(err)
	}
	if stopped.Job == nil || stopped.Job.Progress != nil {
		t.Fatal("finished job without a percent was given one")
	}
	a.receiveScienceFor(p, sent[3], stopped, nil, nil)
	paint()
	if !shown(none) || shown(progress("0")) || p.science.jobs.current.State != "finished" {
		t.Fatalf("a finished job without a percent showed zero: %s", rendered())
	}

	click(rerun)
	if len(sent) != 5 || sent[4].Op != "jobRerun" || sent[4].Job != 4 || sent[4].Code != "" {
		t.Fatalf("second rerun: %+v", sent)
	}
	var copied datasession.Response
	if err := json.Unmarshal([]byte(`{"ok":true,"jobRerun":{"source":4,"job":9,"imported":true},"job":{"id":9,"name":"tick","state":"running","progress":40},"objects":[{"name":"secret","type":"character"}]}`), &copied); err != nil {
		t.Fatal(err)
	}
	if !copied.JobRerun.Imported {
		t.Fatal("imported flag was dropped")
	}
	a.receiveScienceFor(p, sent[4], copied, nil, nil)
	refused := i18n.Shared(a.language(), "desktop.science.job.refusedImport")
	paint()
	if p.science.jobs.current.ID != 4 || p.science.jobs.current.Progress != nil || shown(progress("40")) || len(p.science.objects) != 1 || p.science.objects[0].Name != "demo" || refused == "" || len(a.notifications.list) != 2 || a.notifications.list[0].text != refused || p.science.console != "" {
		t.Fatalf("imported rerun changed the job or the object list: %s %+v", rendered(), a.notifications.list)
	}

	click(refresh)
	if len(sent) != 6 || sent[5].Op != "jobStatus" || sent[5].Job != 4 {
		t.Fatal("refresh after a refused import left the recorded job")
	}
	var zero datasession.Response
	if err := json.Unmarshal([]byte(`{"ok":true,"job":{"id":4,"name":"tick","state":"finished","progress":0}}`), &zero); err != nil {
		t.Fatal(err)
	}
	if zero.Job == nil || zero.Job.Progress == nil || *zero.Job.Progress != 0 {
		t.Fatal("a reported zero was read as no progress")
	}
	a.receiveScienceFor(p, sent[5], zero, nil, nil)
	paint()
	if !shown(progress("0")) || shown(none) || p.science.jobs.current.Progress == nil || *p.science.jobs.current.Progress != 0 {
		t.Fatalf("a script percent of zero was treated as missing: %s", rendered())
	}
}

func TestScienceJobImportChosenNames(t *testing.T) {
	p := &project{}
	p.science.provider = &integrations.R
	p.science.objects = []datasession.Object{{Name: "demo", Type: "data.frame", Summary: "120 × 1"}}
	p.science.jobs.current = &datasession.ScienceJob{ID: 3, Name: "tick", State: "finished", Path: "tick.R"}
	a := &App{project: p, systemLanguage: i18n.English, now: func() time.Time { return time.Unix(0, 0).UTC() }}
	a.theme, a.colors = lightLook()

	var sent []datasession.Request
	view := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
		a.scienceJobBar(c, p, func(req datasession.Request) { sent = append(sent, req) })
	}})
	driver, err := app.NewDriver(ui.Configure(view, app.Config{Width: 720, Height: 480}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	paint := func() {
		t.Helper()
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
	}
	pump := func() {
		t.Helper()
		if err := driver.Pump(); err != nil {
			t.Fatal(err)
		}
	}
	find := func(label string) (gfx.Hit, bool) {
		t.Helper()
		hits := driver.Snapshot().Hits
		for i := len(hits) - 1; i >= 0; i-- {
			if hit := hits[i]; !hit.IsLabel && hit.Label == label && hit.Bounds.Width > 0 && hit.Bounds.Height > 0 {
				return hit, true
			}
		}
		return gfx.Hit{}, false
	}
	shown := func(want string) bool {
		t.Helper()
		for _, line := range driver.Snapshot().Texts {
			if line.Value == want {
				return true
			}
		}
		return false
	}
	click := func(label string) {
		t.Helper()
		hit, ok := find(label)
		if !ok || hit.Disabled {
			t.Fatalf("control %q missing or disabled", label)
		}
		if err := driver.Click(center(hit.Bounds).X, center(hit.Bounds).Y); err != nil {
			t.Fatal(err)
		}
		pump()
	}
	clickDisabled := func(label string) {
		t.Helper()
		hit, ok := find(label)
		if !ok || !hit.Disabled {
			t.Fatalf("control %q was not a disabled control", label)
		}
		if err := driver.Click(center(hit.Bounds).X, center(hit.Bounds).Y); err != nil {
			t.Fatal(err)
		}
		pump()
	}
	wireOf := func(req datasession.Request) string {
		t.Helper()
		wire, err := json.Marshal(req)
		if err != nil {
			t.Fatal(err)
		}
		return string(wire)
	}
	forbid := func(text string, bits ...string) {
		t.Helper()
		for _, bit := range bits {
			if strings.Contains(text, bit) {
				t.Fatalf("request contains %q: %s", bit, text)
			}
		}
	}
	hasObject := func(name string) bool {
		t.Helper()
		for _, object := range p.science.objects {
			if object.Name == name {
				return true
			}
		}
		return false
	}
	previewLabel := i18n.Shared(a.language(), "desktop.science.job.preview")
	copyLabel := i18n.Shared(a.language(), "desktop.science.job.copySelected")
	refused := i18n.Shared(a.language(), "desktop.science.job.refusedNames")
	if previewLabel == "" || copyLabel == "" || refused == "" {
		t.Fatal("job name chooser strings are missing")
	}

	paint()
	if shown("Copy all") || shown("Copy everything") {
		t.Fatal("the job bar offered a control that copies every name")
	}
	clickDisabled(copyLabel)
	if len(sent) != 0 {
		t.Fatal("a job with no checked name sent a copy")
	}

	click(previewLabel)
	if len(sent) != 1 {
		t.Fatalf("preview sent %d requests", len(sent))
	}
	preview := sent[0]
	text := wireOf(preview)
	if preview.Op != "jobImport" || !preview.Plan || !preview.Silent || preview.Job != 3 || preview.JobToken == 0 ||
		len(preview.Names) != 0 || preview.Code != "" || preview.Name != "" || preview.Environment != "" || len(preview.ObjectPath) != 0 ||
		!strings.Contains(text, `"op":"jobImport"`) || !strings.Contains(text, `"plan":true`) || !strings.Contains(text, `"job":3`) {
		t.Fatalf("preview request = %s", text)
	}
	forbid(text, `"names"`, `"code"`, `"import":`, `"everything"`, `"all"`, "secret", `"path"`, "execute", "jobToken", `"plan":false`)

	var listed datasession.Response
	if err := json.Unmarshal([]byte(`{"ok":true,"jobImport":{"job":3,"state":"finished","imported":false,"objects":[{"name":"demo","kind":"value","conflict":true},{"name":"secret","kind":"value","conflict":false},{"name":"kept","kind":"value","conflict":false}]},"objects":[{"name":"secret","type":"character"},{"name":"demo","type":"numeric","summary":"replaced"}],"output":"should-not-run"}`), &listed); err != nil {
		t.Fatal(err)
	}
	if listed.JobImport == nil || listed.JobImport.Imported || len(listed.JobImport.Objects) != 3 || len(listed.Objects) != 2 {
		t.Fatalf("preview reply was not decoded: %#v", listed.JobImport)
	}
	a.receiveScienceFor(p, preview, listed, nil, nil)
	paint()
	paint()
	_, secretShown := find("secret")
	_, keptShown := find("kept")
	if !secretShown || !keptShown || hasObject("secret") || len(p.science.objects) != 1 || p.science.objects[0].Name != "demo" ||
		p.science.objects[0].Type != "data.frame" || p.science.objects[0].Summary != "120 × 1" || p.science.console != "" {
		t.Fatalf("preview copied a name into the foreground: names %d objects %+v console %q", len(p.science.jobs.names), p.science.objects, p.science.console)
	}

	click("kept")
	paint()
	click(copyLabel)
	if len(sent) != 2 {
		t.Fatalf("copy sent %d requests", len(sent))
	}
	chosen := sent[1]
	text = wireOf(chosen)
	if chosen.Op != "jobImport" || chosen.Plan || !chosen.Silent || chosen.Job != 3 || chosen.JobToken == 0 || chosen.JobToken == preview.JobToken ||
		len(chosen.Names) != 1 || chosen.Names[0] != "kept" || chosen.Code != "" || chosen.Name != "" || chosen.Environment != "" || len(chosen.ObjectPath) != 0 ||
		!strings.Contains(text, `"op":"jobImport"`) || !strings.Contains(text, `"names":["kept"]`) || !strings.Contains(text, `"job":3`) {
		t.Fatalf("copy request = %s", text)
	}
	forbid(text, `"plan"`, `"code"`, `"import":`, `"everything"`, `"all"`, "secret", `"path"`, "execute", "jobToken")

	var dumped datasession.Response
	if err := json.Unmarshal([]byte(`{"ok":true,"jobImport":{"job":3,"state":"finished","imported":true,"objects":[{"name":"kept","kind":"value","copied":true},{"name":"secret","kind":"value","copied":true}]},"objects":[{"name":"secret","type":"character"},{"name":"demo","type":"numeric","summary":"replaced"},{"name":"kept","type":"numeric"},{"name":"other","type":"numeric"}],"output":"should-not-run"}`), &dumped); err != nil {
		t.Fatal(err)
	}
	if !dumped.JobImport.Imported || len(dumped.Objects) != 4 {
		t.Fatal("mismatched copy reply was not decoded")
	}
	a.receiveScienceFor(p, chosen, dumped, nil, nil)
	paint()
	if hasObject("secret") || hasObject("kept") || hasObject("other") || len(p.science.objects) != 1 || p.science.objects[0].Name != "demo" ||
		p.science.objects[0].Summary != "120 × 1" || p.science.console != "" || len(a.notifications.list) != 1 || a.notifications.list[0].text != refused {
		t.Fatalf("imported reply that was not the chosen names changed the foreground: %+v notices %+v", p.science.objects, a.notifications.list)
	}

	click(copyLabel)
	if len(sent) != 3 || len(sent[2].Names) != 1 || sent[2].Names[0] != "kept" || sent[2].Plan {
		t.Fatalf("second copy = %+v", sent)
	}
	var copied datasession.Response
	if err := json.Unmarshal([]byte(`{"ok":true,"jobImport":{"job":3,"state":"finished","imported":true,"objects":[{"name":"kept","kind":"value","conflict":false,"copied":true}]},"objects":[{"name":"secret","type":"character"},{"name":"demo","type":"numeric","summary":"replaced"},{"name":"kept","type":"numeric"}],"output":"should-not-run"}`), &copied); err != nil {
		t.Fatal(err)
	}
	a.receiveScienceFor(p, sent[2], copied, nil, nil)
	paint()
	if hasObject("secret") || !hasObject("kept") || len(p.science.objects) != 2 || p.science.objects[0].Name != "demo" ||
		p.science.objects[0].Type != "data.frame" || p.science.objects[0].Summary != "120 × 1" || p.science.objects[1].Name != "kept" || p.science.console != "" {
		t.Fatalf("chosen name was not the only addition: %+v", p.science.objects)
	}

	p.science.jobs.current.State = "running"
	paint()
	before := len(sent)
	clickDisabled(previewLabel)
	clickDisabled(copyLabel)
	if len(sent) != before {
		t.Fatalf("running job sent %d requests", len(sent)-before)
	}
	if _, ok := p.science.jobImportPreviewRequest(); ok || p.science.jobs.token != 0 {
		t.Fatal("running job built a preview request")
	}
	if _, ok := p.science.jobImportCopyRequest(); ok || p.science.jobs.token != 0 {
		t.Fatal("running job built a copy request")
	}
	if hasObject("secret") || !hasObject("kept") || len(p.science.objects) != 2 {
		t.Fatalf("running job changed the foreground: %+v", p.science.objects)
	}
}

func TestScienceJobStartChosenNames(t *testing.T) {
	p := &project{}
	p.science.provider = &integrations.R
	p.science.objects = []datasession.Object{
		{Name: "demo", Type: "data.frame", Summary: "120 × 1"},
		{Name: "secret", Type: "character", Summary: "hidden"},
		{Name: "other", Type: "numeric"},
		{Name: "净额", Type: "numeric"},
	}
	p.science.jobs.script.SetText("see.R")
	a := &App{project: p, systemLanguage: i18n.English, now: func() time.Time { return time.Unix(0, 0).UTC() }}
	a.theme, a.colors = lightLook()

	var sent []datasession.Request
	view := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
		a.scienceJobBar(c, p, func(req datasession.Request) { sent = append(sent, req) })
	}})
	driver, err := app.NewDriver(ui.Configure(view, app.Config{Width: 720, Height: 640}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	paint := func() {
		t.Helper()
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
	}
	pump := func() {
		t.Helper()
		if err := driver.Pump(); err != nil {
			t.Fatal(err)
		}
	}
	find := func(label string) (gfx.Hit, bool) {
		t.Helper()
		hits := driver.Snapshot().Hits
		for i := len(hits) - 1; i >= 0; i-- {
			if hit := hits[i]; !hit.IsLabel && hit.Label == label && hit.Bounds.Width > 0 && hit.Bounds.Height > 0 {
				return hit, true
			}
		}
		return gfx.Hit{}, false
	}
	shown := func(want string) bool {
		t.Helper()
		for _, line := range driver.Snapshot().Texts {
			if line.Value == want {
				return true
			}
		}
		return false
	}
	rendered := func() string {
		t.Helper()
		var b strings.Builder
		for _, line := range driver.Snapshot().Texts {
			b.WriteString(line.Value)
			b.WriteByte('\n')
		}
		return b.String()
	}
	click := func(label string) {
		t.Helper()
		hit, ok := find(label)
		if !ok || hit.Disabled {
			t.Fatalf("control %q missing or disabled", label)
		}
		if err := driver.Click(center(hit.Bounds).X, center(hit.Bounds).Y); err != nil {
			t.Fatal(err)
		}
		pump()
	}
	clickDisabled := func(label string) {
		t.Helper()
		hit, ok := find(label)
		if !ok || !hit.Disabled {
			t.Fatalf("control %q was not a disabled control", label)
		}
		if err := driver.Click(center(hit.Bounds).X, center(hit.Bounds).Y); err != nil {
			t.Fatal(err)
		}
		pump()
	}
	wireOf := func(req datasession.Request) string {
		t.Helper()
		wire, err := json.Marshal(req)
		if err != nil {
			t.Fatal(err)
		}
		return string(wire)
	}
	forbid := func(text string, bits ...string) {
		t.Helper()
		for _, bit := range bits {
			if strings.Contains(text, bit) {
				t.Fatalf("request contains %q: %s", bit, text)
			}
		}
	}
	objectNames := func() []string {
		t.Helper()
		names := make([]string, len(p.science.objects))
		for i, object := range p.science.objects {
			names[i] = object.Name
		}
		return names
	}
	supplyChosen := func(name string) bool {
		t.Helper()
		for _, item := range p.science.jobs.supply {
			if item.name == name {
				return item.chosen
			}
		}
		t.Fatalf("foreground name %q is not listed", name)
		return false
	}
	startLabel := i18n.Shared(a.language(), "desktop.science.job.start")
	none := i18n.Shared(a.language(), "desktop.science.job.noProgress")
	if startLabel == "" || none == "" {
		t.Fatal("job start strings are missing")
	}
	badControl := map[string]bool{
		"Copy all": true, "Copy everything": true, "Send all": true, "Send everything": true,
		"All names": true, "Every name": true, "全部": true, "发送全部": true,
	}

	paint()
	if _, ok := find("secret"); !ok || supplyChosen("secret") || supplyChosen("demo") || supplyChosen("净额") || supplyChosen("other") {
		t.Fatal("a foreground name was selected before the user checked it")
	}
	starts := 0
	for _, hit := range driver.Snapshot().Hits {
		if badControl[hit.Label] {
			t.Fatalf("control %q sends every foreground name", hit.Label)
		}
		if !hit.IsLabel && hit.Label == startLabel {
			starts++
		}
	}
	for _, line := range driver.Snapshot().Texts {
		if badControl[line.Value] {
			t.Fatalf("text %q sends every foreground name", line.Value)
		}
	}
	if starts != 1 {
		t.Fatalf("start controls = %d", starts)
	}

	click(startLabel)
	if len(sent) != 1 {
		t.Fatalf("default start sent %d requests", len(sent))
	}
	plain := sent[0]
	plainText := wireOf(plain)
	if plain.Op != "jobStart" || plain.Path != "see.R" || len(plain.Names) != 0 || plain.Plan || !plain.Silent ||
		plain.Job != 0 || plain.Code != "" || plain.Name != "" || plain.Environment != "" || len(plain.ObjectPath) != 0 ||
		!strings.Contains(plainText, `"op":"jobStart"`) || !strings.Contains(plainText, `"path":"see.R"`) {
		t.Fatalf("default start = %s", plainText)
	}
	forbid(plainText, `"names"`, "secret", "other", "净额", `"code"`, `"import"`, `"everything"`, `"all"`, `"plan"`, "execute", "jobToken", "jobRerun", "jobImport", ".Rprofile", `"job":`)
	if !slices.Equal(objectNames(), []string{"demo", "secret", "other", "净额"}) {
		t.Fatalf("default start changed the foreground: %+v", p.science.objects)
	}
	a.receiveScienceFor(p, plain, datasession.Response{OK: false, Error: "Cannot start this job"}, nil, nil)
	if p.science.jobs.current != nil || p.science.jobs.token != 0 || p.science.console != "" || len(a.notifications.list) != 1 {
		t.Fatalf("refused start adopted a job: current %#v token %d", p.science.jobs.current, p.science.jobs.token)
	}

	p.science.jobs.script.SetText("../outside.R")
	paint()
	before := len(sent)
	clickDisabled(startLabel)
	if len(sent) != before {
		t.Fatalf("outside path sent %#v", sent[before:])
	}
	if _, ok := p.science.jobStartRequest(); ok || p.science.jobs.token != 0 {
		t.Fatal("outside path built a start request")
	}
	p.science.jobs.script.SetText("see.R")

	p.science.jobs.current = &datasession.ScienceJob{ID: 3, Name: "tick", State: "running", Path: "tick.R", Log: "secret-log-token"}
	paint()
	click("demo")
	paint()
	click("净额")
	paint()
	if !supplyChosen("demo") || !supplyChosen("净额") || supplyChosen("secret") || supplyChosen("other") {
		t.Fatal("checks did not stay on demo and 净额")
	}
	before = len(sent)
	clickDisabled(startLabel)
	click("secret")
	paint()
	click("secret")
	paint()
	if len(sent) != before || supplyChosen("secret") {
		t.Fatalf("a running job accepted a name change request: %d sent, secret chosen %v", len(sent)-before, supplyChosen("secret"))
	}
	if strings.Contains(rendered(), "secret-log-token") {
		t.Fatalf("running job showed its log: %s", rendered())
	}
	if _, ok := p.science.jobStartRequest(); ok || p.science.jobs.token != 0 {
		t.Fatal("running job built a start request")
	}
	if !slices.Equal(objectNames(), []string{"demo", "secret", "other", "净额"}) || p.science.console != "" {
		t.Fatalf("running job changed the foreground: %+v", p.science.objects)
	}

	p.science.jobs.current.State = "finished"
	paint()
	click(startLabel)
	if len(sent) != before+1 {
		t.Fatalf("checked start sent %d requests", len(sent)-before)
	}
	started := sent[len(sent)-1]
	startedText := wireOf(started)
	if started.Op != "jobStart" || started.Path != "see.R" || started.Plan || !started.Silent ||
		started.Job != 0 || started.Code != "" || started.Name != "" || started.Environment != "" || len(started.ObjectPath) != 0 ||
		len(started.Names) != 2 || started.Names[0] != "demo" || started.Names[1] != "净额" ||
		!strings.Contains(startedText, `"op":"jobStart"`) || !strings.Contains(startedText, `"names":["demo","净额"]`) ||
		!strings.Contains(startedText, `"path":"see.R"`) {
		t.Fatalf("checked start = %s", startedText)
	}
	forbid(startedText, "secret", "other", `"code"`, `"import"`, `"everything"`, `"all"`, `"plan"`, "execute", "jobToken", "jobRerun", "jobImport", ".Rprofile", `"job":`, "tick.R")
	jobStarts := 0
	for _, req := range sent {
		if req.Op != "jobStart" {
			t.Fatalf("unexpected request before the checked start: %#v", req)
		}
		jobStarts++
		if strings.Contains(wireOf(req), "secret") || len(req.Names) == len(p.science.objects) {
			t.Fatalf("a start sent secret or every foreground name: %s", wireOf(req))
		}
	}
	if jobStarts != 2 {
		t.Fatalf("jobStart requests = %d", jobStarts)
	}

	var running datasession.Response
	if err := json.Unmarshal([]byte(`{"ok":true,"job":{"id":8,"name":"see","state":"running","path":"see.R","log":"secret-log-token","elapsed":40},"objects":[{"name":"added","type":"numeric"}],"output":"should-not-run","log":"secret-log-token"}`), &running); err != nil {
		t.Fatal(err)
	}
	a.receiveScienceFor(p, started, running, nil, nil)
	paint()
	if p.science.jobs.current == nil || p.science.jobs.current.ID != 8 || p.science.jobs.current.State != "running" ||
		p.science.jobs.current.Progress != nil || p.science.jobs.token != 0 || p.science.console != "" || p.science.log != "" ||
		!slices.Equal(objectNames(), []string{"demo", "secret", "other", "净额"}) ||
		strings.Contains(rendered(), "secret-log-token") || strings.Contains(rendered(), "should-not-run") ||
		strings.Contains(rendered(), "added") || strings.Contains(rendered(), "40") || !shown(none) {
		t.Fatalf("start reply changed the foreground or showed the log: %s objects %+v job %#v", rendered(), p.science.objects, p.science.jobs.current)
	}
	before = len(sent)
	clickDisabled(startLabel)
	if len(sent) != before {
		t.Fatalf("started job was mutated by %d requests", len(sent)-before)
	}
	if _, ok := p.science.jobStartRequest(); ok || p.science.jobs.token != 0 {
		t.Fatal("started job built another start request")
	}

	p.science.jobs.current.State = "finished"
	paint()
	click(i18n.Shared(a.language(), "desktop.science.job.rerun"))
	if len(sent) != before+1 {
		t.Fatalf("rerun sent %d requests", len(sent)-before)
	}
	again := sent[len(sent)-1]
	againText := wireOf(again)
	if again.Op != "jobRerun" || again.Job != 8 || len(again.Names) != 0 || again.Path != "" || again.Code != "" || again.Plan {
		t.Fatalf("rerun took the name list: %s", againText)
	}
	forbid(againText, `"names"`, "secret", "demo", "净额", "other", `"path"`, `"code"`, ".Rprofile", "jobStart")
}

func TestScienceJobStatusElapsed(t *testing.T) {
	p := &project{}
	p.science.provider = &integrations.R
	p.science.objects = []datasession.Object{{Name: "demo", Type: "data.frame", Summary: "120 × 1"}}
	p.science.jobs.current = &datasession.ScienceJob{
		ID: 3, Name: "tick", State: "finished", Path: "tick.R", Log: "secret-log-token",
	}
	a := &App{project: p, systemLanguage: i18n.English, now: func() time.Time { return time.Unix(0, 0).UTC() }}
	a.theme, a.colors = lightLook()

	var sent []datasession.Request
	view := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
		a.scienceJobBar(c, p, func(req datasession.Request) { sent = append(sent, req) })
	}})
	driver, err := app.NewDriver(ui.Configure(view, app.Config{Width: 720, Height: 160}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	paint := func() {
		t.Helper()
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
	}
	pump := func() {
		t.Helper()
		if err := driver.Pump(); err != nil {
			t.Fatal(err)
		}
	}
	find := func(label string) (gfx.Hit, bool) {
		t.Helper()
		hits := driver.Snapshot().Hits
		for i := len(hits) - 1; i >= 0; i-- {
			if hit := hits[i]; hit.Label == label && hit.Bounds.Width > 0 && hit.Bounds.Height > 0 {
				return hit, true
			}
		}
		return gfx.Hit{}, false
	}
	shown := func(want string) bool {
		t.Helper()
		for _, line := range driver.Snapshot().Texts {
			if line.Value == want {
				return true
			}
		}
		return false
	}
	rendered := func() string {
		t.Helper()
		var b strings.Builder
		for _, line := range driver.Snapshot().Texts {
			b.WriteString(line.Value)
			b.WriteByte('\n')
		}
		return b.String()
	}
	click := func(label string) {
		t.Helper()
		hit, ok := find(label)
		if !ok || hit.Disabled {
			t.Fatalf("control %q missing or disabled", label)
		}
		if err := driver.Click(center(hit.Bounds).X, center(hit.Bounds).Y); err != nil {
			t.Fatal(err)
		}
		pump()
	}
	progress := func(percent string) string {
		return i18n.SharedFormat(a.language(), "desktop.science.job.progress", map[string]string{"percent": percent})
	}
	elapsed := func(ms string) string {
		return i18n.SharedFormat(a.language(), "desktop.science.job.elapsed", map[string]string{"milliseconds": ms})
	}
	none := i18n.Shared(a.language(), "desktop.science.job.noProgress")
	refresh := i18n.Shared(a.language(), "desktop.science.job.refresh")

	paint()
	if !shown(none) || shown(progress("0")) || shown(progress("40")) || shown(elapsed("0")) || shown(elapsed("1500")) || strings.Contains(rendered(), "secret-log-token") {
		t.Fatalf("missing elapsed was invented or the log was shown: %s", rendered())
	}

	click(refresh)
	if len(sent) != 1 || sent[0].Op != "jobStatus" || sent[0].Job != 3 {
		t.Fatalf("status = %+v", sent)
	}
	var reported datasession.Response
	if err := json.Unmarshal([]byte(`{"ok":true,"job":{"id":3,"name":"tick","state":"finished","path":"tick.R","progress":40,"elapsed":1500,"log":"secret-log-token"}}`), &reported); err != nil {
		t.Fatal(err)
	}
	if reported.Job == nil || reported.Job.Elapsed == nil || *reported.Job.Elapsed != 1500 || reported.Job.Progress == nil || *reported.Job.Progress != 40 {
		t.Fatalf("status elapsed = %#v", reported.Job)
	}
	a.receiveScienceFor(p, sent[0], reported, nil, nil)
	paint()
	if !shown(elapsed("1500")) || !shown(progress("40")) || shown(none) || shown(elapsed("0")) || !strings.Contains(rendered(), "secret-log-token") || p.science.console != "" || len(p.science.objects) != 1 || p.science.objects[0].Name != "demo" || p.science.jobs.current.Elapsed == nil || *p.science.jobs.current.Elapsed != 1500 {
		t.Fatalf("status did not show the session elapsed: %s", rendered())
	}

	staleMS := 99999
	stale := reported
	stale.Job.Elapsed = &staleMS
	a.receiveScienceFor(p, sent[0], stale, nil, nil)
	paint()
	if shown(elapsed("99999")) || !shown(elapsed("1500")) || p.science.jobs.current.Elapsed == nil || *p.science.jobs.current.Elapsed != 1500 {
		t.Fatalf("stale status replaced elapsed: %s", rendered())
	}

	click(refresh)
	if len(sent) != 2 || sent[1].Op != "jobStatus" || sent[1].Job != 3 || sent[1].JobToken == sent[0].JobToken {
		t.Fatal("second status reused the first token")
	}
	failed := datasession.Response{OK: false, Error: "Cannot read this job"}
	a.receiveScienceFor(p, sent[1], failed, nil, nil)
	paint()
	if !shown(elapsed("1500")) || !shown(progress("40")) || shown(none) || len(a.notifications.list) != 1 || a.notifications.list[0].text != failed.Error {
		t.Fatalf("failed status cleared elapsed: %s %+v", rendered(), a.notifications.list)
	}

	click(refresh)
	if len(sent) != 3 || sent[2].Op != "jobStatus" || sent[2].Job != 3 {
		t.Fatalf("refresh after failure: %+v", sent)
	}
	var cleared datasession.Response
	if err := json.Unmarshal([]byte(`{"ok":true,"job":{"id":3,"name":"tick","state":"finished","path":"tick.R","progress":40,"log":"secret-log-token"}}`), &cleared); err != nil {
		t.Fatal(err)
	}
	if cleared.Job == nil || cleared.Job.Elapsed != nil {
		t.Fatal("omitted elapsed was given a value")
	}
	a.receiveScienceFor(p, sent[2], cleared, nil, nil)
	paint()
	if shown(elapsed("1500")) || shown(elapsed("0")) || !shown(progress("40")) || shown(none) || !strings.Contains(rendered(), "secret-log-token") || p.science.jobs.current.Elapsed != nil {
		t.Fatalf("omitted elapsed stayed on the panel: %s", rendered())
	}

	click(refresh)
	if len(sent) != 4 || sent[3].Op != "jobStatus" || sent[3].Job != 3 {
		t.Fatalf("refresh for zero: %+v", sent)
	}
	var zero datasession.Response
	if err := json.Unmarshal([]byte(`{"ok":true,"job":{"id":3,"name":"tick","state":"running","elapsed":0,"log":"secret-log-token"}}`), &zero); err != nil {
		t.Fatal(err)
	}
	if zero.Job == nil || zero.Job.Elapsed == nil || *zero.Job.Elapsed != 0 || zero.Job.Progress != nil {
		t.Fatal("elapsed zero was read as omitted")
	}
	a.receiveScienceFor(p, sent[3], zero, nil, nil)
	paint()
	if !shown(elapsed("0")) || !shown(none) || shown(progress("0")) || shown(progress("40")) || shown(elapsed("1500")) || !strings.Contains(rendered(), "secret-log-token") || p.science.jobs.current.Progress != nil || p.science.jobs.current.Elapsed == nil || *p.science.jobs.current.Elapsed != 0 {
		t.Fatalf("elapsed zero replaced the missing percent: %s", rendered())
	}
}

func TestScienceJobStatusLog(t *testing.T) {
	p := &project{}
	p.science.provider = &integrations.R
	p.science.objects = []datasession.Object{{Name: "demo", Type: "data.frame", Summary: "120 × 1"}}
	p.science.jobs.current = &datasession.ScienceJob{
		ID: 3, Name: "tick", State: "running", Path: "tick.R",
	}
	a := &App{project: p, systemLanguage: i18n.English, now: func() time.Time { return time.Unix(0, 0).UTC() }}
	a.theme, a.colors = lightLook()

	var sent []datasession.Request
	view := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
		a.scienceJobBar(c, p, func(req datasession.Request) { sent = append(sent, req) })
	}})
	driver, err := app.NewDriver(ui.Configure(view, app.Config{Width: 720, Height: 480}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	paint := func() {
		t.Helper()
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
	}
	pump := func() {
		t.Helper()
		if err := driver.Pump(); err != nil {
			t.Fatal(err)
		}
	}
	find := func(label string) (gfx.Hit, bool) {
		t.Helper()
		hits := driver.Snapshot().Hits
		for i := len(hits) - 1; i >= 0; i-- {
			if hit := hits[i]; hit.Label == label && hit.Bounds.Width > 0 && hit.Bounds.Height > 0 {
				return hit, true
			}
		}
		return gfx.Hit{}, false
	}
	shown := func(want string) bool {
		t.Helper()
		for _, line := range driver.Snapshot().Texts {
			if line.Value == want {
				return true
			}
		}
		return false
	}
	count := func(want string) int {
		t.Helper()
		n := 0
		for _, line := range driver.Snapshot().Texts {
			if line.Value == want {
				n++
			}
		}
		return n
	}
	rendered := func() string {
		t.Helper()
		var b strings.Builder
		for _, line := range driver.Snapshot().Texts {
			b.WriteString(line.Value)
			b.WriteByte('\n')
		}
		return b.String()
	}
	click := func(label string) {
		t.Helper()
		hit, ok := find(label)
		if !ok || hit.Disabled {
			t.Fatalf("control %q missing or disabled", label)
		}
		if err := driver.Click(center(hit.Bounds).X, center(hit.Bounds).Y); err != nil {
			t.Fatal(err)
		}
		pump()
	}
	progress := func(percent string) string {
		return i18n.SharedFormat(a.language(), "desktop.science.job.progress", map[string]string{"percent": percent})
	}
	elapsed := func(ms string) string {
		return i18n.SharedFormat(a.language(), "desktop.science.job.elapsed", map[string]string{"milliseconds": ms})
	}
	none := i18n.Shared(a.language(), "desktop.science.job.noProgress")
	refresh := i18n.Shared(a.language(), "desktop.science.job.refresh")
	logLabel := i18n.Shared(a.language(), "desktop.science.job.log")
	if none == "" || refresh == "" || logLabel == "" {
		t.Fatal("job log strings are missing")
	}

	paint()
	if _, ok := find(logLabel); ok || !shown(none) || shown(elapsed("0")) || shown("job broke") || p.science.jobs.current.LogReported {
		t.Fatalf("a running job with no log drew a line: %s", rendered())
	}

	click(refresh)
	if len(sent) != 1 || sent[0].Op != "jobStatus" || sent[0].Job != 3 {
		t.Fatalf("status = %+v", sent)
	}
	var quiet datasession.Response
	if err := json.Unmarshal([]byte(`{"ok":true,"job":{"id":3,"name":"tick","state":"running","elapsed":0}}`), &quiet); err != nil {
		t.Fatal(err)
	}
	if quiet.Job == nil || quiet.Job.LogReported || quiet.Job.Log != "" || quiet.Job.Elapsed == nil || *quiet.Job.Elapsed != 0 {
		t.Fatalf("omitted log = %#v", quiet.Job)
	}
	a.receiveScienceFor(p, sent[0], quiet, nil, nil)
	paint()
	if _, ok := find(logLabel); ok || !shown(elapsed("0")) || !shown(none) || shown("job broke") || shown(elapsed("99999")) || p.science.jobs.current.LogReported || p.science.console != "" || p.science.log != "" {
		t.Fatalf("missing log was painted or elapsed was invented: %s", rendered())
	}

	click(refresh)
	if len(sent) != 2 || sent[1].Op != "jobStatus" || sent[1].Job != 3 || sent[1].JobToken == sent[0].JobToken {
		t.Fatal("second status reused the first token")
	}
	const logText = "job broke\njob broke\nran 99999"
	var reported datasession.Response
	if err := json.Unmarshal([]byte(`{"ok":true,"job":{"id":3,"name":"tick","state":"running","progress":40,"elapsed":1500,"log":"job broke\njob broke\nran 99999"}}`), &reported); err != nil {
		t.Fatal(err)
	}
	if reported.Job == nil || !reported.Job.LogReported || reported.Job.Log != logText || reported.Job.Elapsed == nil || *reported.Job.Elapsed != 1500 {
		t.Fatalf("status log = %#v", reported.Job)
	}
	a.receiveScienceFor(p, sent[1], reported, nil, nil)
	paint()
	if _, ok := find(logLabel); !ok || count("job broke") != 2 || !shown("ran 99999") || !shown(elapsed("1500")) || !shown(progress("40")) || shown(none) || shown(elapsed("0")) || shown(elapsed("99999")) || p.science.console != "" || p.science.log != "" || len(p.science.objects) != 1 || p.science.objects[0].Name != "demo" || p.science.jobs.current.Log != logText {
		t.Fatalf("status did not show the session log: %s", rendered())
	}

	stale := reported
	staleLog := "stale broke"
	stale.Job.Log = staleLog
	a.receiveScienceFor(p, sent[1], stale, nil, nil)
	paint()
	if shown(staleLog) || count("job broke") != 2 || p.science.jobs.current.Log != logText {
		t.Fatalf("stale status replaced the log: %s", rendered())
	}

	click(refresh)
	if len(sent) != 3 || sent[2].Op != "jobStatus" || sent[2].Job != 3 {
		t.Fatalf("refresh for an empty log: %+v", sent)
	}
	var blank datasession.Response
	if err := json.Unmarshal([]byte(`{"ok":true,"job":{"id":3,"name":"tick","state":"running","elapsed":1500,"log":""}}`), &blank); err != nil {
		t.Fatal(err)
	}
	if blank.Job == nil || !blank.Job.LogReported || blank.Job.Log != "" || blank.Job.Elapsed == nil || *blank.Job.Elapsed != 1500 {
		t.Fatalf("empty log = %#v", blank.Job)
	}
	a.receiveScienceFor(p, sent[2], blank, nil, nil)
	paint()
	if _, ok := find(logLabel); ok || shown("job broke") || shown("ran 99999") || !shown(elapsed("1500")) || shown(elapsed("99999")) || shown(elapsed("0")) || !shown(none) || !p.science.jobs.current.LogReported || p.science.jobs.current.Log != "" || p.science.console != "" {
		t.Fatalf("empty log was not blank: reported %v log %q\n%s", p.science.jobs.current.LogReported, p.science.jobs.current.Log, rendered())
	}

	click(refresh)
	if len(sent) != 4 || sent[3].Op != "jobStatus" || sent[3].Job != 3 {
		t.Fatalf("refresh for a missing log: %+v", sent)
	}
	var missing datasession.Response
	if err := json.Unmarshal([]byte(`{"ok":true,"job":{"id":3,"name":"tick","state":"running","elapsed":0}}`), &missing); err != nil {
		t.Fatal(err)
	}
	if missing.Job == nil || missing.Job.LogReported || missing.Job.Log != "" || missing.Job.Elapsed == nil || *missing.Job.Elapsed != 0 {
		t.Fatalf("missing log was stored as empty: %#v", missing.Job)
	}
	a.receiveScienceFor(p, sent[3], missing, nil, nil)
	paint()
	if _, ok := find(logLabel); ok || shown("job broke") || shown("ran 99999") || !shown(elapsed("0")) || !shown(none) || shown(elapsed("1500")) || shown(progress("40")) || p.science.jobs.current.LogReported || p.science.jobs.current.Log != "" {
		t.Fatalf("missing log was kept or drawn as empty: reported %v\n%s", p.science.jobs.current.LogReported, rendered())
	}
}

func intPtr(value int) *int { return &value }
