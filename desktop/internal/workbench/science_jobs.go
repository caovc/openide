package workbench

import (
	"errors"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/ui"
)

// Job replies stay on the desktop. The interpreter never sees the token.
var scienceJobToken atomic.Uint64

// A copy or a start sends at most this many names. The session rejects a longer list.
const (
	scienceJobImportNameLimit = 64
	scienceJobPreviewVisible  = 4
	scienceJobHistoryLimit    = 8 // The session retains the eight most recent jobs.
	scienceJobRefreshInterval = time.Second
)

// A console keeps one visible job and a bounded picker of previous runs.
// Keep only identifiers and titles for previous runs. Their output and
// results are requested from the owning R session when selected again.
type scienceJobs struct {
	open        bool
	current     *datasession.ScienceJob
	recent      []scienceJobRef
	token       uint64
	switching   int
	nextPoll    time.Duration
	paused      bool
	firstStatus bool
	failure     string

	logText  string
	logLines []string
	logList  ui.ListState

	script, directory  ui.Field
	supply             []scienceJobPreviewName
	supplySource       []datasession.Object
	nextSupply, inputs int
	supplyCatalog      scienceCatalog[scienceJobPreviewName]
	supplyReport       scienceJobTransfer

	names                         []scienceJobPreviewName
	pending                       []string
	truncated, previewed, replace bool
	nextName, chosen, conflicts   int
	resultsCatalog                scienceCatalog[scienceJobPreviewName]
	copyReport                    scienceJobTransfer
}

type scienceJobRef struct {
	id   int
	name string
}

type scienceJobTransfer struct {
	copied, total int
}

// The row key belongs to this list, so the same binding in the input
// and output lists can have different checks and transfer outcomes.
type scienceJobPreviewName struct {
	id                        int
	name                      string
	conflict, chosen, blocked bool
	attempted, copied         bool
}

func isScienceJobRequest(req datasession.Request) bool {
	switch req.Op {
	case "jobStart", "jobStatus", "jobCancel", "jobRerun", "jobImport":
		return true
	}
	return false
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
	if s == nil || s.workspaceFile != nil || s.jobs.token != 0 || s.jobs.current == nil || s.jobs.current.ID <= 0 {
		return datasession.Request{}, false
	}
	s.jobs.token = scienceJobToken.Add(1)
	return datasession.Request{
		Op: "jobStatus", Job: s.jobs.current.ID, Silent: true, JobToken: s.jobs.token,
	}, true
}

func (s *scienceState) jobCancelRequest() (datasession.Request, bool) {
	if s == nil || s.busy || s.active() != &integrations.R || s.jobs.current == nil ||
		s.jobs.current.State != "running" {
		return datasession.Request{}, false
	}
	req, ok := s.jobStatusRequest()
	if !ok {
		return datasession.Request{}, false
	}
	req.Op = "jobCancel"
	return req, true
}

func (s *scienceState) jobHistoryRequest(id int) (datasession.Request, bool) {
	if s == nil || s.busy || s.jobs.current == nil || s.jobs.current.State == "running" ||
		id == s.jobs.current.ID || !slices.ContainsFunc(s.jobs.recent, func(item scienceJobRef) bool { return item.id == id }) {
		return datasession.Request{}, false
	}
	req, ok := s.jobStatusRequest()
	if !ok {
		return datasession.Request{}, false
	}
	req.Job = id
	s.jobs.switching = id
	return req, true
}

// Only a visible, active console schedules a refresh. A failed refresh
// waits for a manual retry, and a foreground evaluation always takes priority.
func (s *scienceState) jobPoll(now time.Duration) (time.Duration, bool) {
	j := &s.jobs
	if s.busy || s.workspaceFile != nil || j.token != 0 || j.paused || j.current == nil || (!j.firstStatus && j.current.State != "running") {
		return 0, false
	}
	if j.nextPoll == 0 {
		j.nextPoll = now + scienceJobRefreshInterval
	}
	return j.nextPoll - now, true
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
		Op: "jobStart", Path: path, Directory: strings.TrimSpace(s.jobs.directory.Text()), Silent: true, JobToken: s.jobs.token,
	}
	if len(names) > 0 {
		req.Names = names
	}
	return req, true
}

func (s *scienceState) jobStartReady() bool {
	if s == nil || s.busy || s.jobs.token != 0 || s.active() != &integrations.R {
		return false
	}
	if s.jobs.current != nil && s.jobs.current.State == "running" {
		return false
	}
	if !scienceJobScriptPath(strings.TrimSpace(s.jobs.script.Text())) {
		return false
	}
	dir := strings.TrimSpace(s.jobs.directory.Text())
	return (dir == "" || scienceJobRelativePath(dir)) && s.jobs.supplyCount() <= scienceJobImportNameLimit
}

