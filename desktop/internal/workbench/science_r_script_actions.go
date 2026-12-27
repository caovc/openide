package workbench

import (
	"strings"

	"github.com/caovc/openide/desktop/internal/editorview"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/shortcuts"
	"github.com/caovc/openide/integrations/rcode"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"
)

// On macOS Core binds Option-Command-R to Continue. Keep the debugger's
// default during startup and throughout a live session, even between stops.
// Only that built-in binding can be shared with a focused R document.
// Explicit user or plugin assignments still win, including a second owner.
// Once debugging ends, a held Continue can arrive as Run All repeats.
// The script, report and notebook routes accept a fresh press only.
var scienceRunAllChord = keymap.Chord{Modifiers: keymap.Primary | gfx.ModifierAlt, Char: 'r'}

func (a *App) scienceDocumentKey(id string, key keymap.Chord) keymap.Chord {
	keys := a.settings.Keymap
	if keys.Changed(id) {
		return keymap.Chord{}
	}
	except := ""
	if p := a.project; p != nil && key == scienceRunAllChord && !keys.Changed(shortcuts.Continue) &&
		!p.debug.preparing && p.debug.activeSession() == nil {
		except = shortcuts.Continue
	}
	if _, bound := keys.Owner(key, except); bound {
		return keymap.Chord{}
	}
	return key
}

func (a *App) scienceNotebookRunAllKey() keymap.Chord {
	return a.scienceDocumentKey("science.notebook.all", scienceRunAllChord)
}

// These local defaults only apply to a focused, editable R script. Resolve
// them through the same check for the toolbar, menus and actual key presses.
var scienceRScriptDefaults = [...]struct {
	id  string
	key keymap.Chord
}{
	{"science.runCell", keymap.Chord{Modifiers: keymap.Primary | gfx.ModifierShift, Key: gfx.KeyEnter}},
	{"science.runFile", scienceRunAllChord},
	{"science.runCellsAbove", keymap.Chord{Modifiers: keymap.Primary | gfx.ModifierShift | gfx.ModifierAlt, Char: 'p'}},
	{"science.insertCell", keymap.Chord{Modifiers: keymap.Primary | gfx.ModifierShift, Char: 'i'}},
	{"science.insertSection", keymap.Chord{Modifiers: keymap.Primary | gfx.ModifierShift, Char: 'r'}},
	{"science.previousCell", keymap.Chord{Modifiers: keymap.Primary, Key: gfx.KeyPageUp}},
	{"science.nextCell", keymap.Chord{Modifiers: keymap.Primary, Key: gfx.KeyPageDown}},
	{"science.runPreviousCell", keymap.Chord{Modifiers: keymap.Primary | gfx.ModifierAlt, Char: 'p'}},
	{"science.runFollowingCell", keymap.Chord{Modifiers: keymap.Primary | gfx.ModifierAlt, Char: 'n'}},
	{"science.runCellsBelow", keymap.Chord{Modifiers: keymap.Primary | gfx.ModifierAlt | gfx.ModifierShift, Char: 'n'}},
}

// Navigation may target an empty cell and never runs code. Execution
// keeps the current caret and uses the normal session and trust checks.
type scienceRCellAction struct {
	id, title string
	mode      scienceRunMode
	at        int
	move      bool
}

func (v *scienceRPreview) cellActions(lang i18n.Language) [5]scienceRCellAction {
	return [5]scienceRCellAction{
		{id: "science.previousCell", title: i18n.Shared(lang, "desktop.science.rScriptNavigation.previous"), move: true, at: v.targets.PreviousStart},
		{id: "science.nextCell", title: i18n.Shared(lang, "desktop.science.rScriptNavigation.next"), move: true, at: v.targets.Cell.Next},
		{id: "science.runPreviousCell", title: i18n.Shared(lang, "desktop.science.rScriptNavigation.runPrevious"), mode: scienceRunPreviousCell},
		{id: "science.runFollowingCell", title: i18n.Shared(lang, "desktop.science.rScriptNavigation.runNext"), mode: scienceRunFollowingCell},
		{id: "science.runCellsBelow", title: i18n.Shared(lang, "desktop.science.rScriptNavigation.runBelow"), mode: scienceRunBelow},
	}
}

func (action scienceRCellAction) enabled(v *scienceRPreview, canRun bool) bool {
	if action.move {
		return action.at >= 0
	}
	return canRun && v.available(action.mode)
}

func (action scienceRCellAction) apply(a *App, p *project, d *document) {
	if !action.move {
		a.runSciencePart(p, d, action.mode)
		return
	}
	if action.at >= 0 && d.view.SetSelection(action.at, action.at) {
		a.focusDocument(d.id)
		a.pluginSemanticsCaretSync()
		a.syncSymbolHighlights(p, d)
	}
}

func scienceRScriptDocument(p *project, d *document) bool {
	return scienceRSectionDocument(p, d) && !d.view.ReadOnly()
}

