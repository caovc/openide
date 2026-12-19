package workbench

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/editorview"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
)

func TestScienceJobManagerEditorDirectory(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	root := h.app.project.root
	if err := os.Mkdir(filepath.Join(root, "analysis"), 0755); err != nil {
		t.Fatal(err)
	}
	const script = "analysis/fit.R"
	p, d := openSyncDocumentText(t, h, root, script, "model <- lm(mpg ~ wt, mtcars)\n")
	h.app.openToolWindow(itemScience)
	h.settleChain()
	h.clickLabeled(h.shared("desktop.science.job.title"))
	h.settleChain()
	if !s.jobs.open || s.jobs.script.Text() != script || s.jobs.directory.Text() != "" {
		t.Fatalf("saved editor did not seed the script field: open=%v script=%q directory=%q", s.jobs.open, s.jobs.script.Text(), s.jobs.directory.Text())
	}
	h.clickLabeled(h.shared("desktop.science.job.scriptFolder"))
	h.clickLabeled(h.shared("ui.done"))
	h.settleChain()
	if s.jobs.open || s.jobs.directory.Text() != "analysis" {
		t.Fatalf("dialog did not preserve the draft directory: %q", s.jobs.directory.Text())
	}
	if err := d.view.ApplyEdits([]editorview.TextEdit{{Range: editorview.Range{Start: 0, End: 0}, Text: "# changed\n"}}); err != nil {
		t.Fatal(err)
	}
	if h.app.scienceJobEditorScript(p) != "" || !p.scienceJobUnsaved(script) {
		t.Fatal("an unsaved script was offered as the saved editor or allowed for rerun")
	}
	h.clickLabeled(h.shared("desktop.science.job.title"))
	h.settleChain()
	if !h.shows(h.shared("desktop.science.job.saveFirst")) {
		t.Fatal("a draft pointing to an unsaved script did not explain why Start was disabled")
	}
}

func scienceJobManagerApp() (*App, *scienceState) {
	p := &project{}
	p.science.provider = &integrations.R
	a := &App{project: p, systemLanguage: i18n.English, now: func() time.Time { return time.Unix(0, 0).UTC() }}
	a.theme, a.colors = lightLook()
	return a, &p.science
}

func TestScienceJobManagerCancelAndHistory(t *testing.T) {
	a, s := scienceJobManagerApp()
	j := &s.jobs
	s.objects = []datasession.Object{{Name: "x"}, {Name: "lazy"}, {Name: "private"}}
	j.script.SetText("analysis/model.R")
	j.directory.SetText("../other")
	if _, ok := s.jobStartRequest(); ok || j.token != 0 {
		t.Fatal("an external working directory was accepted")
	}
	j.directory.SetText("analysis")
	j.toggleSupply(j.supply[0].id)
	j.toggleSupply(j.supply[1].id)
	start, ok := s.jobStartRequest()
	if !ok || start.Directory != "analysis" || !slices.Equal(start.Names, []string{"x", "lazy"}) {
		t.Fatalf("start lost working directory or selected inputs: %+v", start)
	}
	a.receiveScienceFor(a.project, start, datasession.Response{
		OK: true, Job: &datasession.ScienceJob{ID: 7, Name: "model.R", State: "running", Alive: true},
		JobSupply: &datasession.ScienceJobSupply{Job: 7, Supplied: true, Objects: []datasession.ScienceJobImportObject{
			{Name: "x", Kind: "value", Copied: true}, {Name: "lazy", Kind: "promise"},
		}},
	}, nil, nil)
	if j.supplyReport != (scienceJobTransfer{copied: 1, total: 2}) || !j.supply[0].copied || !j.supply[1].attempted || j.supply[2].attempted {
		t.Fatal("the report did not distinguish copied, skipped and unchecked inputs")
	}
	if delay, poll := s.jobPoll(0); !poll || delay != time.Second {
		t.Fatalf("initial status delay %v, scheduled=%v", delay, poll)
	}
	s.busy = true
	if _, poll := s.jobPoll(time.Second); poll {
		t.Fatal("background polling preempted foreground work")
	}
	s.busy = false
	if delay, poll := s.jobPoll(2 * time.Second); !poll || delay > 0 {
		t.Fatal("overdue status did not resume")
	}
	status, ok := s.jobStatusRequest()
	if !ok {
		t.Fatal("could not check the running job")
	}
	a.receiveScienceFor(a.project, status, datasession.Response{OK: true, Job: &datasession.ScienceJob{ID: 9, State: "finished"}}, nil, nil)
	if _, poll := s.jobPoll(3 * time.Second); poll || j.current.ID != 7 {
		t.Fatal("a mismatched reply replaced the job or caused an automatic retry loop")
	}
	stop, ok := s.jobCancelRequest()
	if !ok || stop.Op != "jobCancel" || stop.Job != 7 || !stop.Silent || stop.JobToken == 0 {
		t.Fatalf("unexpected stop request: %+v", stop)
	}
	if _, ok := s.jobCancelRequest(); ok {
		t.Fatal("duplicate stop was sent")
	}
	s.console = "foreground"
	cancelled := &datasession.ScienceJob{ID: 7, Name: "model.R", State: "cancelled", Log: "stopped\n", LogReported: true}
	a.receiveScienceFor(a.project, stop, datasession.Response{
		OK: true, Job: cancelled, Output: "job output", Objects: []datasession.Object{{Name: "leak"}},
	}, nil, nil)
	if _, poll := s.jobPoll(4 * time.Second); poll || s.jobCanImport() || j.current.State != "cancelled" ||
		!slices.Equal(j.reportedLogLines(), []string{"stopped"}) || s.console != "foreground" || len(s.objects) != 3 {
		t.Fatal("cancel did not keep the terminal log isolated from the console")
	}
	j.adopt(&datasession.ScienceJob{ID: 8, Name: "second.R", State: "running"})
	if _, ok := s.jobHistoryRequest(7); ok {
		t.Fatal("history hid a running job")
	}
	j.adopt(&datasession.ScienceJob{ID: 8, Name: "second.R", State: "finished"})
	j.setPreview([]datasession.ScienceJobImportObject{{Name: "output"}}, false)
	prior, ok := s.jobHistoryRequest(7)
	if !ok || prior.Op != "jobStatus" || prior.Job != 7 || !prior.Silent {
		t.Fatalf("history did not request status of the chosen job: %+v", prior)
	}
	a.receiveScienceFor(a.project, prior, datasession.Response{OK: true, Job: cancelled}, nil, nil)
	if j.current.ID != 7 || j.previewed || len(j.names) != 0 || len(j.recent) != 2 || s.jobCanImport() {
		t.Fatal("the prior job inherited another job's results")
	}
}

