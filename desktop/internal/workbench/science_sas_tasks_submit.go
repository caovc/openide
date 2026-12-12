package workbench

import "github.com/caovc/openide/desktop/internal/datasession"

// Acknowledgement belongs to the whole preview. A change in a join, filter
// or limit can change what will be written without changing the table name.
func (d *sasTaskDraft) review(code string) {
	if dst := d.spec.Destination(); dst != d.destination || d.reviewedCode != code {
		d.destination, d.reviewedCode, d.confirmed = dst, code, false
	}
	if d.validation != nil && d.validation.preview != code {
		d.validation = nil
	}
	if code == "" {
		d.preview.sync("", "")
	}
}

func (d *sasTaskDraft) submission(preview string) (datasession.Request, bool) {
	if !d.open || d.browsing || !d.ready() || preview == "" || preview != d.reviewedCode ||
		d.destination != d.spec.Destination() || d.destination != "" && !d.confirmed {
		return datasession.Request{}, false
	}
	code, err := d.spec.Build()
	if err != nil || code != preview {
		return datasession.Request{}, false
	}
	return datasession.Request{Op: "execute", Code: code, Complete: true}, true
}

func (a *App) submitSASTask(p *project, d *sasTaskDraft, title, preview string, step bool) {
	current := func() bool {
		return a.sasFlowProject(p) && !p.science.busy && p.science.sasTaskView.task == d
	}
	if !current() {
		return
	}
	req, ok := d.submission(preview)
	if !ok {
		return
	}
	if step {
		v := &p.science.sasFlowView
		n := len(v.steps)
		a.addSASFlowStep(p, title, req.Code)
		if len(v.steps) > n {
			d.open, p.science.sasTaskView.task = false, nil
		}
		return
	}
	client := p.science.client
	a.requireProjectTrust(p, func() {
		if !current() || !p.trust.allowed() || p.science.client != client {
			return
		}
		// A trust prompt may outlive the draft or the reviewed SQL.
		if _, ok := d.submission(preview); !ok {
			return
		}
		a.sendScience(p, req)
		if p.science.busy {
			d.open, p.science.sasTaskView.task = false, nil
		}
	})
}
