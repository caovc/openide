package workbench

import (
	"slices"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
)

// Package browsing and showing system bindings are strictly local to the
// Variables view. Console completion, ACP and clearing use s.objects only.
type scienceEnvironment struct {
	environment                                        string
	environments                                       []string
	packageObjects, builtins, combined, combinedSource []datasession.Object
}

func (v *scienceObjectCatalog) items(s *scienceState) []datasession.Object {
	if v.environment != "" {
		return v.packageObjects
	}
	if len(v.builtins) == 0 {
		return s.objects
	}
	if v.combined == nil || len(v.combinedSource) != len(s.objects) ||
		len(s.objects) > 0 && &v.combinedSource[0] != &s.objects[0] {
		v.combinedSource = s.objects
		v.combined = slices.Concat(s.objects, v.builtins)
	}
	return v.combined
}

func (v *scienceObjectCatalog) invalidateRows() {
	v.snapshot, v.rows, v.indices, v.classes = nil, nil, nil, nil
	v.pending, v.selected = 0, 0
	v.savedFirst, v.savedSelection, v.dirty = 0, 0, true
	v.resetObjectFind()
	// Never recycle row keys. An old page reply cannot populate a new tree.
}

func (v *scienceObjectCatalog) switchEnvironment(name string, items []datasession.Object) {
	if v.environment != name {
		v.query.SetText("")
		v.resetEnvironmentFilter()
	}
	v.environment, v.packageObjects = name, items
	v.invalidateRows()
}

func (v *scienceObjectCatalog) resetEnvironment() {
	v.switchEnvironment("", nil)
	v.scienceEnvironment = scienceEnvironment{}
}

func (v *scienceObjectCatalog) acceptEnvironment(req datasession.Request, r datasession.Response) {
	if !r.OK || req.Environment == "" || r.Environment != req.Environment || !slices.Contains(v.environments, r.Environment) {
		// A failed automatic refresh cannot leave a detached package visible.
		if req.Op == "environment" && req.Silent && v.environment == req.Environment {
			v.switchEnvironment("", nil)
		}
		return
	}
	if req.Op == "environment" && r.EnvironmentObjects != nil {
		if req.Silent && v.environment != req.Environment {
			return
		}
		v.switchEnvironment(r.Environment, r.EnvironmentObjects)
		return
	}
	item := r.ResolvedObject
	if req.Op != "resolveObject" || v.environment != req.Environment || item == nil ||
		!item.Builtin || item.Binding != "" || req.Name != item.Name || len(req.ObjectPath) != 0 || len(req.ObjectMembers) != 0 {
		return
	}
	for _, row := range v.rows {
		if row.key == req.ObjectKey && row.root == req.Name && row.environment == req.Environment && row.packagePromise() {
			*row.item = *item
			v.dirty = true
			return
		}
	}
}

func (a *App) selectScienceEnvironment(p *project, name string) {
	if !a.canSwitchScienceProfile(p) || p.scienceProfile() != &integrations.R || p.science.active() != &integrations.R {
		return
	}
	v := &p.science.panels.objects
	if name == "" {
		v.switchEnvironment("", nil)
		p.science.panels.tablesOnly = false
		return
	}
	if validSciencePackageEnvironment(name) && slices.Contains(v.environments, name) {
		a.sendScience(p, datasession.Request{Op: "environment", Environment: name})
	}
}

func (v *scienceObjectCatalog) hasBranches() bool {
	return slices.ContainsFunc(v.rows, func(row scienceObjectRow) bool { return row.count > 0 })
}

func (v *scienceObjectCatalog) currentRow(row scienceObjectRow) bool {
	return row.environment == v.environment && slices.ContainsFunc(v.rows, func(r scienceObjectRow) bool {
		return row.key == r.key && row.item == r.item
	})
}
