package workbench

import (
	"slices"
	"strconv"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/ui"
)

// Clearing must never start R, switch the interpreter, or prompt for trust.
func (a *App) canClearScienceObjects(p *project) bool {
	if !a.canSwitchScienceProfile(p) || !p.trust.allowed() || p.ctx == nil || p.ctx.Err() != nil {
		return false
	}
	s := &p.science
	if s.active() != &integrations.R || p.scienceProfile() != &integrations.R ||
		s.panels.objects.environment != "" || len(s.objects) == 0 || s.client == nil || s.debugging != nil || s.debugRerun != nil {
		return false
	}
	ctx := s.client.ArtifactContext()
	return ctx != nil && ctx.Err() == nil
}

func (a *App) scienceObjectClearButton(c ui.C, p *project) {
	label := i18n.Shared(a.language(), "desktop.science.objects.clearGlobal")
	if _, clicked := a.toolIconButton(c.Part("clear-global"), label, icons.Eraser, false, !a.canClearScienceObjects(p)); clicked {
		a.performed("science.objects.clear", surfaceButton)
		c.After(func() { a.confirmScienceObjectClear(p) })
	}
}

func (a *App) confirmScienceObjectClear(p *project) {
	a.confirmScienceGlobalChange(p, "clearObjects", nil, false)
}

func (a *App) confirmScienceObjectRemoval(p *project, targets []string, filtered bool) {
	if !a.canClearScienceObjects(p) || !removalTargetsPresent(p.science.objects, targets) {
		return
	}
	a.confirmScienceGlobalChange(p, "removeObjects", slices.Clone(targets), filtered)
}

func (a *App) confirmScienceGlobalChange(p *project, op string, targets []string, filtered bool) {
	if !a.canClearScienceObjects(p) || len(a.prompts.queue) > 0 {
		return
	}
	s, lang := &p.science, a.language()
	// The expected catalog always includes every top-level user binding.
	// Removal sends an additional, separately validated list of targets.
	client, first, generation := s.client, &s.objects[0], s.rGeneration
	snapshot := slices.Clone(s.objects)
	title := i18n.Shared(lang, "desktop.science.objects.clearTitle")
	message := i18n.SharedFormat(lang, "desktop.science.objects.clearNotice", map[string]string{"count": strconv.Itoa(len(snapshot))})
	confirm := i18n.Shared(lang, "desktop.science.objects.clearConfirm")
	if op == "removeObjects" {
		title = i18n.Shared(lang, "desktop.science.objects.removeTitle")
		message = scienceObjectRemovalText(lang, targets)
		confirm = i18n.Shared(lang, "desktop.science.objects.removeConfirm")
	}
	a.prompts.queue = append(a.prompts.queue, &pluginPrompt{
		title: title, text: message,
		// The shared dialog focuses its last button. Return must be safe.
		actions: []string{confirm, i18n.Shared(lang, "ui.cancel")},
		onAnswer: func(choice *int) {
			if choice == nil || *choice != 0 || p != a.project {
				return
			}
			// Refreshing the catalog creates a new slice, even if a name
			// was reused. Also catch in-place edits to the original objects.
			if !a.canClearScienceObjects(p) || s.client != client || generation != s.rGeneration || &s.objects[0] != first || !slices.Equal(s.objects, snapshot) ||
				filtered && !slices.Equal(targets, s.panels.objects.matchingGlobalNames()) {
				a.operationRejected("science_objects_clear", "stale_snapshot")
				a.notify(i18n.Shared(a.language(), "desktop.science.objects.clearChanged"))
				return
			}
			names := make([]string, len(snapshot))
			for i, item := range snapshot {
				names[i] = item.Name
			}
			a.sendScience(p, datasession.Request{Op: op, ExpectedObjects: names, Names: targets})
		},
	})
}
