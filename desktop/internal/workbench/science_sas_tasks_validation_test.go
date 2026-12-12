package workbench

import (
	"strings"
	"testing"

	"github.com/1lck/Lithe-IDEA/desktop/internal/core"
	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
	"github.com/caovc/openide/integrations/sascode"
)

func sasValidationDialog(t *testing.T, trusted bool) (*harness, *sasTaskDraft) {
	t.Helper()
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	a.applyProjectTrust(p, trusted)
	seedSASTasks(&p.science)
	p.science.sasResults.htmlEnabled = true
	a.openSASTask(p, "WORK.SALES", "query")
	d := p.science.sasTaskView.task
	d.spec.Target = "WORK.REPORT"
	d.spec.Filters = []sascode.Filter{{Column: 1, Op: "eq", Value: "O'Brien"}}
	h.redraw()
	h.settleChain()
	if d.confirmed || p.science.client != nil || !strings.Contains(d.preview.source, "create table WORK.'REPORT'n") {
		t.Fatal("local preview must not start SAS or grant permission to write")
	}
	return h, d
}

func TestScienceSASValidationTrustAndBusy(t *testing.T) {
	h, d := sasValidationDialog(t, false)
	a, p := h.app, h.app.project
	s := &p.science
	validate := h.shared("desktop.sasTasks.validate")
	s.busy = true
	h.redraw()
	a.validateSASQuery(p, d, d.preview.source)
	if p.trust.asking || d.validation != nil || s.client != nil {
		t.Fatal("busy validation started a request")
	}
	s.busy = false
	h.redraw()
	h.clickLabeled(validate)
	h.settleChain()
	if !p.trust.asking || len(a.prompts.queue) != 1 || d.validation != nil || s.client != nil {
		t.Fatal("validation must ask for trust before starting a SAS session")
	}
	a.answerPrompt(nil)
	h.redraw()
	if p.trust.allowed() || d.confirmed || !d.open || d.validation != nil || s.client != nil || s.sasTaskView.task != d {
		t.Fatal("declining trust changed the query or fabricated a validation result")
	}
	if status, _ := a.sasValidationStatus(p, d); status != h.shared("desktop.sasTasks.validationTrust") {
		t.Fatalf("missing trust explanation: %q", status)
	}
}

func TestScienceSASValidationLogAndEdit(t *testing.T) {
	h, d := sasValidationDialog(t, true)
	a, p := h.app, h.app.project
	s := &p.science
	preview := d.preview.source
	if status, _ := a.sasValidationStatus(p, d); status != h.shared("desktop.sasTasks.validationOffline") {
		t.Fatalf("offline status %q", status)
	}
	req, ok := d.beginValidation(preview)
	if !ok || !s.sasTaskView.validating(req) || !strings.HasPrefix(req.Code, "proc sql;\n  validate select ") ||
		strings.Contains(req.Code, "REPORT") || !strings.Contains(req.Code, "'O''Brien'") || req.HTML || req.Complete || !req.Silent {
		t.Fatalf("unsafe validation submission: %+v", req)
	}
	s.busy = true
	h.redraw()
	if status, _ := a.sasValidationStatus(p, d); status != h.shared("desktop.sasTasks.validationPending") {
		t.Fatal("no pending status")
	}
	// Deliver a real session response through the normal routing logic
	// without starting COM on the host running the UI test.
	const line = "NOTE: SQL statement was valid."
	a.receiveScience(p, req, datasession.Response{OK: true, Log: line}, nil)
	h.redraw()
	h.settleChain()
	if d.validation == nil || d.validation.tab != 1 || d.validation.output.source != line ||
		s.sasTaskView.validating(req) || !strings.Contains(s.log, line) || len(s.sasResults.items) != 1 ||
		s.sasResults.items[0].source != req.Code || s.sasResults.items[0].log != line {
		t.Fatal("validation log did not reach both the draft and submission history")
	}
	if d.confirmed || !d.open || s.sasTaskView.task != d || s.client != nil || s.busy || len(s.sasFlowView.steps) != 0 {
		t.Fatal("validation ran, confirmed or discarded the task")
	}
	h.clickNamed(h.shared("desktop.sasTasks.preview"))
	h.settleChain()
	if d.validation.tab != 0 || d.preview.source != preview {
		t.Fatal("switching back changed the executable preview")
	}
	d.spec.Filters[0].Value = "new"
	h.redraw()
	if d.validation != nil || !strings.Contains(d.preview.source, "'new'") || d.confirmed {
		t.Fatal("editing the query retained the previous validation")
	}
	d.spec.Target = "work.bad;quit;"
	if req, ok = d.beginValidation(d.preview.source); ok || req.Code != "" || d.validation != nil {
		t.Fatal("invalid settings reused the previous preview")
	}
}

