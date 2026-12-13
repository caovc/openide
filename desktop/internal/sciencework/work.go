// Package sciencework chooses the R script and notebook layouts and the
// keyboard targets that move between the editor and analysis panes.
// It does not start a session or read a project file.
package sciencework

// Script keeps the historical R layout file. Notebook is stored separately
// so closing analysis panes does not replace the script arrangement.
const (
	Script   = "script"
	Notebook = "notebook"

	FocusSource    = "source"
	FocusConsole   = "console"
	FocusVariables = "variables"
	FocusPlots     = "plots"

	CommandScript         = "science.work.script"
	CommandNotebook       = "science.work.notebook"
	CommandFocusSource    = "science.focus.source"
	CommandFocusConsole   = "science.focus.console"
	CommandFocusVariables = "science.focus.variables"
	CommandFocusPlots     = "science.focus.plots"
)

// ConsoleActionsMinWidth is the header width, in logical points, that can
// show the console status and its session buttons together. A narrower
// header keeps those buttons in the overflow menu.
const ConsoleActionsMinWidth float32 = 320

// Normalize maps an empty or unknown preset to Script. Only Notebook is distinct.
func Normalize(work string) string {
	if work == Notebook {
		return Notebook
	}
	return Script
}

// StorageKey is the settings stem for a language profile and work preset.
// The script preset keeps the historical "r" file. Any other language
// ignores the work preset.
func StorageKey(language, work string) string {
	if language == "r" && Normalize(work) == Notebook {
		return "r-notebook"
	}
	return language
}

// PreferenceWork omits the script preset so an older project file stays valid.
func PreferenceWork(work string) string {
	if Normalize(work) == Notebook {
		return Notebook
	}
	return ""
}

// ParsePreferenceWork accepts the omitted script preset and a notebook choice.
// The bool is false when the file names something else.
func ParsePreferenceWork(work string) (string, bool) {
	switch work {
	case "", Script:
		return Script, true
	case Notebook:
		return Notebook, true
	default:
		return Script, false
	}
}

// ClosedInNotebook reports analysis panes the default notebook preset closes
// so the editor keeps the workspace. These are the persisted catalog ids.
// Project, terminal and other workspace tools stay as they were.
func ClosedInNotebook(id string) bool {
	switch id {
	case "dataScience", "scienceLog", "scienceHistory", "scienceVariables",
		"sciencePackages", "sciencePlots", "scienceViewer", "scienceHelp":
		return true
	default:
		return false
	}
}

// FocusTool maps a Control chord to an analysis target. The text is the
// shortcut character, and controlOnly is true when Control is the only modifier.
func FocusTool(controlOnly bool, text string) (string, bool) {
	if !controlOnly {
		return "", false
	}
	switch text {
	case "1":
		return FocusSource, true
	case "2":
		return FocusConsole, true
	case "3":
		return FocusVariables, true
	case "4":
		return FocusPlots, true
	default:
		return "", false
	}
}

// FocusCommandDigit is the Control chord shown beside a focus command.
func FocusCommandDigit(id string) (string, bool) {
	switch id {
	case CommandFocusSource:
		return "1", true
	case CommandFocusConsole:
		return "2", true
	case CommandFocusVariables:
		return "3", true
	case CommandFocusPlots:
		return "4", true
	default:
		return "", false
	}
}

// WorkCommandChecked reports whether a script or notebook command is the active preset.
func WorkCommandChecked(id, work string) bool {
	switch id {
	case CommandScript:
		return Normalize(work) == Script
	case CommandNotebook:
		return Normalize(work) == Notebook
	default:
		return false
	}
}

// ConsoleActionsInline reports whether session buttons fit on the console header.
func ConsoleActionsInline(width float32) bool {
	return width >= ConsoleActionsMinWidth
}
