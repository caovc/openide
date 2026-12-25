package workbench

import "github.com/caovc/openide/integrations/rproj"

// The console can be stopped or switched to SAS independently of the editor.
// A .Rproj decision belongs to the open project, not to a particular kernel.
func localRProject(p *project) bool {
	return p != nil && p.ctx != nil && p.ctx.Err() == nil && !p.standalone && p.remote == nil
}

func rProjectScript(p *project, d *document) bool {
	if !localRProject(p) || !scienceRSectionDocument(p, d) || d.scratch || p.root == "" {
		return false
	}
	_, ok := projectRelative(p.root, d.path)
	return ok
}

func (p *project) scriptIndent() rproj.Indent {
	if !p.trust.allowed() || p.rproj.root != p.root || !p.rproj.ready || p.rproj.failed {
		return rproj.Indent{}
	}
	return p.rproj.report.Indent
}

func projectScriptIndent(p *project, d *document) string {
	if !rProjectScript(p, d) {
		return ""
	}
	return p.scriptIndent().Unit
}

func scriptIndentPreference(p *project, d *document) string {
	if !rProjectScript(p, d) {
		return ""
	}
	if d.rIndentChoice != "" {
		return d.rIndentChoice
	}
	return p.scriptIndent().Unit
}

func (a *App) setupScriptIndent(p *project, d *document) {
	if d == nil || d.view == nil {
		return
	}
	if !rProjectScript(p, d) {
		d.rIndentChoice = ""
	} else if p.trust.allowed() {
		a.ensureScienceRproj(p)
	}
	a.applyScriptIndent(p, d)
}

func (a *App) applyScriptIndent(p *project, d *document) {
	if d == nil || d.view == nil {
		return
	}
	unit := scriptIndentPreference(p, d)
	d.view.SetIndentPreference(unit)
	if preview := a.documentPreviewView(d); preview != nil {
		preview.SetIndentPreference(unit)
	}
}

func (a *App) applyProjectIndents(p *project) {
	for _, d := range p.docs.list {
		a.applyScriptIndent(p, d)
	}
}

func (a *App) updateScriptIndentTrust(p *project, trusted bool) {
	if !localRProject(p) {
		return
	}
	// Do not apply an old safe-mode summary while reading the current file.
	if trusted {
		for _, d := range p.docs.list {
			if rProjectScript(p, d) {
				p.rproj.ready = false
				a.reloadScienceRproj(p)
				break
			}
		}
	}
	a.applyProjectIndents(p)
}

// Keep the session report unchanged. It records only Encoding. The workbench
// also explains the effective editor fields, including ignored duplicates.
func (p *project) projectOptions() scienceRprojState {
	v := p.rproj
	n := p.scriptIndent().Count()
	v.report.Adopted += n
	v.report.Ignored -= n
	return v
}