func TestScienceJobManagerRequiresCurrentConflicts(t *testing.T) {
	a, s := scienceJobManagerApp()
	j := &s.jobs
	j.adopt(&datasession.ScienceJob{ID: 4, State: "finished"})
	objects := []datasession.Object{{Name: "score", Type: "numeric"}, {Name: "unchanged", Type: "character"}}
	s.objects = objects
	s.tables.recent = &scienceTableTab{member: "score", page: &datasession.Table{}}
	j.setPreview([]datasession.ScienceJobImportObject{
		{Name: "score", Kind: "value", Conflict: true}, {Name: "fit", Kind: "value"},
		{Name: "lazy", Kind: "promise"}, {Name: "active", Kind: "active"}, {Name: "fit"},
	}, false)
	for _, row := range j.names {
		j.toggleName(row.id)
	}
	if len(j.names) != 4 || !slices.Equal(j.chosenNames(), []string{"score", "fit"}) || j.conflicts != 1 {
		t.Fatalf("protected or duplicate results included: %+v", j.names)
	}
	if _, ok := s.jobImportCopyRequest(); ok {
		t.Fatal("copy would replace score without approval")
	}
	j.replace = true
	j.toggleName(j.names[1].id)
	if _, ok := s.jobImportCopyRequest(); ok || j.replace {
		t.Fatal("changing the selection retained replacement approval")
	}
	j.toggleName(j.names[1].id)
	j.replace = true
	copyReq, ok := s.jobImportCopyRequest()
	if !ok || copyReq.ExpectedConflicts == nil || !slices.Equal(*copyReq.ExpectedConflicts, []string{"score"}) {
		t.Fatalf("request did not guard the approved conflict: %+v", copyReq)
	}
	replaced := datasession.Object{Name: "score", Type: "data.frame", Table: true, Rows: 50, Columns: 3}
	added := datasession.Object{Name: "fit", Type: "lm", Summary: "List of 12"}
	a.receiveScienceFor(a.project, copyReq, datasession.Response{
		OK: true, Objects: []datasession.Object{{Name: "unrequested"}},
		JobImport: &datasession.ScienceJobImport{
			Job: 4, State: "finished", Imported: true,
			Objects: []datasession.ScienceJobImportObject{
				{Name: "score", Kind: "value", Conflict: true, Copied: true}, {Name: "fit", Kind: "value", Copied: true},
			},
			CopiedObjects: []datasession.Object{replaced, added},
		},
	}, nil, nil)
	if !slices.Equal(s.objects, []datasession.Object{replaced, objects[1], added}) || objects[0].Type != "numeric" ||
		!s.tables.recent.grid.stale || j.chosenCount() != 0 || !j.names[1].conflict || j.copyReport.copied != 2 {
		t.Fatalf("copy did not publish just the assigned objects and invalidate old data: %+v", s.objects)
	}
	j.setPreview([]datasession.ScienceJobImportObject{{Name: "estimate", Kind: "value"}}, false)
	j.toggleName(j.names[0].id)
	fresh, ok := s.jobImportCopyRequest()
	wire, err := json.Marshal(fresh)
	if !ok || err != nil || !strings.Contains(string(wire), `"expectedConflicts":[]`) {
		t.Fatalf("an empty set of approved conflicts was omitted: %s %v", wire, err)
	}
	a.receiveScienceFor(a.project, fresh, datasession.Response{ErrorCode: "jobConflictsChanged"}, nil, nil)
	if j.previewed || j.chosenCount() != 0 || len(s.objects) != 3 || len(a.notifications.list) != 1 ||
		a.notifications.list[0].text != i18n.Shared(a.language(), "desktop.science.job.changed") {
		t.Fatal("a stale plan left a check or changed the displayed workspace")
	}
}

