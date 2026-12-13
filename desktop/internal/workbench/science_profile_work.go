package workbench

import (
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/desktop/internal/sciencework"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// The notebook preset closes analysis panes and leaves every other open tool
// where the script preset put it. Placements stay, so reopening a pane returns
// it to the same slot and is saved only in the notebook file.
func (a *App) defaultScienceWorkRecord(p *project, provider *integrations.Provider) scienceProfileRecord {
	record := a.defaultScienceProfile(provider)
	if p == nil || scienceProfileKey(provider) != "r" || sciencework.Normalize(p.scienceLayout.work) != sciencework.Notebook {
		return record
	}
	open := make([]string, 0, len(record.Layout.Open))
	for _, id := range record.Layout.Open {
		if !sciencework.ClosedInNotebook(id) {
			open = append(open, id)
		}
	}
	record.Layout.Open = open
	return record
}

func scienceWorkText(lang i18n.Language, work string) (label, hint string) {
	if work == sciencework.Notebook {
		return i18n.Shared(lang, "desktop.science.work.notebook"), i18n.Shared(lang, "desktop.science.work.notebookHint")
	}
	return i18n.Shared(lang, "desktop.science.work.script"), i18n.Shared(lang, "desktop.science.work.scriptHint")
}

func scienceFocusTitle(lang i18n.Language, tool string) string {
	switch tool {
	case sciencework.FocusConsole:
		return i18n.Shared(lang, "desktop.science.focus.console")
	case sciencework.FocusVariables:
		return i18n.Shared(lang, "desktop.science.focus.variables")
	case sciencework.FocusPlots:
		return i18n.Shared(lang, "desktop.science.focus.plots")
	default:
		return i18n.Shared(lang, "desktop.science.focus.source")
	}
}

func (a *App) scienceWorkChecked(id string) bool {
	p := a.project
	if !scienceProfileVisible(p) || p.scienceProfile() != &integrations.R {
		return false
	}
	return sciencework.WorkCommandChecked(id, p.scienceLayout.work)
}

// switchScienceWork saves the current R arrangement, then installs the other
// preset. Choosing the preset that is already active leaves its panes alone.
func (a *App) switchScienceWork(p *project, work string) {
	if !a.canSwitchScienceProfile(p) || p.scienceProfile() != &integrations.R {
		return
	}
	work = sciencework.Normalize(work)
	if p.scienceLayout.profile == &integrations.R && sciencework.Normalize(p.scienceLayout.work) == work {
		return
	}
	// Keep the arrangement being left, including a script layout that has not
	// been written as a profile yet. The notebook file must not replace it.
	if p.scienceLayout.profile != nil {
		if !a.saveCurrentScienceProfile(p) {
			return
		}
	} else if !a.saveScienceProfileRecord(p, &integrations.R) {
		a.scienceProfileSaveError()
		return
	}
	previous := p.scienceLayout.work
	p.scienceLayout.work = work
	record, ok := a.loadScienceProfileRecord(p, &integrations.R)
	if !ok {
		record = a.defaultScienceWorkRecord(p, &integrations.R)
	}
	if !a.installScienceProfile(p, &integrations.R, record) {
		p.scienceLayout.work = previous
		return
	}
	if !a.rememberScienceProfile(p, &integrations.R) {
		a.scienceProfileSaveError()
	}
	a.performed("science.work."+work, surfaceToolbar)
}

// scienceFocusTarget moves the keyboard. It does not change the editor caret,
// the document text, or the console draft.
func (a *App) scienceFocusTarget(p *project, tool string, surface actionSurface) bool {
	if p == nil || a.project != p || !scienceProfileVisible(p) {
		return false
	}
	switch tool {
	case sciencework.FocusSource:
		d := a.selectedEditorDocument()
		if d == nil || d.view == nil {
			return false
		}
		p.science.panels.focusConsole = false
		a.focusDocument(d.id)
	case sciencework.FocusConsole, sciencework.FocusVariables, sciencework.FocusPlots:
		id, ok := scienceFocusPane(p, tool)
		if !ok {
			return false
		}
		a.focus = focusTarget{}
		if tool != sciencework.FocusConsole {
			p.science.panels.focusConsole = false
		}
		a.selectScienceTool(p, id)
	default:
		return false
	}
	a.performed("science.focus."+tool, surface)
	return true
}

func scienceFocusPane(p *project, tool string) (string, bool) {
	var id string
	switch tool {
	case sciencework.FocusConsole:
		id = itemScience
	case sciencework.FocusVariables:
		id = itemScienceVariables
	case sciencework.FocusPlots:
		id = itemSciencePlots
	default:
		return "", false
	}
	if !scienceProfileSupports(p.scienceProfile(), id) {
		return "", false
	}
	return id, true
}

func (a *App) scienceFocusBlocked(p *project) bool {
	if a.overlay.trappedFocus || a.closingProject || p == nil {
		return true
	}
	if d := a.selectedEditorDocument(); d != nil && d.view != nil && d.id == a.editorFocus && d.view.IsComposing() {
		return true
	}
	if editor := p.science.panels.editor; editor != nil && editor.CompositionActive() {
		return true
	}
	return false
}

// scienceWorkPresetRow draws the script and notebook choice. The returned
// preset is empty until the user picks the one that is not already active.
func (a *App) scienceWorkPresetRow(c ui.C, p *project) string {
	lang := a.language()
	current := sciencework.Normalize(p.scienceLayout.work)
	var picked string
	choices := []struct {
		work string
		icon gfx.Icon
	}{
		{sciencework.Script, icons.FileCode},
		{sciencework.Notebook, icons.BookOpen},
	}
	ui.Row(c.Part("work")).FillWidth().Height(28).Items(ui.Center).Gap(4).Children(func() {
		for i, choice := range choices {
			label, hint := scienceWorkText(lang, choice.work)
			on := choice.work == current
			k := c.Part(choice.work)
			segment := ui.Row(k).Height(26).Grow(1).Basis(0).MinWidth(0).Radius(5).Center().Gap(4).
				HitWith(ui.ID(k), label, gfx.HitOptions{
					Role: gfx.RoleRadio, Checked: on, PosInSet: int32(i + 1), SetSize: int32(len(choices)),
					Cursor: gfx.PointerCursorHand,
				}).Tooltip(hint).TooltipOn(ui.TooltipBottom)
			ink := a.colors.Subtle
			if on {
				segment = segment.Background(a.theme.Primary)
				ink = a.theme.PrimaryForeground
			} else {
				segment = a.chromeHover(segment)
			}
			segment.Children(func() {
				ui.Icon(k, choice.icon).Size(14, 14).Color(ink)
				ui.Text(k, label).Bold().FontSize(a.theme.Metrics.FontSizeS).Color(ink).Ellipsis()
			})
			if !on && segment.Clicked() {
				picked = choice.work
			}
		}
	})
	return picked
}
