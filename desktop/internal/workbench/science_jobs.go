package workbench

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"unicode"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/desktop/internal/treelist"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/ui"
)

// Job replies stay on the desktop. The interpreter never sees the token.
var scienceJobToken atomic.Uint64

// A copy or a start sends at most this many names. The session rejects a longer list.
const (
	scienceJobImportNameLimit = 64
	scienceJobPreviewVisible  = 4
)

// scienceJobs is the one background job this console is showing. The percent,
// elapsed milliseconds, and log text come from jobStatus. A start reply's
// elapsed and log are not shown. An empty log is blank. A missing log is not
// painted as a line, and elapsed is never read from the log. A rerun uses
// jobRerun and does not copy objects or take a foreground name list. A
// finished or failed job can list its names. Copy sends only the checked
// names. A running job is not copied. Start runs one project script and sends
// only the checked foreground names. Nothing in that list is checked until
// the user checks it.
type scienceJobs struct {
	current   *datasession.ScienceJob
	token     uint64
	names     []scienceJobPreviewName
	pending   []string
	truncated bool
	nextName  int
	list      ui.ListState
	logLines  []string
	logList   ui.ListState

	script     ui.Field
	supply     []scienceJobPreviewName
	nextSupply int
	supplyList ui.ListState
}

// scienceJobPreviewName is one name from a jobImport preview. id is local to
// this list. The session name is not used as a row key.
type scienceJobPreviewName struct {
	id       int
	name     string
	conflict bool
	chosen   bool
}

func cloneScienceJob(job *datasession.ScienceJob) *datasession.ScienceJob {
	if job == nil {
		return nil
	}
	next := *job
	if job.Progress != nil {
		value := *job.Progress
		next.Progress = &value
	}
	if job.Elapsed != nil {
		value := *job.Elapsed
		next.Elapsed = &value
	}
	return &next
}

func (s *scienceState) jobStatusRequest() (datasession.Request, bool) {
	if s == nil || s.jobs.current == nil || s.jobs.current.ID <= 0 {
		return datasession.Request{}, false
	}
	s.jobs.token = scienceJobToken.Add(1)
	return datasession.Request{
		Op: "jobStatus", Job: s.jobs.current.ID, Silent: true, JobToken: s.jobs.token,
	}, true
}

// A running job stays the one child process. Start is only for when that
// process is not running. The request names one project script and, when
// any foreground name is checked, only those names. It does not carry code,
// a job id, or a plan, and it does not name every foreground object.
func (s *scienceState) jobStartRequest() (datasession.Request, bool) {
	if s == nil {
		return datasession.Request{}, false
	}
	s.jobs.syncSupply(s.objects)
	if !s.jobStartReady() {
		return datasession.Request{}, false
	}
	path := strings.TrimSpace(s.jobs.script.Text())
	names := s.jobs.supplyNames()
	s.jobs.token = scienceJobToken.Add(1)
	req := datasession.Request{
		Op: "jobStart", Path: path, Silent: true, JobToken: s.jobs.token,
	}
	if len(names) > 0 {
		req.Names = names
	}
	return req, true
}

func (s *scienceState) jobStartReady() bool {
	if s == nil || s.active() != &integrations.R {
		return false
	}
	if s.jobs.current != nil && s.jobs.current.State == "running" {
		return false
	}
	if !scienceJobScriptPath(strings.TrimSpace(s.jobs.script.Text())) {
		return false
	}
	return s.jobs.supplyCount() <= scienceJobImportNameLimit
}

