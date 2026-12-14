package workbench

import (
	"errors"
	"strconv"
	"sync/atomic"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/ui"
)

// Job replies stay on the desktop. The interpreter never sees the token.
var scienceJobToken atomic.Uint64

// scienceJobs is the one background job this console is showing. The percent
// comes from jobStatus. A rerun uses jobRerun and does not copy objects.
type scienceJobs struct {
	current *datasession.ScienceJob
	token   uint64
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

// A running job stays the one child process. Rerun is only for a job that
// has already stopped, and the request carries no code, path, or import.
func (s *scienceState) jobRerunRequest() (datasession.Request, bool) {
	if s == nil || s.jobs.current == nil || s.jobs.current.ID <= 0 || s.jobs.current.State == "running" {
		return datasession.Request{}, false
	}
	s.jobs.token = scienceJobToken.Add(1)
	return datasession.Request{
		Op: "jobRerun", Job: s.jobs.current.ID, Silent: true, JobToken: s.jobs.token,
	}, true
}

func (a *App) receiveScienceJob(p *project, req datasession.Request, reply datasession.Response) {
	if p == nil || p != a.project || p.science.active() != &integrations.R {
		return
	}
	s := &p.science
	if req.JobToken == 0 || s.jobs.token != req.JobToken || s.jobs.current == nil {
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
	case "jobStatus":
		if reply.Job == nil || reply.Job.ID != req.Job || reply.Job.ID != s.jobs.current.ID {
			return
		}
		// Replace the record. A missing percent stays missing, including
		// when the previous record had one.
		s.jobs.current = cloneScienceJob(reply.Job)
	case "jobRerun":
		if reply.JobRerun == nil || reply.JobRerun.Imported || reply.Job == nil ||
			reply.JobRerun.Source != s.jobs.current.ID || reply.JobRerun.Job != reply.Job.ID {
			a.operationRejected("science_job", "import")
			a.notifyError(i18n.Shared(a.language(), "desktop.science.job.refusedImport"))
			return
		}
		// The new job has its own percent. Do not keep the previous one,
		// and do not read reply.Objects into the foreground list.
		s.jobs.current = cloneScienceJob(reply.Job)
	}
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

// scienceJobBar shows the recorded job's session percent and offers rerun
// once that job is no longer running. It draws nothing for another language.
func (a *App) scienceJobBar(c ui.C, p *project, send func(datasession.Request)) {
	if p == nil || p.science.active() != &integrations.R || p.science.jobs.current == nil {
		return
	}
	job := p.science.jobs.current
	lang := a.language()
	ui.Row(c).FillWidth().Height(logToolbarHeight).Shrink(0).Items(ui.Center).PadX(8).Gap(6).Children(func() {
		if job.Name != "" {
			ui.Text(c.Part("name"), job.Name).Shrink(1).MinWidth(0).Ellipsis().EllipsisTooltip(true)
		}
		ui.Text(c.Part("state"), scienceJobStateLabel(lang, job.State)).Shrink(0).Color(a.colors.Subtle)
		ui.Text(c.Part("progress"), scienceJobProgressLabel(lang, job.Progress)).Shrink(0)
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
}
