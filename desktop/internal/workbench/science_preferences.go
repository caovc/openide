package workbench

import (
	"github.com/caovc/openide/desktop/internal/scienceprefs"
	"github.com/caovc/openide/integrations"
)

// Keep a per-field change until the writer has taken the settings file lock.
// Nil means leave that field alone, even when a different window just saved it.
type scienceEdits struct {
	rscript, sasExecutable                     *string
	disableRConsoleSuggestions, keepSASConsole *bool
}

func (e *scienceEdits) record(old, next scienceprefs.Preferences) {
	if old.Rscript != next.Rscript {
		e.rscript = &next.Rscript
	}
	if old.SASExecutable != next.SASExecutable {
		e.sasExecutable = &next.SASExecutable
	}
	if old.DisableRConsoleSuggestions != next.DisableRConsoleSuggestions {
		e.disableRConsoleSuggestions = &next.DisableRConsoleSuggestions
	}
	if old.KeepSASConsole != next.KeepSASConsole {
		e.keepSASConsole = &next.KeepSASConsole
	}
}

func (e scienceEdits) apply(p *scienceprefs.Preferences) {
	if e.rscript != nil {
		p.Rscript = *e.rscript
	}
	if e.sasExecutable != nil {
		p.SASExecutable = *e.sasExecutable
	}
	if e.disableRConsoleSuggestions != nil {
		p.DisableRConsoleSuggestions = *e.disableRConsoleSuggestions
	}
	if e.keepSASConsole != nil {
		p.KeepSASConsole = *e.keepSASConsole
	}
}

func (a *App) setSciencePreferences(old, next scienceprefs.Preferences) {
	if next == old {
		return
	}
	state := a.settingsSaveState()
	state.Lock()
	state.pendingScience.record(old, next)
	merged := a.settings.Science
	if state.science != nil {
		merged = *state.science
	}
	state.pendingScience.apply(&merged)
	state.science = &merged
	state.Unlock()
	a.applySciencePreferences(merged)
	a.saveSettings()
	state.invalidate()
}

func (a *App) applySciencePreferences(next scienceprefs.Preferences) {
	if a.settings.Science == next {
		return
	}
	a.settings.Science = next
	if p := a.project; p != nil && next.DisableRConsoleSuggestions {
		p.science.panels.suggestions.close()
	}
	if a.settingsWindow != nil {
		a.settingsWindow.ScienceChanged(next)
	}
}

// Launchers are snapshotted on startup. Saving never restarts a running session.
func (a *App) scienceLauncher(provider *integrations.Provider) string {
	switch provider {
	case &integrations.R:
		return a.settings.Science.Rscript
	case &integrations.SAS:
		return a.settings.Science.SASExecutable
	default:
		return ""
	}
}

func (a *App) openRSettings(surface actionSurface) {
	a.openSettingsPage(surface, settingsR)
}

func (a *App) openSASSettings(surface actionSurface) {
	a.openSettingsPage(surface, settingsSAS)
}