// scienceJobScriptPath is the syntactic half of a project R script. The
// session still refuses a missing file, a symlink, and a path outside the
// project, and it does not start a process for those.
func scienceJobScriptPath(path string) bool {
	return (strings.HasSuffix(path, ".R") || strings.HasSuffix(path, ".r")) && scienceJobRelativePath(path)
}

func scienceJobRelativePath(path string) bool {
	if path == "" || len(path) > 4096 || !utf8.ValidString(path) {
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

func (a *App) scienceJobEditorScript(p *project) string {
	d := a.selectedEditorDocument()
	if a.project != p || scienceSource(p, d) != &integrations.R || d.dirty() || d.view.IsComposing() {
		return ""
	}
	path, ok := projectRelative(p.root, d.path)
	if !ok || !scienceJobScriptPath(path) || strings.TrimSpace(path) != path {
		return ""
	}
	return path
}

func (p *project) scienceJobUnsaved(path string) bool {
	if !scienceJobScriptPath(path) {
		return false
	}
	d := p.docs.byPath(filepath.Join(p.root, filepath.FromSlash(path)))
	return d != nil && d.view != nil && (d.dirty() || d.view.IsComposing())
}

// A running job stays the one child process. Rerun is only for a job that
// has already stopped, and the request carries no code, path, import, or names.
func (s *scienceState) jobRerunRequest() (datasession.Request, bool) {
	if s == nil || s.busy || s.jobs.token != 0 || s.jobs.current == nil || s.jobs.current.ID <= 0 || s.jobs.current.State == "running" {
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
	if s == nil || s.busy || s.jobs.token != 0 || s.jobs.current == nil || s.jobs.current.ID <= 0 {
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
	if len(names) == 0 || len(names) > scienceJobImportNameLimit || (s.jobs.conflicts != 0 && !s.jobs.replace) {
		return datasession.Request{}, false
	}
	s.jobs.token = scienceJobToken.Add(1)
	conflicts := make([]string, 0, s.jobs.conflicts)
	for _, item := range s.jobs.names {
		if item.chosen && item.conflict {
			conflicts = append(conflicts, item.name)
		}
	}
	s.jobs.pending = slices.Clone(names)
	return datasession.Request{
		Op: "jobImport", Job: s.jobs.current.ID, Names: names, ExpectedConflicts: &conflicts, Silent: true, JobToken: s.jobs.token,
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

// Both lists are deduplicated when the session publishes a snapshot.
// Collect explicit names only on submission, never in the paint loop.
func scienceJobSelection(items []scienceJobPreviewName) []string {
	var names []string
	for _, item := range items {
		if item.chosen && !item.blocked {
			names = append(names, item.name)
		}
	}
	return names
}

func (s *scienceJobs) chosenNames() []string { return scienceJobSelection(s.names) }
func (s *scienceJobs) chosenCount() int      { return s.chosen }
func (s *scienceJobs) supplyNames() []string { return scienceJobSelection(s.supply) }
func (s *scienceJobs) supplyCount() int      { return s.inputs }

func (s *scienceJobs) toggleName(id int) {
	if s.token != 0 {
		return
	}
	for i := range s.names {
		item := &s.names[i]
		if item.id != id || item.blocked {
			continue
		}
		if !item.chosen && s.chosen >= scienceJobImportNameLimit {
			return
		}
		delta := 1
		if item.chosen {
			delta = -1
		}
		item.chosen = !item.chosen
		s.chosen += delta
		if item.conflict {
			s.conflicts += delta
		}
		s.replace = false
		return
	}
}

func (s *scienceJobs) toggleSupply(id int) {
	for i := range s.supply {
		item := &s.supply[i]
		if item.id != id || item.blocked {
			continue
		}
		if item.chosen {
			s.inputs--
		} else if s.inputs < scienceJobImportNameLimit {
			s.inputs++
		} else {
			return
		}
		item.chosen = !item.chosen
		return
	}
}

// syncSupply keeps checks for names that are still in the foreground.
// Never carry a check over to a private or unevaluated binding.
func (s *scienceJobs) syncSupply(objects []datasession.Object) {
	if s == nil || len(s.supplySource) == len(objects) && (len(objects) == 0 || &s.supplySource[0] == &objects[0]) {
		return
	}
	s.supplySource = objects
	previous := make(map[string]scienceJobPreviewName, len(s.supply))
	for _, item := range s.supply {
		previous[item.name] = item
	}
	s.inputs = 0
	next := make([]scienceJobPreviewName, 0, len(objects))
	seen := make(map[string]struct{}, len(objects))
	for _, object := range objects {
		if !scienceJobImportName(object.Name) {
			continue
		}
		if _, ok := seen[object.Name]; ok {
			continue
		}
		seen[object.Name] = struct{}{}
		row, exists := previous[object.Name]
		if !exists {
			s.nextSupply++
			row.id, row.name = s.nextSupply, object.Name
		}
		row.blocked = object.Binding != ""
		if row.blocked {
			row.chosen = false
		}
		if row.chosen {
			s.inputs++
		}
		next = append(next, row)
	}
	if slices.Equal(s.supply, next) {
		return
	}
	s.supply = next
	s.supplyCatalog.snapshot = nil
}

func (s *scienceJobs) clearNames() {
	s.names = nil
	s.pending = nil
	s.truncated, s.previewed, s.replace = false, false, false
	s.chosen, s.conflicts = 0, 0
	s.resultsCatalog = scienceCatalog[scienceJobPreviewName]{}
	s.copyReport = scienceJobTransfer{}
}

// A new job, or a job that is running again, does not keep the previous
// name list. Refreshing the same finished job keeps the checks.
func (s *scienceJobs) adopt(job *datasession.ScienceJob) {
	changed := job == nil || s.current == nil || s.current.ID != job.ID
	if changed || job.State == "running" || job.State == "cancelled" {
		s.clearNames()
	}
	if changed {
		s.logLines, s.logText, s.logList = nil, "", ui.ListState{}
		s.supplyReport = scienceJobTransfer{}
		for i := range s.supply {
			s.supply[i].attempted, s.supply[i].copied = false, false
		}
	}
	if job != nil && !slices.ContainsFunc(s.recent, func(item scienceJobRef) bool { return item.id == job.ID }) {
		if len(s.recent) >= scienceJobHistoryLimit {
			s.recent = slices.Delete(s.recent, 0, 1)
		}
		s.recent = append(s.recent, scienceJobRef{id: job.ID, name: job.Name})
	}
	s.firstStatus, s.paused, s.nextPoll = false, false, 0
	s.current = cloneScienceJob(job)
}

func (s *scienceJobs) setPreview(items []datasession.ScienceJobImportObject, truncated bool) {
	previous := make(map[string]scienceJobPreviewName, len(s.names))
	for _, item := range s.names {
		previous[item.name] = item
	}
	s.chosen, s.conflicts, s.replace, s.previewed = 0, 0, false, true
	s.copyReport = scienceJobTransfer{}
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
		row := scienceJobPreviewName{name: item.Name, conflict: item.Conflict, blocked: item.Protected || item.Kind != "" && item.Kind != "value"}
		if old, ok := previous[item.Name]; ok {
			row.id, row.chosen = old.id, old.chosen && !row.blocked
			if row.chosen {
				s.chosen++
				if row.conflict {
					s.conflicts++
				}
			}
		} else {
			s.nextName++
			row.id = s.nextName
		}
		next = append(next, row)
	}
	s.names = next
	s.truncated = truncated
	s.resultsCatalog.snapshot = nil
}

// A transfer report is ordered like the submitted names, including
// protected bindings which R skipped. It is never a workspace inventory.
func scienceJobTransferMatches(sent []string, rows []datasession.ScienceJobImportObject, transferred bool) bool {
	if len(sent) == 0 || len(rows) != len(sent) {
		return false
	}
	copied := false
	for i, name := range sent {
		item := rows[i]
		if item.Name != name || item.Copied && (item.Protected || item.Kind != "" && item.Kind != "value") {
			return false
		}
		copied = copied || item.Copied
	}
	return transferred == copied
}

func scienceJobImportMatches(req datasession.Request, report *datasession.ScienceJobImport) bool {
	if report == nil || req.ExpectedConflicts == nil || !scienceJobTransferMatches(req.Names, report.Objects, report.Imported) {
		return false
	}
	// Conflict rows follow the same order as the requested names. Neither
	// an extra replacement nor a missing conflict matches this approval.
	expected := *req.ExpectedConflicts
	for _, row := range report.Objects {
		if !row.Conflict {
			continue
		}
		if len(expected) == 0 || expected[0] != row.Name {
			return false
		}
		expected = expected[1:]
	}
	if len(expected) != 0 {
		return false
	}
	// Older sessions report only names. A session supplying summaries must
	// include exactly the successful assignments, in the same order.
	if report.CopiedObjects == nil {
		return true
	}
	copied := 0
	for _, row := range report.Objects {
		if !row.Copied {
			continue
		}
		if copied >= len(report.CopiedObjects) || report.CopiedObjects[copied].Name != row.Name {
			return false
		}
		copied++
	}
	return len(report.CopiedObjects) == copied
}

func scienceJobOutcomes(items []scienceJobPreviewName, rows []datasession.ScienceJobImportObject) scienceJobTransfer {
	transfer := scienceJobTransfer{total: len(rows)}
	outcomes := make(map[string]bool, len(rows))
	for _, row := range rows {
		outcomes[row.Name] = row.Copied
		if row.Copied {
			transfer.copied++
		}
	}
	for i := range items {
		items[i].copied, items[i].attempted = outcomes[items[i].name]
	}
	return transfer
}

// Only a copied name that was in the request is added. Clone the catalog
// even for a replacement, so the Variables tree discards stale children.
func appendCopiedJobNames(objects []datasession.Object, report *datasession.ScienceJobImport) []datasession.Object {
	updates := make(map[string]datasession.Object, len(report.Objects))
	for _, row := range report.Objects {
		if row.Copied {
			updates[row.Name] = datasession.Object{Name: row.Name}
		}
	}
	for _, object := range report.CopiedObjects {
		updates[object.Name] = object
	}
	next := make([]datasession.Object, len(objects), len(objects)+len(updates))
	copy(next, objects)
	for i, object := range next {
		if value, ok := updates[object.Name]; ok {
			next[i] = value
			delete(updates, object.Name)
		}
	}
	for _, row := range report.Objects {
		if value, ok := updates[row.Name]; ok {
			next = append(next, value)
		}
	}
	return next
}

func (a *App) dispatchScienceJob(p *project, req datasession.Request) {
	s := &p.science
	if req.JobToken == 0 || s.jobs.token != req.JobToken {
		return
	}
	valid := func() bool {
		return a.canSwitchScienceProfile(p) && s.active() == &integrations.R && p.scienceProfile() == &integrations.R
	}
	if !valid() {
		s.jobs.token, s.jobs.pending, s.jobs.switching = 0, nil, 0
		return
	}
	if p.trust.allowed() {
		a.sendScience(p, req)
		return
	}
	s.jobs.token, s.jobs.pending, s.jobs.switching = 0, nil, 0
	if req.Op != "jobStart" {
		return
	}
	client, generation := s.client, s.rGeneration
	s.jobs.open = false
	a.requireProjectTrust(p, func() {
		if !valid() || !p.trust.allowed() || s.client != client || s.rGeneration != generation {
			return
		}
		s.jobs.syncSupply(s.objects)
		if !s.jobStartReady() || strings.TrimSpace(s.jobs.script.Text()) != req.Path ||
			strings.TrimSpace(s.jobs.directory.Text()) != req.Directory || p.scienceJobUnsaved(req.Path) ||
			!slices.Equal(s.jobs.supplyNames(), req.Names) {
			return
		}
		s.jobs.token = req.JobToken
		a.sendScience(p, req)
	})
}

func (a *App) receiveScienceJob(p *project, req datasession.Request, reply datasession.Response) {
	if p == nil || p != a.project || p.science.active() != &integrations.R {
		return
	}
	a.applyScienceJob(&p.science, req, reply)
}

// The receiving console may have been parked while the request was in flight.
// Never look up the currently selected console when publishing its result.
func (a *App) applyScienceJob(s *scienceState, req datasession.Request, reply datasession.Response) {
	j := &s.jobs
	if req.JobToken == 0 || j.token != req.JobToken {
		return
	}
	switching, sent := j.switching, j.pending
	j.token, j.switching, j.pending, j.replace = 0, 0, nil, false
	j.failure = ""
	if j.current == nil && req.Op != "jobStart" {
		return
	}
	if !reply.OK {
		if req.Op == "jobStatus" {
			j.paused = true
		}
		if req.Op == "jobImport" && reply.ErrorCode == "jobConflictsChanged" {
			j.clearNames()
			a.operationRejected("science_job", "conflicts_changed")
			a.scienceJobError(s, i18n.Shared(a.language(), "desktop.science.job.changed"))
			return
		}
		if reply.Error != "" {
			a.operationFailed("science_job", errors.New(reply.Error))
			a.scienceJobError(s, reply.Error)
		}
		return
	}
	switch req.Op {
	case "jobStart", "jobRerun":
		if req.Op == "jobRerun" {
			run := reply.JobRerun
			if run == nil || run.Imported || reply.Job == nil || run.Source != j.current.ID ||
				run.Source != req.Job || run.Job != reply.Job.ID || run.Source == run.Job {
				a.operationRejected("science_job", "import")
				a.scienceJobError(s, i18n.Shared(a.language(), "desktop.science.job.refusedImport"))
				return
			}
		}
		if reply.Job == nil || reply.Job.ID <= 0 || reply.Job.State == "" {
			a.operationRejected("science_job", "start")
			a.scienceJobError(s, i18n.Shared(a.language(), "desktop.science.job.refusedStart"))
			return
		}
		// Poll once even if a very short script has already finished.
		// Only status replies publish the new job's elapsed time and log.
		started := *reply.Job
		started.Elapsed, started.Log, started.LogReported = nil, "", false
		j.adopt(&started)
		j.firstStatus = true
		if r := reply.JobSupply; req.Op == "jobStart" && r != nil && r.Job == started.ID &&
			scienceJobTransferMatches(req.Names, r.Objects, r.Supplied) {
			j.supplyReport = scienceJobOutcomes(j.supply, r.Objects)
			if j.supplyReport.copied < j.supplyReport.total {
				a.operationRejected("science_job", "skipped_inputs")
			}
		}
	case "jobStatus", "jobCancel":
		job := reply.Job
		if job == nil || job.State == "" || job.ID != req.Job || (req.Job != j.current.ID && req.Job != switching) {
			j.paused = true
			a.operationRejected("science_job", "status")
			a.scienceJobError(s, i18n.Shared(a.language(), "desktop.science.job.invalidStatus"))
			return
		}
		if req.Op == "jobCancel" && (job.State == "running" || job.Alive) {
			a.operationRejected("science_job", "still_running")
			a.scienceJobError(s, i18n.Shared(a.language(), "desktop.science.job.cancelFailed"))
			return
		}
		// A job may have finished between pressing Stop and receipt in R.
		j.adopt(job)
	case "jobImport":
		// The top-level Objects slice is not the chosen names. Never read it.
		report := reply.JobImport
		if report == nil || report.Job != req.Job || report.Job != j.current.ID || !s.jobCanImport() ||
			(report.State != "" && report.State != j.current.State) {
			a.refuseScienceJobImport(s)
			return
		}
		if req.Plan {
			if report.Imported || len(req.Names) != 0 || len(report.CopiedObjects) != 0 ||
				slices.ContainsFunc(report.Objects, func(item datasession.ScienceJobImportObject) bool { return item.Copied }) {
				a.refuseScienceJobImport(s)
				return
			}
			j.setPreview(report.Objects, report.Truncated)
			return
		}
		if !slices.Equal(sent, req.Names) || !scienceJobImportMatches(req, report) {
			a.refuseScienceJobImport(s)
			return
		}
		j.copyReport = scienceJobOutcomes(j.names, report.Objects)
		if j.copyReport.copied < j.copyReport.total {
			a.operationRejected("science_job", "skipped_results")
		}
		// A second import now conflicts even if the previous one did not.
		for i := range j.names {
			item := &j.names[i]
			if item.copied {
				item.conflict = true
			}
			item.chosen = false
		}
		j.chosen, j.conflicts = 0, 0
		if report.Imported {
			s.objects = appendCopiedJobNames(s.objects, report)
			s.tables.markStale()
		}
	}
}

func (a *App) refuseScienceJobImport(s *scienceState) {
	a.operationRejected("science_job", "names")
	a.scienceJobError(s, i18n.Shared(a.language(), "desktop.science.job.refusedNames"))
}

func (a *App) scienceJobError(s *scienceState, message string) {
	if a.project != nil && &a.project.science == s {
		a.notifyError(message)
		return
	}
	// A parked console may have its own job #1. Keep errors with their
	// owner until it is shown again, away from the visible console's toasts.
	s.jobs.failure = message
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
			s.logLines, s.logText = nil, ""
			s.logList = ui.ListState{}
		}
		return nil
	}
	if s.logText != s.current.Log {
		follow := len(s.logLines) == 0 || s.logList.AtEnd()
		s.logText = s.current.Log
		s.logLines = splitScienceJobLog(s.logText)
		// A script may print the entire log as a single line. Bound text
		// shaping for a visible row while keeping the full log for Copy.
		const maxRowBytes = 4096
		for i, line := range s.logLines {
			if len(line) > maxRowBytes {
				end := maxRowBytes - len("…")
				for end > 0 && !utf8.RuneStart(line[end]) {
					end--
				}
				s.logLines[i] = line[:end] + "…"
			}
		}
		if follow {
			s.logList.ScrollToEnd()
		}
	}
	return s.logLines
}
