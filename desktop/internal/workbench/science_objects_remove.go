package workbench

import (
	"slices"
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

func (r scienceObjectRow) removableRoot() bool {
	return r.environment == "" && r.item != nil && !r.item.Builtin && len(r.path) == 0 && len(r.members) == 0 &&
		!r.found && r.root == r.item.Name && validScienceObjectRoot(r.root)
}

// Matching a child makes its parent visible, but it must not make that
// parent a removal target. Search pages within one branch have no targets.
func (v *scienceObjectCatalog) matchingGlobalNames() []string {
	if v.environment != "" || v.recursive || v.findKey != 0 || !v.filtering() || v.dirty {
		return nil
	}
	var names []string
	for _, i := range v.indices {
		r := v.rows[i]
		if r.removableRoot() && v.appliedFilter.matches(r.item, v.applied) {
			names = append(names, r.root)
		}
	}
	return names
}

func (a *App) scienceRemoveMatchesMenu(c ui.C, p *project, menu *ui.MenuItems) {
	s := &p.science
	v := &s.panels.objects
	names := v.matchingGlobalNames()
	if len(names) == 0 || len(names) >= len(s.objects) {
		return
	}
	label := i18n.SharedFormat(a.language(), "desktop.science.objects.removeMatches", map[string]string{"count": strconv.Itoa(len(names))})
	if menu.Item(label).Icon(icons.Trash2).Disabled(!a.canClearScienceObjects(p)).Clicked() {
		first, generation := &s.objects[0], s.rGeneration
		c.After(func() {
			if generation == s.rGeneration && len(s.objects) > 0 && first == &s.objects[0] && slices.Equal(names, v.matchingGlobalNames()) {
				a.performed("science.objects.removeMatched", surfaceMenu)
				a.confirmScienceObjectRemoval(p, names, true)
			}
		})
	}
}

func scienceObjectRemovalText(lang i18n.Language, targets []string) string {
	var quoted []string
	for i, name := range targets {
		if i == 6 {
			quoted = append(quoted, i18n.SharedFormat(lang, "desktop.science.objects.removeMore", map[string]string{"count": strconv.Itoa(len(targets) - i)}))
			break
		}
		quoted = append(quoted, strconv.Quote(name))
	}
	return i18n.SharedFormat(lang, "desktop.science.objects.removeNotice", map[string]string{
		"count": strconv.Itoa(len(targets)), "names": strings.Join(quoted, ", "),
	})
}

// Only tables backed by one of the removed global bindings are stale.
// In particular, a pinned View() is still usable even with the same title.
func (v *scienceTables) markRemovedObjects(names []string) {
	if len(names) == 0 {
		return
	}
	mark := func(tab *scienceTableTab) {
		if tab != nil && tab.page != nil && tab.page.PreviewID == "" && tab.request.Environment == "" && slices.Contains(names, tab.page.Name) {
			tab.markStale()
		}
	}
	for _, tab := range v.open {
		mark(tab)
	}
	if tab := v.recent; tab != nil && v.open[tab.member] != tab {
		mark(tab)
	}
}

func removalTargetsPresent(objects []datasession.Object, targets []string) bool {
	if len(targets) == 0 || len(targets) > len(objects) {
		return false
	}
	available := make(map[string]bool, len(objects))
	for _, item := range objects {
		if !item.Builtin && validScienceObjectRoot(item.Name) {
			available[item.Name] = true
		}
	}
	for _, name := range targets {
		if !available[name] {
			return false
		}
		delete(available, name)
	}
	return true
}