func TestScienceSASValidationResultEvidence(t *testing.T) {
	h, d := sasValidationDialog(t, true)
	a, p := h.app, h.app.project
	s := &p.science
	for _, sample := range []struct {
		reply datasession.Response
		key   string
	}{
		{datasession.Response{OK: true}, "validationEmpty"},
		{datasession.Response{OK: true, Log: "   \n\t"}, "validationEmpty"},
		{datasession.Response{OK: true, Log: "NOTE: PROC SQL set option NOEXEC."}, "validationReview"},
		{datasession.Response{OK: true, Log: "… truncated …"}, "validationReview"},
		{datasession.Response{OK: true, Log: "ERREUR: expression incorrecte"}, "validationReview"},
		{datasession.Response{Log: "ERROR: unexpected column", Error: "unexpected column"}, "validationError"},
	} {
		req, ok := d.beginValidation(d.preview.source)
		if !ok {
			t.Fatal("expected a validation request")
		}
		s.sasTaskView.receiveValidation(req, sample.reply, nil)
		if status, _ := a.sasValidationStatus(p, d); status != h.shared("desktop.sasTasks."+sample.key) {
			t.Fatalf("misleading validation status %q for %+v", status, sample.reply)
		}
	}
	req, ok := d.beginValidation(d.preview.source)
	if !ok {
		t.Fatal("retry did not generate a request")
	}
	s.client = datasession.New(p.ctx, s.provider, p.root)
	a.receiveScience(p, req, datasession.Response{}, datasession.ErrUnavailable)
	h.redraw()
	if status, _ := a.sasValidationStatus(p, d); status != h.shared("desktop.sasTasks.validationUnavailable") ||
		d.validation == nil || d.validation.log == "" || s.client != nil || s.sasTaskView.task != d ||
		d.spec.Target != "WORK.REPORT" || len(d.spec.Source.Columns) != 3 || d.confirmed {
		t.Fatalf("unavailable session lost draft or showed a result: %q", status)
	}
}

func TestScienceSASValidationRouting(t *testing.T) {
	s := &scienceState{}
	seedSASTasks(s)
	d := &sasTaskDraft{open: true}
	d.spec.Mode, d.spec.Source.Name = "query", "WORK.SALES"
	d.acceptSchema(s)
	s.sasTaskView.task = d
	preview, err := d.spec.Build()
	if err != nil {
		t.Fatal(err)
	}
	req, ok := d.beginValidation(preview)
	if !ok {
		t.Fatal("expected a pending request")
	}
	v := &s.sasTaskView
	for _, alter := range []func(*datasession.Request){
		func(r *datasession.Request) { r.Silent = false },
		func(r *datasession.Request) { r.Code += "run;" },
		func(r *datasession.Request) { r.AgentCall = "other" },
		func(r *datasession.Request) { r.FlowStep = "step" },
		func(r *datasession.Request) { r.HTML = true },
		func(r *datasession.Request) { r.Complete = true },
		func(r *datasession.Request) { r.Op = "inspect" },
	} {
		foreign := req
		alter(&foreign)
		v.receiveValidation(foreign, datasession.Response{OK: true, Log: "unrelated"}, nil)
		if v.validating(foreign) || !v.validating(req) || d.validation.log != "" {
			t.Fatalf("unrelated request affected validation: %+v", foreign)
		}
	}
	v.task = &sasTaskDraft{open: true, spec: d.spec}
	v.receiveValidation(req, datasession.Response{OK: true, Log: "old"}, nil)
	if v.task.validation != nil || v.validating(req) {
		t.Fatal("previous submission leaked into another draft")
	}
	v.task = d
	d.spec.Columns = []int{1}
	v.receiveValidation(req, datasession.Response{OK: true, Log: "old"}, nil)
	if d.validation != nil {
		t.Fatal("late response survived a changed SELECT")
	}
}