func TestScienceJobManagerProtectedBindings(t *testing.T) {
	_, s := scienceJobManagerApp()
	j := &s.jobs
	j.script.SetText("analysis.R")
	j.syncSupply([]datasession.Object{{Name: "pin"}, {Name: "ok"}})
	j.toggleSupply(j.supply[0].id)
	s.objects = []datasession.Object{
		{Name: "pin", Binding: "private"}, {Name: "lazy", Binding: "lazy"},
		{Name: "live", Binding: "active"}, {Name: "ok"},
	}
	j.syncSupply(s.objects)
	if j.supplyCount() != 0 {
		t.Fatal("a foreground name retained its selection after becoming private")
	}
	for _, item := range j.supply {
		j.toggleSupply(item.id)
	}
	start, ok := s.jobStartRequest()
	if !ok || !slices.Equal(start.Names, []string{"ok"}) {
		t.Fatalf("protected names in job input: %v", start.Names)
	}
	j.token = 0
	j.adopt(&datasession.ScienceJob{ID: 1, State: "finished"})
	j.setPreview([]datasession.ScienceJobImportObject{
		{Name: "pin", Kind: "value", Conflict: true, Protected: true},
	}, false)
	j.toggleName(j.names[0].id)
	if j.chosenCount() != 0 || j.conflicts != 0 {
		t.Fatal("a private result was available for replacement")
	}
}

func TestScienceJobManagerRejectsUnexpectedReplacement(t *testing.T) {
	a, s := scienceJobManagerApp()
	s.jobs.adopt(&datasession.ScienceJob{ID: 2, State: "finished"})
	s.jobs.setPreview([]datasession.ScienceJobImportObject{{Name: "result", Kind: "value"}}, false)
	s.jobs.toggleName(s.jobs.names[0].id)
	for _, mismatch := range []struct {
		conflict bool
		summary  string
	}{{true, "result"}, {false, "other"}} {
		req, ok := s.jobImportCopyRequest()
		if !ok {
			t.Fatal("could not request a checked result")
		}
		a.receiveScienceFor(a.project, req, datasession.Response{OK: true, JobImport: &datasession.ScienceJobImport{
			Job: 2, State: "finished", Imported: true,
			Objects:       []datasession.ScienceJobImportObject{{Name: "result", Conflict: mismatch.conflict, Copied: true}},
			CopiedObjects: []datasession.Object{{Name: mismatch.summary}},
		}}, nil, nil)
		if len(s.objects) != 0 || s.jobs.copyReport.total != 0 || s.jobs.chosenCount() != 1 {
			t.Fatal("copy accepted an unapproved replacement or an unrelated object summary")
		}
	}
}

func TestScienceJobManagerParkedFailure(t *testing.T) {
	a, active := scienceJobManagerApp()
	active.jobs.adopt(&datasession.ScienceJob{ID: 1, State: "running"})
	away := &scienceState{provider: &integrations.R}
	away.jobs.adopt(&datasession.ScienceJob{ID: 1, State: "running"})
	check, ok := away.jobStatusRequest()
	if !ok {
		t.Fatal("could not request job status")
	}
	a.applyScienceJob(away, check, datasession.Response{Error: "status unavailable"})
	if len(a.notifications.list) != 0 || active.jobs.failure != "" || active.jobs.paused ||
		away.jobs.failure != "status unavailable" || !away.jobs.paused {
		t.Fatal("a background console posted an error to the foreground")
	}
	retry, ok := away.jobStatusRequest()
	if !ok {
		t.Fatal("could not retry a failed job status")
	}
	a.applyScienceJob(away, retry, datasession.Response{OK: true, Job: &datasession.ScienceJob{ID: 1, State: "finished"}})
	if away.jobs.failure != "" || away.jobs.paused || active.jobs.current.State != "running" {
		t.Fatal("retry did not clear just the owning console's error")
	}
}

