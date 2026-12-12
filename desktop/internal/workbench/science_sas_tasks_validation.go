package workbench

import (
	"strings"

	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
	"github.com/1lck/Lithe-IDEA/desktop/internal/i18n"
	"github.com/vivaui/viva/gfx"
)

// Keep the ordinary program and the submitted SELECT distinct. A validation
// can never confirm the destination or replace what Copy and Run will use.
type sasQueryValidation struct {
	preview, pending, log string
	unavailable, failed   bool
	tab                   int
	output                scienceTranscript
}

func (d *sasTaskDraft) currentQuery(preview string) bool {
	if d == nil || !d.open || d.browsing || d.spec.Mode != "query" || !d.ready() || preview == "" {
		return false
	}
	code, err := d.spec.Build()
	return err == nil && code == preview
}

func (d *sasTaskDraft) beginValidation(preview string) (datasession.Request, bool) {
	if !d.currentQuery(preview) {
		return datasession.Request{}, false
	}
	program, err := d.spec.BuildValidation()
	if err != nil {
		return datasession.Request{}, false
	}
	d.validation = &sasQueryValidation{preview: preview, pending: program}
	// Silent keeps the editor open. Leave Complete false to prevent the
	// session's optional ODS HTML wrapper from emitting a report.
	return datasession.Request{Op: "execute", Code: program, Silent: true}, true
}

func (a *App) validateSASQuery(p *project, d *sasTaskDraft, preview string) {
	if !a.sasFlowProject(p) || p.science.sasTaskView.task != d || p.science.busy || !d.currentQuery(preview) {
		return
	}
	d.validation = nil
	client := p.science.client
	a.requireProjectTrust(p, func() {
		// The prompt can outlive the dialog, session, or query settings.
		if !a.sasFlowProject(p) || !p.trust.allowed() || p.science.sasTaskView.task != d ||
			p.science.busy || p.science.client != client {
			return
		}
		req, ok := d.beginValidation(preview)
		if !ok {
			return
		}
		a.sendScience(p, req)
		if !p.science.busy {
			d.validation = nil
		}
	})
}

// The session serializes submissions. Match the exact pending program,
// never a prefix in a user-authored or agent-authored SQL statement.
func (v *sasTaskView) validating(req datasession.Request) bool {
	d := v.task
	return d != nil && d.open && d.spec.Mode == "query" && d.validation != nil &&
		d.validation.pending != "" && d.validation.pending == req.Code &&
		req.Op == "execute" && req.Silent && !req.Complete && !req.HTML && req.AgentCall == "" && req.FlowStep == ""
}

func (v *sasTaskView) receiveValidation(req datasession.Request, r datasession.Response, err error) {
	if !v.validating(req) {
		return
	}
	d, check := v.task, v.task.validation
	if !d.currentQuery(check.preview) {
		d.validation = nil
		return
	}
	check.pending = ""
	check.unavailable, check.failed = err != nil, !r.OK || r.Error != ""
	check.log = strings.TrimRight(r.Log, "\r\n")
	for _, message := range []string{r.Diagnostics, r.Error} {
		if message = strings.TrimSpace(message); message != "" && !strings.Contains(check.log, message) {
			if check.log != "" {
				check.log += "\n"
			}
			check.log += message
		}
	}
	if strings.TrimSpace(check.log) != "" {
		check.tab, check.output.wrap = 1, true
	} else {
		check.log = ""
	}
}

// A successful COM call is not evidence that SAS validated the statement.
// Logs can be localized, truncated or suppressed, or NOEXEC may be active.
func (a *App) sasValidationStatus(p *project, d *sasTaskDraft) (string, gfx.Color) {
	lang, check := a.language(), d.validation
	switch {
	case check != nil && check.pending != "":
		return i18n.Shared(lang, "desktop.sasTasks.validationPending"), a.colors.Accent
	case p.science.busy:
		return i18n.Shared(lang, "desktop.science.busy"), a.colors.Subtle
	case !p.trust.allowed():
		return i18n.Shared(lang, "desktop.sasTasks.validationTrust"), a.colors.Subtle
	case check != nil && check.unavailable:
		return i18n.Shared(lang, "desktop.sasTasks.validationUnavailable"), a.theme.Danger
	case check != nil && check.log == "":
		return i18n.Shared(lang, "desktop.sasTasks.validationEmpty"), a.colors.Warning
	case check != nil && check.failed:
		return i18n.Shared(lang, "desktop.sasTasks.validationError"), a.theme.Danger
	case check != nil:
		return i18n.Shared(lang, "desktop.sasTasks.validationReview"), a.colors.Subtle
	case p.science.client == nil:
		return i18n.Shared(lang, "desktop.sasTasks.validationOffline"), a.colors.Subtle
	default:
		return i18n.Shared(lang, "desktop.sasTasks.validationLocal"), a.colors.Subtle
	}
}
