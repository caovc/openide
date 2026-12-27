package workbench

import "github.com/caovc/openide/desktop/internal/datasession"

// The first request after a live debugger exits must drain its graphics
// device, even when revalidating or saving the next script will fail.
// Reserve only the current session. Switching consoles cancels this launch
// but still lets the parked console finish collecting its own artifacts.
func (a *App) refreshDebugConsole(p *project, session *debugSession) {
	s, d := &p.science, &p.debug
	rerun := session.rerunConsole && session.generation == d.generation && d.rerun != nil && !d.preparing && d.activeSession() == nil
	if !session.reached.Load() {
		// No stream was opened, so no script could have been submitted.
		if rerun {
			d.rerun()
		}
		return
	}
	if rerun {
		s.debugRerun = session
		d.preparing = true
	}
	a.sendScience(p, datasession.Request{Op: "objects", Silent: true, AfterDebug: true})
	if rerun && !s.busy {
		// A rejected submission has no completion callback.
		p.cancelDebugRerun()
	}
}

func (p *project) cancelDebugRerun() {
	if p.science.debugRerun != nil {
		p.science.debugRerun = nil
		p.debug.preparing = false
	}
}

// The UI captured the owner when sending the catalog, and (if selected)
// when receiveScienceFor synchronously submitted the package tree lookup.
// No later console operation can satisfy either part of that request.
func (a *App) finishDebugRerun(p *project, owner *debugSession, req datasession.Request, reply datasession.Response, err error) {
	s, d := &p.science, &p.debug
	if owner == nil || s.debugRerun != owner {
		return
	}
	catalog := req.Op == "objects" && req.AfterDebug
	environment := req.Op == "environment" && req.Environment != "" && s.panels.objects.environment == req.Environment && reply.Environment == req.Environment && reply.EnvironmentObjects != nil
	valid := d.preparing && d.generation == owner.generation && d.rerun != nil && d.activeSession() == nil &&
		a.project == p && !a.closingProject && p.ctx.Err() == nil && p.trust.allowed() && !p.trust.asking &&
		owner.console.matches(p) && s.rStarted && !s.client.ArkDebugFailed() && s.client.ArtifactContext().Err() == nil &&
		err == nil && reply.OK && !reply.Interrupted && req.Silent && req.AgentCall == "" && (catalog || environment)
	if valid && catalog && s.busy && s.panels.objects.environment != "" {
		return
	}
	p.cancelDebugRerun()
	if valid && !s.busy {
		d.rerun()
	}
}
