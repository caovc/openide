package workbench

import (
	"github.com/caovc/openide/desktop/internal/scienceprefs"
	"github.com/caovc/openide/integrations"
)

// Keep a per-field change until the writer has taken the settings file lock.
// Nil means leave that field alone, even when a different window just saved it.
type scienceEdits struct {
	cranMirror, rRepositories                  *string
	rscript, airExecutable, sasExecutable      *string
	disableRAutoStart                          *bool
	disableRConsoleSuggestions, keepSASConsole *bool
}

func (e *scienceEdits) record(old, next scienceprefs.Preferences) {
	if old.Rscript != next.Rscript {
		e.rscript = &next.Rscript
	}
	if old.AirExecutable != next.AirExecutable {
		e.airExecutable = &next.AirExecutable
	}
	if old.CRANMirror != next.CRANMirror {
		e.cranMirror = &next.CRANMirror
	}
	if old.RRepositories != next.RRepositories {
		e.rRepositories = &next.RRepositories
	}
	if old.SASExecutable != next.SASExecutable {
		e.sasExecutable = &next.SASExecutable
	}
	if old.DisableRAutoStart != next.DisableRAutoStart {
		e.disableRAutoStart = &next.DisableRAutoStart
	}
	if old.DisableRConsoleSuggestions != next.DisableRConsoleSuggestions {
		e.disableRConsoleSuggestions = &next.DisableRConsoleSuggestions
	}
	if old.KeepSASConsole != next.KeepSASConsole {
		e.keepSASConsole = &next.KeepSASConsole
	}
}

// Each edit owns a fresh pointer, including when the user changes a field
// back to its previous value. Retire only edits this batch actually wrote.
func (e *scienceEdits) acknowledge(saved scienceEdits) {
	if e.rscript == saved.rscript {
		e.rscript = nil
	}
	if e.airExecutable == saved.airExecutable {
		e.airExecutable = nil
	}
	if e.cranMirror == saved.cranMirror {
		e.cranMirror = nil
	}
	if e.rRepositories == saved.rRepositories {
		e.rRepositories = nil
	}
	if e.sasExecutable == saved.sasExecutable {
		e.sasExecutable = nil
	}
	if e.disableRAutoStart == saved.disableRAutoStart {
		e.disableRAutoStart = nil
	}
	if e.disableRConsoleSuggestions == saved.disableRConsoleSuggestions {
		e.disableRConsoleSuggestions = nil
	}
	if e.keepSASConsole == saved.keepSASConsole {
		e.keepSASConsole = nil
	}
}

func (e scienceEdits) apply(p *scienceprefs.Preferences) {
	if e.rscript != nil {
		p.Rscript = *e.rscript
	}
	if e.airExecutable != nil {
		p.AirExecutable = *e.airExecutable
	}
	if e.cranMirror != nil {
		p.CRANMirror = *e.cranMirror
	}
	if e.rRepositories != nil {
		p.RRepositories = *e.rRepositories
	}
	if e.sasExecutable != nil {
		p.SASExecutable = *e.sasExecutable
	}
	if e.disableRAutoStart != nil {
		p.DisableRAutoStart = *e.disableRAutoStart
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
	before := a.settings.Science
	if before == next {
		return
	}
	a.settings.Science = next
	if a.project != nil && before.AirExecutable != next.AirExecutable {
		a.project.cancelAirFormats()
	}
	if before.CRANMirror != next.CRANMirror || before.RRepositories != next.RRepositories {
		// A second settings window can replace the sources while the
		// install dialog still owns an in-flight index request.
		a.refreshSciencePackageIndex(a.project, false)
	}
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