func TestScienceJobManagerBoundsLongLogRows(t *testing.T) {
	log := strings.Repeat("输出", 40000) + "\n  detail\n"
	j := scienceJobs{current: &datasession.ScienceJob{ID: 1, State: "failed", LogReported: true, Log: log}}
	lines := j.reportedLogLines()
	if len(lines) != 2 || len(lines[0]) > 4096 || !utf8.ValidString(lines[0]) || !strings.HasSuffix(lines[0], "…") ||
		lines[1] != "  detail" || j.logText != log {
		t.Fatal("log rows should be bounded without modifying the text available to Copy")
	}
}

func TestScienceJobManagerRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 launches a local Rscript background job")
	}
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	script := "score <- data.frame(result = c(training, training + 1L))\njobSetProgress(100L)\nmessage('model ready')\n"
	if err := os.WriteFile(filepath.Join(p.root, "model.R"), []byte(script), 0600); err != nil {
		t.Fatal(err)
	}
	a.sendScience(p, datasession.Request{Op: "execute", Code: "training <- 5L; score <- -1L"})
	h.settleChain()
	client, console := s.client, s.console
	if client == nil || !slices.ContainsFunc(s.objects, func(item datasession.Object) bool { return item.Name == "training" }) {
		t.Fatal("the test R session did not publish foreground objects")
	}
	j := &s.jobs
	j.script.SetText("model.R")
	h.clickLabeled(h.shared("desktop.science.job.title"))
	h.clickLabeled("training")
	if !slices.Equal(j.supplyNames(), []string{"training"}) {
		t.Fatal("the selected input did not reach the draft")
	}
	h.clickLabeled(h.shared("desktop.science.job.start"))
	if j.current == nil || j.supplyReport.copied != 1 {
		t.Fatal("the background script did not start with its input")
	}
	// Advance the driver's clock without any further clicks. The child runs
	// independently, so observe status replies until it exits or times out.
	deadline := time.Now().Add(15 * time.Second)
	for j.firstStatus || j.current.State == "running" {
		if time.Now().After(deadline) {
			t.Fatalf("no terminal status: first=%v token=%d busy=%v", j.firstStatus, j.token, s.busy)
		}
		if err := h.driver.Advance(scienceJobRefreshInterval); err != nil {
			t.Fatal(err)
		}
		h.settleChain()
		if j.current == nil || j.paused || j.token != 0 && !s.busy {
			t.Fatal("automatic refresh failed or stranded the job request")
		}
	}
	if j.current.State != "finished" || !strings.Contains(j.current.Log, "model ready") ||
		j.current.Progress == nil || *j.current.Progress != 100 || s.client != client || s.console != console {
		t.Fatal("the selected job's output, progress or foreground console was lost")
	}
	h.clickLabeled(h.shared("desktop.science.job.preview"))
	index := slices.IndexFunc(j.names, func(item scienceJobPreviewName) bool { return item.name == "score" })
	if index < 0 || !j.names[index].conflict || j.chosenCount() != 0 {
		t.Fatal("result preview did not mark the existing score")
	}
	h.click(center(h.hit(j.resultsCatalog.list.RowID(index))))
	replace := i18n.SharedFormat(a.language(), "desktop.science.job.replace", map[string]string{"count": "1"})
	h.clickLabeled(replace)
	if !j.replace || j.chosenCount() != 1 {
		t.Fatal("replacement approval was unavailable for the selected result")
	}
	h.clickLabeled(h.shared("ui.done"))
	h.clickLabeled(h.shared("desktop.science.job.title"))
	if j.replace || j.chosenCount() != 1 {
		t.Fatal("reopening should preserve selection but clear replacement approval")
	}
	h.clickLabeled(replace)
	h.clickLabeled(h.shared("desktop.science.job.copySelected"))
	idx := slices.IndexFunc(s.objects, func(item datasession.Object) bool { return item.Name == "score" })
	if idx < 0 || !s.objects[idx].Table || s.objects[idx].Rows != 2 || s.objects[idx].Columns != 1 ||
		j.copyReport != (scienceJobTransfer{copied: 1, total: 1}) || s.console != console || s.client != client {
		t.Fatal("copy did not replace just the approved result in the same foreground session")
	}
}