func (a *App) scienceRScriptKey(id string) keymap.Chord {
	// scienceKey handles these focused document commands directly.
	// Resolve ownership the same way for idle, paused and rerunning R.
	switch id {
	case "science.run":
		return a.scienceDocumentKey(id, keymap.Chord{Modifiers: keymap.Primary, Key: gfx.KeyEnter})
	case "science.runCellAndAdvance":
		return a.scienceDocumentKey(id, keymap.Chord{Modifiers: gfx.ModifierShift, Key: gfx.KeyEnter})
	}
	for _, action := range scienceRScriptDefaults {
		if action.id == id {
			return a.scienceDocumentKey(id, action.key)
		}
	}
	return keymap.Chord{}
}

func (a *App) scienceRScriptHint(id, title string) string {
	if key := a.scienceRScriptKey(id); key.Valid() {
		return i18n.SharedFormat(a.language(), "desktop.science.rExecution.actionKeys", map[string]string{"action": title, "keys": shortcuts.Keycaps(key)})
	}
	return title
}

func (a *App) scienceRScriptShortcut(p *project, event gfx.KeyEvent) bool {
	if event.Modifiers&keymap.Primary == 0 || a.closingProject {
		return false
	}
	pressed, ok := keymap.FromEvent(event)
	if !ok {
		return false
	}
	var id string
	for _, action := range scienceRScriptDefaults {
		if pressed == action.key {
			id = action.id
			break
		}
	}
	if id == "" {
		return false
	}
	d := a.selectedEditorDocument()
	if !scienceRScriptDocument(p, d) || !d.view.Owns(event.Target) || d.view.IsComposing() || pressed != a.scienceRScriptKey(id) {
		return false
	}
	if id != "science.runFile" && id != "science.insertCell" && id != "science.insertSection" && !a.scienceRPreview(p, d, true).targets.Cells {
		return false
	}
	if id == "science.runFile" && event.Repeat {
		return true
	}
	a.performed(id, surfaceShortcut)
	switch id {
	case "science.runCell":
		a.runSciencePart(p, d, scienceRunCell)
	case "science.runCellsAbove":
		a.runSciencePart(p, d, scienceRunAbove)
	case "science.runFile":
		a.runSciencePart(p, d, scienceRunFile)
	case "science.insertCell", "science.insertSection":
		a.insertScienceRSeparator(p, d, id == "science.insertSection")
	default:
		for _, action := range d.rRun.cellActions(a.language()) {
			if action.id == id {
				action.apply(a, p, d)
				break
			}
		}
	}
	return true
}

// If the caret is inside a raw string, function or continuation, insert
// the heading before its containing statement. A comment-looking line in
// the middle of a string would change data and never appear in the outline.
func scienceRSectionOffset(prefix string) int {
	start, offset := 0, 0
	var scan rcode.Scanner
	for len(prefix) > 0 {
		line, rest, _ := strings.Cut(prefix, "\n")
		offset += len(prefix) - len(rest)
		prefix = rest
		scan.Scan(line)
		if scan.TopLevel() && !scan.Incomplete() {
			start, scan = offset, rcode.Scanner{}
		}
	}
	return start
}

// Insert without replacing selected code. The analyzer already knows the
// next real delimiter, including sections, excluding markers inside strings.
func (a *App) insertScienceRSeparator(p *project, d *document, section bool) {
	if a.project != p || !scienceRScriptDocument(p, d) || a.selectedEditorDocument() != d ||
		a.closingProject || d.view.IsComposing() {
		return
	}
	source := d.view.TextSnapshot()
	eol := "\n"
	if d.view.LineEnding() == "crlf" {
		eol = "\r\n"
	}
	at := source.Len()
	var text string
	var start, end int
	if section {
		_, caret := d.view.SelectionOffsets()
		prefix, _ := source.Substring(0, source.LineStart(source.LineOf(caret)))
		at = scienceRSectionOffset(prefix)
		name := i18n.Shared(a.language(), "desktop.science.rScript.name")
		text = "# " + name + " ----" + eol
		start, end = at+2, at+2+len(name)
	} else {
		targets := a.scienceRPreview(p, d, true).targets
		if targets.Cells && targets.Cell.Next >= 0 {
			at = targets.Cell.Next
		} else if (targets.File.Incomplete || source.Len() > scienceCodeLimit) && scienceRSectionOffset(source.String()) != at {
			// At EOF a marker can end up inside a still-open raw string
			// or block. Only rescan when the preview could not certify it.
			a.notify(i18n.Shared(a.language(), "desktop.science.rScript.finishExpression"))
			return
		}
		if at > 0 && source.ByteAt(at-1) != '\n' {
			text = eol
		}
		text += "# %%" + eol
		start = at + len(text)
		end = start
		if at < source.Len() {
			text += eol
		}
	}
	edit := editorview.TextEdit{Range: editorview.Range{Start: at, End: at}, Text: text}
	if err := d.view.ApplyEdits([]editorview.TextEdit{edit}); err != nil {
		a.operationFailed("insert_r_separator", err)
		return
	}
	d.view.SetSelection(start, end)
}
