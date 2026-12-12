package workbench

import (
	"slices"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/ui"
)

// Only the binding itself can be forced, never a child, an active binding,
// a promise in the global environment or an alias with a different name.
func (row scienceObjectRow) packagePromise() bool {
	return row.key > 0 && row.item != nil && row.item.Binding == "lazy" &&
		len(row.path) == 0 && row.root == row.item.Name &&
		validScienceObjectRoot(row.root) && validSciencePackageEnvironment(row.environment)
}

func (a *App) canResolveScienceObject(p *project, client *datasession.Client, row scienceObjectRow) bool {
	return a.canSwitchScienceProfile(p) && p.trust.allowed() && p.ctx != nil && p.ctx.Err() == nil &&
		p.scienceProfile() == &integrations.R && p.science.active() == &integrations.R &&
		client != nil && p.science.client == client && client.ArtifactContext() != nil && client.ArtifactContext().Err() == nil &&
		p.science.panels.objects.environment == row.environment
}

func (a *App) scienceResolveObjectButton(c ui.C, p *project, row scienceObjectRow) {
	if p == nil || !row.packagePromise() {
		return
	}
	client := p.science.client
	label := i18n.Shared(a.language(), "desktop.science.objects.resolve")
	if _, clicked := a.toolIconButton(c.Part("resolve"), label, icons.PackageOpen, false, !a.canResolveScienceObject(p, client, row)); clicked {
		c.After(func() { a.resolveScienceObject(p, client, row) })
	}
}

func (a *App) resolveScienceObject(p *project, client *datasession.Client, row scienceObjectRow) {
	if !row.packagePromise() || !a.canResolveScienceObject(p, client, row) {
		return
	}
	v := &p.science.panels.objects
	// Only the click inspects the visible rows. Replacing a snapshot with a
	// same-named binding or switching search results invalidates the action.
	if !slices.Contains(v.environments, row.environment) || !slices.ContainsFunc(v.indices, func(i int) bool {
		if i < 0 || i >= len(v.rows) {
			return false
		}
		current := v.rows[i]
		return current.key == row.key && current.item == row.item && current.environment == row.environment &&
			current.root == row.root && len(current.path) == 0
	}) {
		return
	}
	v.selected = row.key
	a.performed("science.objects.resolve", surfaceButton)
	a.sendScience(p, row.request("resolveObject"))
}
