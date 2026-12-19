package workbench

import (
	"context"
	"time"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/scienceprefs"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/ui"
)

// The snapshot is informational. No R request, index fetch, preference
// change or renv operation is needed to view it.
type sciencePackageSourceDialog struct {
	open                 bool
	generation, revision uint64
	root                 string
	configured           []string
	invalid              bool
	snapshot             scienceprefs.ProjectRepositories
	problem              error
	cancel               context.CancelFunc
	settings, project    ui.ListState
}

func (a *App) openPackageSources(p *project) {
	if p == nil || a.project != p || p.standalone || p.remote != nil || p.science.active() != &integrations.R {
		return
	}
	a.performed("science.packages.sources", surfaceMenu)
	generation, root := p.science.rGeneration, p.root
	a.requireProjectTrust(p, func() {
		s := &p.science
		if a.project != p || !p.trust.allowed() || p.ctx == nil || p.ctx.Err() != nil || p.root != root ||
			s.rGeneration != generation || s.active() != &integrations.R || s.panels.pending.Op != "" || s.busy {
			return
		}
		d := &sciencePackageSourceDialog{open: true, generation: generation, revision: p.trust.revision, root: root}
		s.panels.installer.sources = d
		s.panels.pending = datasession.Request{Op: "packageSources"}
		a.readPackageSources(p, d)
	})
}

func (a *App) currentPackageSources(p *project, d *sciencePackageSourceDialog) bool {
	return p != nil && a.project == p && d != nil && d.open && p.ctx != nil && p.ctx.Err() == nil &&
		p.root == d.root && p.trust.allowed() && p.trust.revision == d.revision && !p.standalone && p.remote == nil &&
		p.science.active() == &integrations.R && p.science.rGeneration == d.generation &&
		p.science.panels.pending.Op == "packageSources" && p.science.panels.installer.sources == d
}

func (v *sciencePanels) closePackageSources() {
	if d := v.installer.sources; d != nil {
		d.open = false
		if d.cancel != nil {
			d.cancel()
		}
		v.installer.sources = nil
	}
	if v.pending.Op == "packageSources" {
		v.pending = datasession.Request{}
	}
}

func (a *App) readPackageSources(p *project, d *sciencePackageSourceDialog) {
	if !a.currentPackageSources(p, d) || d.cancel != nil {
		return
	}
	repos, err := a.settings.Science.Repositories()
	d.configured, d.invalid = repos, err != nil
	d.settings, d.project = ui.ListState{}, ui.ListState{}
	d.snapshot, d.problem = scienceprefs.ProjectRepositories{}, nil
	root, allowed := d.root, p.trust.allowed
	d.cancel = a.background(p, 8*time.Second, func(ctx context.Context) func(*App) {
		if ctx.Err() != nil || !allowed() {
			return nil
		}
		snapshot, err := scienceprefs.ReadProjectRepositories(root, repos)
		if ctx.Err() != nil {
			snapshot, err = scienceprefs.ProjectRepositories{}, scienceprefs.ErrProjectLock
		}
		return func(a *App) {
			if !a.currentPackageSources(p, d) {
				return
			}
			d.cancel = nil
			d.snapshot, d.problem = snapshot, err
			if err != nil {
				// The reader returns only fixed errors, never a raw URL or path.
				a.operationFailed("science_package_sources", err)
			}
		}
	})
}