// scienceJobScriptPath is the syntactic half of a project R script. The
// session still refuses a missing file, a symlink, and a path outside the
// project, and it does not start a process for those.
func scienceJobScriptPath(path string) bool {
	if path == "" || len(path) > 4096 || !utf8.ValidString(path) {
		return false
	}
	if !strings.HasSuffix(path, ".R") && !strings.HasSuffix(path, ".r") {
		return false
	}
	if strings.Contains(path, "\\") || strings.HasPrefix(path, "/") {
		return false
	}
	if len(path) >= 2 && path[1] == ':' {
		return false
	}
	for _, r := range path {
		if unicode.IsControl(r) {
			return false
		}
	}
	for _, part := range strings.Split(path, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}

// A running job stays the one child process. Rerun is only for a job that
// has already stopped, and the request carries no code, path, import, or names.
func (s *scienceState) jobRerunRequest() (datasession.Request, bool) {
	if s == nil || s.jobs.current == nil || s.jobs.current.ID <= 0 || s.jobs.current.State == "running" {
		return datasession.Request{}, false
	}
	s.jobs.token = scienceJobToken.Add(1)
	return datasession.Request{
		Op: "jobRerun", Job: s.jobs.current.ID, Silent: true, JobToken: s.jobs.token,
	}, true
}

// Finished and failed jobs recorded names. A running job has not, and a
// cancelled job does not keep them.
func (s *scienceState) jobCanImport() bool {
	if s == nil || s.jobs.current == nil || s.jobs.current.ID <= 0 {
		return false
	}
	switch s.jobs.current.State {
	case "finished", "failed":
		return true
	default:
		return false
	}
}

// Preview lists every recorded name and copies nothing. It sends no names,
// so the session cannot treat it as a copy of the whole job.
func (s *scienceState) jobImportPreviewRequest() (datasession.Request, bool) {
	if !s.jobCanImport() {
		return datasession.Request{}, false
	}
	s.jobs.token = scienceJobToken.Add(1)
	s.jobs.pending = nil
	return datasession.Request{
		Op: "jobImport", Job: s.jobs.current.ID, Plan: true, Silent: true, JobToken: s.jobs.token,
	}, true
}

// Copy sends the checked names and no plan field. Unchecked names are left
// out. There is no request that asks for every name.
func (s *scienceState) jobImportCopyRequest() (datasession.Request, bool) {
	if !s.jobCanImport() {
		return datasession.Request{}, false
	}
	names := s.jobs.chosenNames()
	if len(names) == 0 || len(names) > scienceJobImportNameLimit {
		return datasession.Request{}, false
	}
	s.jobs.token = scienceJobToken.Add(1)
	s.jobs.pending = names
	return datasession.Request{
		Op: "jobImport", Job: s.jobs.current.ID, Names: names, Silent: true, JobToken: s.jobs.token,
	}, true
}

func scienceJobImportName(name string) bool {
	if name == "" || len(name) > 256 || !utf8.ValidString(name) {
		return false
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func (s *scienceJobs) chosenNames() []string {
	if s == nil {
		return nil
	}
	names := make([]string, 0, len(s.names))
	seen := make(map[string]struct{}, len(s.names))
	for _, item := range s.names {
		if !item.chosen || !scienceJobImportName(item.name) {
			continue
		}
		if _, ok := seen[item.name]; ok {
			continue
		}
		seen[item.name] = struct{}{}
		names = append(names, item.name)
	}
	return names
}

func (s *scienceJobs) chosenCount() int {
	return len(s.chosenNames())
}

func (s *scienceJobs) toggleName(id int) {
	for i := range s.names {
		if s.names[i].id != id {
			continue
		}
		if !s.names[i].chosen && s.chosenCount() >= scienceJobImportNameLimit {
			return
		}
		s.names[i].chosen = !s.names[i].chosen
		return
	}
}

func (s *scienceJobs) supplyNames() []string {
	if s == nil {
		return nil
	}
	var names []string
	seen := make(map[string]struct{}, len(s.supply))
	for _, item := range s.supply {
		if !item.chosen || !scienceJobImportName(item.name) {
			continue
		}
		if _, ok := seen[item.name]; ok {
			continue
		}
		seen[item.name] = struct{}{}
		names = append(names, item.name)
	}
	return names
}

func (s *scienceJobs) supplyCount() int {
	return len(s.supplyNames())
}

func (s *scienceJobs) toggleSupply(id int) {
	for i := range s.supply {
		if s.supply[i].id != id {
			continue
		}
		if !s.supply[i].chosen && s.supplyCount() >= scienceJobImportNameLimit {
			return
		}
		s.supply[i].chosen = !s.supply[i].chosen
		return
	}
}

func scienceJobSameNames(items []scienceJobPreviewName, names []string) bool {
	if len(items) != len(names) {
		return false
	}
	for i := range items {
		if items[i].name != names[i] {
			return false
		}
	}
	return true
}

// syncSupply keeps checks for names that are still in the foreground.
// A name that was not checked stays unchecked, including one newly listed.
func (s *scienceJobs) syncSupply(objects []datasession.Object) {
	if s == nil {
		return
	}
	names := make([]string, 0, len(objects))
	seen := make(map[string]struct{}, len(objects))
	for _, object := range objects {
		if !scienceJobImportName(object.Name) {
			continue
		}
		if _, ok := seen[object.Name]; ok {
			continue
		}
		seen[object.Name] = struct{}{}
		names = append(names, object.Name)
	}
	if scienceJobSameNames(s.supply, names) {
		return
	}
	previous := make(map[string]scienceJobPreviewName, len(s.supply))
	for _, item := range s.supply {
		previous[item.name] = item
	}
	next := make([]scienceJobPreviewName, 0, len(names))
	for _, name := range names {
		row := scienceJobPreviewName{name: name}
		if old, ok := previous[name]; ok {
			row.id, row.chosen = old.id, old.chosen
		} else {
			s.nextSupply++
			row.id = s.nextSupply
		}
		next = append(next, row)
	}
	s.supply = next
	s.supplyList = ui.ListState{}
}

func (s *scienceJobs) clearNames() {
	s.names = nil
	s.pending = nil
	s.truncated = false
	s.list = ui.ListState{}
}

// A new job, or a job that is running again, does not keep the previous
// name list. Refreshing the same finished job keeps the checks.
func (s *scienceJobs) adopt(job *datasession.ScienceJob) {
	if job == nil || s.current == nil || s.current.ID != job.ID || job.State == "running" {
		s.clearNames()
	}
	s.current = cloneScienceJob(job)
}

func (s *scienceJobs) setPreview(items []datasession.ScienceJobImportObject, truncated bool) {
	previous := make(map[string]scienceJobPreviewName, len(s.names))
	for _, item := range s.names {
		previous[item.name] = item
	}
	next := make([]scienceJobPreviewName, 0, len(items))
	seen := make(map[string]struct{}, len(items))
	for _, item := range items {
		if !scienceJobImportName(item.Name) {
			continue
		}
		if _, ok := seen[item.Name]; ok {
			continue
		}
		seen[item.Name] = struct{}{}
		row := scienceJobPreviewName{name: item.Name, conflict: item.Conflict}
		if old, ok := previous[item.Name]; ok {
			row.id, row.chosen = old.id, old.chosen
		} else {
			s.nextName++
			row.id = s.nextName
		}
		next = append(next, row)
	}
	s.names = next
	s.truncated = truncated
	s.list = ui.ListState{}
}

func scienceJobImportMatches(sent []string, report *datasession.ScienceJobImport) bool {
	if report == nil || len(sent) == 0 || len(report.Objects) != len(sent) {
		return false
	}
	copied := 0
	for i, name := range sent {
		item := report.Objects[i]
		if item.Name != name {
			return false
		}
		if item.Copied {
			copied++
		}
	}
	return report.Imported == (copied > 0)
}

// Only a copied name that was in the request is added. The rest of the
// foreground list stays where it is.
func appendCopiedJobNames(objects []datasession.Object, sent []string, report *datasession.ScienceJobImport) []datasession.Object {
	allowed := make(map[string]struct{}, len(sent))
	for _, name := range sent {
		allowed[name] = struct{}{}
	}
	for _, item := range report.Objects {
		if !item.Copied {
			continue
		}
		if _, ok := allowed[item.Name]; !ok || !scienceJobImportName(item.Name) {
			continue
		}
		if slices.ContainsFunc(objects, func(object datasession.Object) bool { return object.Name == item.Name }) {
			continue
		}
		objects = append(objects, datasession.Object{Name: item.Name})
	}
	return objects
}

func (a *App) receiveScienceJob(p *project, req datasession.Request, reply datasession.Response) {
	if p == nil || p != a.project || p.science.active() != &integrations.R {
		return
	}
	s := &p.science
	if req.JobToken == 0 || s.jobs.token != req.JobToken {
		return
	}
	// Start can be the first job. Status, rerun, and import name one that
	// is already on this panel.
	if s.jobs.current == nil && req.Op != "jobStart" {
		return
	}
	s.jobs.token = 0
	if !reply.OK {
		if reply.Error != "" {
			a.operationFailed("science_job", errors.New(reply.Error))
			a.notifyError(reply.Error)
		}
		return
	}
	switch req.Op {
	case "jobStart":
		// reply.Objects, reply.Log, and the job log are not applied here.
		// The names were sent with the request. A later click does not send
		// them again while this job is running.
		if reply.Job == nil || reply.Job.ID <= 0 || reply.Job.State == "" {
			a.refuseScienceJobStart()
			return
		}
		// jobStatus paints elapsed and the log, including a reported zero.
		// A start reply's count and log are not shown.
		started := *reply.Job
		started.Elapsed = nil
		started.Log = ""
		started.LogReported = false
		s.jobs.adopt(&started)
	case "jobStatus":
		if reply.Job == nil || reply.Job.ID != req.Job || reply.Job.ID != s.jobs.current.ID {
			return
		}
		// Replace the record. A missing percent stays missing, including
		// when the previous record had one.
		s.jobs.adopt(reply.Job)
	case "jobRerun":
		if reply.JobRerun == nil || reply.JobRerun.Imported || reply.Job == nil ||
			reply.JobRerun.Source != s.jobs.current.ID || reply.JobRerun.Job != reply.Job.ID {
			a.operationRejected("science_job", "import")
			a.notifyError(i18n.Shared(a.language(), "desktop.science.job.refusedImport"))
			return
		}
		// The new job has its own percent. Do not keep the previous one,
		// and do not read reply.Objects into the foreground list.
		s.jobs.adopt(reply.Job)
	case "jobImport":
		// reply.Objects is not the chosen names. Leaving it unread keeps an
		// unchosen name, including one listed in that catalog, out of the
		// foreground.
		report := reply.JobImport
		if report == nil || report.Job != req.Job || report.Job != s.jobs.current.ID {
			a.refuseScienceJobImport()
			return
		}
		if req.Plan {
			if report.Imported || len(req.Names) != 0 {
				a.refuseScienceJobImport()
				return
			}
			s.jobs.setPreview(report.Objects, report.Truncated)
			return
		}
		if !scienceJobImportMatches(s.jobs.pending, report) {
			s.jobs.pending = nil
			a.refuseScienceJobImport()
			return
		}
		sent := s.jobs.pending
		s.jobs.pending = nil
		if report.Imported {
			s.objects = appendCopiedJobNames(s.objects, sent, report)
		}
	}
}

func (a *App) refuseScienceJobImport() {
	a.operationRejected("science_job", "names")
	a.notifyError(i18n.Shared(a.language(), "desktop.science.job.refusedNames"))
}

func (a *App) refuseScienceJobStart() {
	a.operationRejected("science_job", "start")
	a.notifyError(i18n.Shared(a.language(), "desktop.science.job.refusedStart"))
}

func scienceJobStateLabel(lang i18n.Language, state string) string {
	switch state {
	case "running":
		return i18n.Shared(lang, "desktop.science.job.running")
	case "finished":
		return i18n.Shared(lang, "desktop.science.job.finished")
	case "failed":
		return i18n.Shared(lang, "desktop.science.job.failed")
	case "cancelled":
		return i18n.Shared(lang, "desktop.science.job.cancelled")
	default:
		return i18n.Shared(lang, "desktop.science.job.unknown")
	}
}

func scienceJobProgressLabel(lang i18n.Language, progress *int) string {
	if progress == nil {
		return i18n.Shared(lang, "desktop.science.job.noProgress")
	}
	return i18n.SharedFormat(lang, "desktop.science.job.progress", map[string]string{
		"percent": strconv.Itoa(*progress),
	})
}

func scienceJobElapsedLabel(lang i18n.Language, elapsed *int) (string, bool) {
	if elapsed == nil {
		return "", false
	}
	return i18n.SharedFormat(lang, "desktop.science.job.elapsed", map[string]string{
		"milliseconds": strconv.Itoa(*elapsed),
	}), true
}

// splitScienceJobLog keeps the session's lines. A trailing newline does not
// add a blank row. An empty string has no rows. Elapsed is not parsed here.
func splitScienceJobLog(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = strings.TrimSuffix(text, "\n")
	if text == "" {
		return nil
	}
	return strings.Split(text, "\n")
}

// reportedLogLines is empty when the reply omitted log or sent an empty
// string. Those two stay distinct on the job record. Neither invents a line.
func (s *scienceJobs) reportedLogLines() []string {
	if s == nil || s.current == nil || !s.current.LogReported || s.current.Log == "" {
		if len(s.logLines) != 0 {
			s.logLines = nil
			s.logList = ui.ListState{}
		}
		return nil
	}
	lines := splitScienceJobLog(s.current.Log)
	if !slices.Equal(s.logLines, lines) {
		s.logLines = lines
		s.logList = ui.ListState{}
	}
	return s.logLines
}

// scienceJobBar shows the recorded job's session percent, elapsed
// milliseconds, and log text, and offers rerun once that job is no longer
// running. Start sends one new job and only the checked foreground names. A
// finished or failed job can also list its names and copy the checked ones.
// It draws nothing for another language.
func (a *App) scienceJobBar(c ui.C, p *project, send func(datasession.Request)) {
	if p == nil || p.science.active() != &integrations.R {
		return
	}
	p.science.jobs.syncSupply(p.science.objects)
	job := p.science.jobs.current
	lang := a.language()
	ui.Column(c).FillWidth().Shrink(0).Children(func() {
		if job != nil {
			ui.Row(c.Part("status")).FillWidth().Height(logToolbarHeight).Shrink(0).Items(ui.Center).PadX(8).Gap(6).Children(func() {
				if job.Name != "" {
					ui.Text(c.Part("name"), job.Name).Shrink(1).MinWidth(0).Ellipsis().EllipsisTooltip(true)
				}
				ui.Text(c.Part("state"), scienceJobStateLabel(lang, job.State)).Shrink(0).Color(a.colors.Subtle)
				ui.Text(c.Part("progress"), scienceJobProgressLabel(lang, job.Progress)).Shrink(0)
				if elapsed, ok := scienceJobElapsedLabel(lang, job.Elapsed); ok {
					ui.Text(c.Part("elapsed"), elapsed).Shrink(0)
				}
				refresh := i18n.Shared(lang, "desktop.science.job.refresh")
				if ui.Button(c.Part("refresh"), refresh).Small().Shrink(0).Clicked() {
					if req, ok := p.science.jobStatusRequest(); ok {
						send(req)
					}
				}
				rerun := i18n.Shared(lang, "desktop.science.job.rerun")
				if ui.Button(c.Part("rerun"), rerun).Small().Shrink(0).Disabled(job.State == "running").Clicked() {
					if req, ok := p.science.jobRerunRequest(); ok {
						send(req)
					}
				}
			})
			a.scienceJobLog(c, &p.science.jobs)
		}
		a.scienceJobStart(c, p, lang, send)
		if job != nil {
			a.scienceJobChooser(c, p, lang, p.science.jobCanImport(), send)
		}
	})
}

// scienceJobLog paints the session's log lines. An empty or omitted log
// paints nothing, so a running job with no output yet has no placeholder line.
func (a *App) scienceJobLog(c ui.C, jobs *scienceJobs) {
	lines := jobs.reportedLogLines()
	if len(lines) == 0 {
		return
	}
	jobs.logList.Key = func(i int) int {
		if i < 0 {
			return 1
		}
		return i + 1
	}
	ui.List(c.Part("log"), &jobs.logList, len(lines), func(row ui.ListRow) {
		if row.Index < 0 || row.Index >= len(lines) {
			return
		}
		line := lines[row.Index]
		box := a.scienceListRow(row)
		box.Children(func() {
			ui.Text(row.C, line).Mono().Grow(1).MinWidth(0).Ellipsis().EllipsisTooltip(true)
		})
	}).Scrollbars().Label(i18n.Shared(a.language(), "desktop.science.job.log")).FillWidth().
		Height(scienceJobPreviewHeight(len(lines))).Shrink(0)
}

// scienceJobStart is the one control that starts a background job. It sends
// jobStart with the checked foreground names and has no control that sends
// every foreground name.
func (a *App) scienceJobStart(c ui.C, p *project, lang i18n.Language, send func(datasession.Request)) {
	jobs := &p.science.jobs
	ready := p.science.jobStartReady()
	ui.Row(c.Part("launch")).FillWidth().Height(logToolbarHeight).Shrink(0).Items(ui.Center).PadX(8).Gap(6).Children(func() {
		script := i18n.Shared(lang, "desktop.science.job.script")
		ui.TextField(c.Part("script"), &jobs.script, script, script).Grow(1).MinWidth(0).Shrink(1)
		start := i18n.Shared(lang, "desktop.science.job.start")
		if ui.Button(c.Part("start"), start).Small().Shrink(0).Disabled(!ready).Clicked() {
			a.performed("science.job.start", surfaceButton)
			if req, ok := p.science.jobStartRequest(); ok {
				send(req)
			}
		}
		ui.Button(c.Part("start-help"), i18n.Shared(lang, "native.moreInformation")).Icon(icons.Info).IconOnly().Ghost().Size(18, 18).Shrink(0).
			Tooltip(i18n.Shared(lang, "desktop.science.job.startHelp"))
	})
	a.scienceJobSupply(c, jobs)
}

// scienceJobChooser lists names from the preview and sends only the checked
// ones. It has no control that copies every name.
func (a *App) scienceJobChooser(c ui.C, p *project, lang i18n.Language, allowed bool, send func(datasession.Request)) {
	jobs := &p.science.jobs
	count := jobs.chosenCount()
	ui.Row(c.Part("choose")).FillWidth().Height(logToolbarHeight).Shrink(0).Items(ui.Center).PadX(8).Gap(6).Children(func() {
		preview := i18n.Shared(lang, "desktop.science.job.preview")
		if ui.Button(c.Part("preview"), preview).Small().Shrink(0).Disabled(!allowed).Clicked() {
			a.performed("science.job.previewNames", surfaceButton)
			if req, ok := p.science.jobImportPreviewRequest(); ok {
				send(req)
			}
		}
		copyLabel := i18n.Shared(lang, "desktop.science.job.copySelected")
		if ui.Button(c.Part("copy"), copyLabel).Small().Shrink(0).Disabled(!allowed || count == 0 || count > scienceJobImportNameLimit).Clicked() {
			a.performed("science.job.copySelected", surfaceButton)
			if req, ok := p.science.jobImportCopyRequest(); ok {
				send(req)
			}
		}
		ui.Button(c.Part("choose-help"), i18n.Shared(lang, "native.moreInformation")).Icon(icons.Info).IconOnly().Ghost().Size(18, 18).Shrink(0).
			Tooltip(i18n.Shared(lang, "desktop.science.job.chooseHelp"))
		if jobs.truncated {
			ui.Text(c.Part("truncated"), i18n.Shared(lang, "desktop.science.job.truncated")).Shrink(1).MinWidth(0).Ellipsis().EllipsisTooltip(true).Color(a.colors.Subtle)
		}
		if count > scienceJobImportNameLimit {
			ui.Text(c.Part("limit"), i18n.SharedFormat(lang, "desktop.science.job.tooMany", map[string]string{
				"count": strconv.Itoa(scienceJobImportNameLimit),
			})).Shrink(1).MinWidth(0).Ellipsis().EllipsisTooltip(true).Color(a.colors.Subtle)
		}
	})
	a.scienceJobNames(c, jobs, allowed)
}

func scienceJobPreviewHeight(count int) float32 {
	if count > scienceJobPreviewVisible {
		count = scienceJobPreviewVisible
	}
	if count < 1 {
		count = 1
	}
	return float32(count) * float32(treelist.RowHeight+4)
}

func (a *App) scienceJobNames(c ui.C, jobs *scienceJobs, enabled bool) {
	if jobs == nil || len(jobs.names) == 0 {
		return
	}
	lang := a.language()
	jobs.list.Key = func(i int) int {
		if i < 0 || i >= len(jobs.names) {
			return i + 1
		}
		return jobs.names[i].id
	}
	jobs.list.Label = func(i int) string {
		if i < 0 || i >= len(jobs.names) {
			return ""
		}
		return jobs.names[i].name
	}
	full := jobs.chosenCount() >= scienceJobImportNameLimit
	ui.List(c.Part("names"), &jobs.list, len(jobs.names), func(row ui.ListRow) {
		if row.Index < 0 || row.Index >= len(jobs.names) {
			return
		}
		item := jobs.names[row.Index]
		chosen := item.chosen
		blocked := !enabled || (!chosen && full)
		box := a.scienceListRow(row)
		toggle := false
		box.Children(func() {
			toggle = ui.Checkbox(row.C.Part("pick"), &chosen, "").Label(item.name).Disabled(blocked).Changed()
			if item.conflict {
				ui.Text(row.C.Part("conflict"), i18n.Shared(lang, "desktop.science.job.conflict")).Shrink(0).Color(a.colors.Subtle)
			}
		})
		if !blocked && (toggle || box.Clicked()) {
			id := item.id
			row.C.After(func() { jobs.toggleName(id) })
		}
	}).Scrollbars().Label(i18n.Shared(lang, "desktop.science.job.names")).FillWidth().
		Height(scienceJobPreviewHeight(len(jobs.names))).Shrink(0)
}

func (a *App) scienceJobSupply(c ui.C, jobs *scienceJobs) {
	if jobs == nil || len(jobs.supply) == 0 {
		return
	}
	lang := a.language()
	jobs.supplyList.Key = func(i int) int {
		if i < 0 || i >= len(jobs.supply) {
			return i + 1
		}
		return jobs.supply[i].id
	}
	jobs.supplyList.Label = func(i int) string {
		if i < 0 || i >= len(jobs.supply) {
			return ""
		}
		return jobs.supply[i].name
	}
	full := jobs.supplyCount() >= scienceJobImportNameLimit
	ui.List(c.Part("supply"), &jobs.supplyList, len(jobs.supply), func(row ui.ListRow) {
		if row.Index < 0 || row.Index >= len(jobs.supply) {
			return
		}
		item := jobs.supply[row.Index]
		chosen := item.chosen
		blocked := !chosen && full
		box := a.scienceListRow(row)
		toggle := false
		box.Children(func() {
			toggle = ui.Checkbox(row.C.Part("pick"), &chosen, "").Label(item.name).Disabled(blocked).Changed()
		})
		if !blocked && (toggle || box.Clicked()) {
			id := item.id
			row.C.After(func() { jobs.toggleSupply(id) })
		}
	}).Scrollbars().Label(i18n.Shared(lang, "desktop.science.job.supply")).FillWidth().
		Height(scienceJobPreviewHeight(len(jobs.supply))).Shrink(0)
}
