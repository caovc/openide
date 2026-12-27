package workbench

import (
	"slices"
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/caovc/openide/integrations/rcode"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/base"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/textview"
)

// Each project keeps the selection, scroll position and draft of each pane
// while another tool window or the editor has focus.
type sciencePanels struct {
	console, log, help scienceTranscript
	logFilter, topic   string
	docs               scienceHelpBrowser

	prompt       ui.Field
	promptColors *scienceConsoleHighlight
	fieldID      gfx.ID
	editor       *text.Editor
	input        app.TextInput
	focusConsole bool
	suggestions  scienceConsoleSuggestions
	search       scienceConsoleSearch
	draftCaret   int
	history      []string
	historyPane  scienceHistoryPane
	depth        int
	draft        string
	markedRecall string

	objects                     scienceObjectCatalog
	packages                    scienceCatalog[datasession.Package]
	installer                   sciencePackageInstaller
	updates                     sciencePackageUpdates
	tablesOnly, environmentMenu bool
	pending                     datasession.Request
	confirming                  bool
}

func (a *App) drawSciencePanels(c ui.C, p *project, pane string) {
	s := &p.science
	panel := ui.Column(c.Key(pane)).Fill().Background(a.colors.Editor)
	panel.Children(func() {
		switch pane {
		case itemScience:
			a.scienceOutput(c, p, &s.panels.console, s.displayConsole(), "", a.toolTitle(catalog[catalogIndex[itemScience]]), i18n.Shared(a.language(), "desktop.science.panels.emptyConsole"))
			if s.active() == &integrations.R {
				ui.Divider(c)
				a.scienceBackgroundJobs(c, p)
				a.scienceSetupStrip(c, p)
			}
			ui.Divider(c)
			// Measure the prompt against its own dock. On an ordinary
			// column AtLeast cannot distinguish a wide console from a side pane.
			ui.Container(c.Part("console-prompt")).FillWidth().MinWidth(0).Shrink(0).Children(func() {
				a.sciencePrompt(c, p)
			})
		case itemScienceVariables:
			a.scienceObjects(c, p)
		case itemSciencePackages:
			a.sciencePackages(c, p)
		case itemScienceHelp:
			a.scienceHelp(c, p)
		}
	})
	if pane == itemScience && s.active() == &integrations.R && a.elementShortcut(panel, "editor.find") {
		target := c.Canvas().Focused()
		c.After(func() { a.openScienceFind(p, target, surfaceShortcut) })
	}
}

// Editor and notebook runs share console history. They must not consume
// either the line being recalled or the draft hidden behind it.
func (v *sciencePanels) remember(code string) {
	v.console.failure = nil
	v.suggestions.close()
	v.search.open = false
	v.appendHistory(code)
}

// Importing text is not an execution. Keep the console's error recovery,
// current line, selection and any hidden draft.
func (v *sciencePanels) appendHistory(code string) {
	if len(code) > rcode.MaxHistoryCommand || strings.TrimSpace(code) == "" {
		return
	}
	if n := len(v.history); n != 0 && v.history[n-1] == code {
		return
	}
	if len(v.history) == rcode.MaxHistoryEntries {
		v.history = slices.Delete(v.history, 0, 1)
	}
	v.history = append(v.history, strings.Clone(code))
	if v.depth > 0 {
		// Depth counts from the newest entry. If the recalled command
		// rolled off the front, Down should reach the oldest one left.
		v.depth = min(v.depth+1, len(v.history)+1)
	}
}

// A history step never runs a command. Returning past the most recent entry
// restores the draft the user was editing when they first pressed Up.
func (v *sciencePanels) recall(depth int) {
	if depth == v.depth || depth < 0 || depth > len(v.history) {
		return
	}
	if v.depth == 0 {
		v.draft = v.prompt.Text()
		v.draftCaret = v.prompt.GetEditor().Caret()
	}
	editor := v.prompt.GetEditor()
	v.depth = depth
	next := v.draft
	if depth != 0 {
		next = v.history[len(v.history)-depth]
	}
	editor.ReplaceRange(text.Range{End: editor.RuneCount()}, next)
	if depth == 0 {
		editor.MoveTo(v.draftCaret, false)
		v.draft = ""
	}
}

func (a *App) submitSciencePrompt(p *project) {
	v := &p.science.panels
	if editor := v.prompt.GetEditor(); editor != nil && editor.CompositionActive() {
		return
	}
	v.suggestions.close()
	code := v.prompt.Text()
	provider := p.science.active()
	if p != a.project || p.standalone || p.remote != nil || p.scienceProfile() != provider {
		return
	}
	if provider == &integrations.R && p.science.debugging != nil {
		if strings.TrimSpace(code) != "" {
			a.notifyInfo(i18n.Shared(a.language(), "desktop.science.debug.session.draft"))
		}
		return
	}
	if p.science.busy || strings.TrimSpace(code) == "" {
		return
	}
	if len(code) > scienceCodeLimit {
		a.notify(i18n.Shared(a.language(), "desktop.science.tooLarge"))
		return
	}
	if provider == &integrations.R && rcode.Incomplete(code) {
		v.insertConsoleBreak(true)
		return
	}
	// A trust prompt can outlive the draft. Keep it intact if the request is
	// refused and never run a draft the user has since replaced.
	generation := p.science.rGeneration
	a.requireProjectTrust(p, func() {
		if p != a.project || p.science.rGeneration != generation || p.science.busy || !p.trust.allowed() || v.prompt.Text() != code ||
			p.science.active() != provider || p.scienceProfile() != provider || v.prompt.GetEditor().CompositionActive() {
			return
		}
		a.sendScience(p, datasession.Request{Op: "execute", Code: code})
		if !p.science.busy {
			return
		}
		v.depth, v.draft, v.draftCaret = 0, "", 0
		v.prompt.SetText("")
		if v.editor != nil {
			v.editor.ClearHistory()
		}
		v.focusConsole = true
	})
}

func (a *App) sciencePrompt(c ui.C, p *project) {
	s := &p.science
	if s.live != nil && s.live.input != nil {
		a.drawRInput(c.Part("r-stdin"), p, s.live.input)
		return
	}
	v, lang := &s.panels, a.language()
	fontSize := a.theme.Metrics.FontSizeM
	line := fontSize + 7
	first := max(float32(shellHideSize), line+4)
	a.scienceConsoleRecovery(c, p)
	stacked := s.active() == &integrations.R && !c.AtLeast(ui.Width(340))
	caption := c.AtLeast(ui.Width(435)) || stacked && c.AtLeast(ui.Width(245))
	var draft debugConsoleDraft
	var ready bool
	entry := ui.Row(c.Part("entry")).FillWidth().Shrink(0).PadSides(5, 8, 5, 10).Items(ui.Start)
	entry.Children(func() {
		gutter := ui.Row(c.Part("prompt")).Width(sciencePromptGutter).Height(first).Items(ui.Center).Shrink(0)
		v.fieldID = ui.ID(c.Part("entry-field"))
		if v.focusConsole {
			c.Canvas().RequestFocus(v.fieldID)
			v.focusConsole = false
		}
		pad := (first - line) / 2
		field := ui.TextArea(c, &v.prompt, i18n.Shared(lang, "desktop.science.panels.input"), "", ui.WithID(v.fieldID)).
			Grow(1).MinWidth(0).AutoGrow(4).PadSides(pad, 0, pad, 0).FontSize(fontSize).
			Border(0, gfx.Color{}).Background(gfx.Color{}).Shadow(gfx.ShadowNone)
		// Viva's default AutoGrow starts at 64 px even for one empty line.
		// Keep its width tracking and use the native wrap layout for height.
		snapshot := &base.WidgetsOf(field.GetF()).GetTextareas()[field.N().Aux]
		rows := 1
		if layout := snapshot.Layout; layout != nil && snapshot.Value != "" {
			if len(snapshot.Value) > sciencePromptColorBytes {
				rows = 4
			} else if width := layout.BoxWidth(); width > 0 {
				width += 2 * a.theme.Metrics.TextInsetX() // no horizontal padding here
				rows = min(4, max(1, layout.RowCount(c.Canvas(), a.theme, snapshot.LayoutText(), width, snapshot.NoWrap)))
			}
		}
		field.MinHeight(first).Height(first + float32(rows-1)*line)
		if s.active() == &integrations.R && rows > 1 && snapshot.Layout != nil {
			layout := snapshot.Layout
			entry.DrawOver(func(d *ui.DrawContext) {
				drawSciencePromptMarkers(d.Canvas, layout, gfx.TextStyle{Color: d.Fade(a.colors.Accent), Mono: true, Size: fontSize})
			})
		} else {
			gutter.Children(func() {
				ui.Text(c, ">").Mono().FontSize(fontSize).Color(a.colors.Accent)
			})
		}
		a.highlightSciencePrompt(p, field)
		a.scienceSuggestions(c, s, field)
		draft, ready = a.consoleDraftTarget(p)
		if draft.session != nil {
			a.debugConsoleFramePicker(c, p, draft, caption)
		}
		if !stacked {
			a.sciencePromptActions(c, p, first, false, draft, ready)
		}
	})
	if stacked {
		a.sciencePromptActions(c, p, first, true, draft, ready)
	}
}

func (a *App) sciencePromptActions(c ui.C, p *project, first float32, stacked bool, draft debugConsoleDraft, ready bool) {
	s, v, lang := &p.science, &p.science.panels, a.language()
	actions := ui.Row(c.Part("actions")).Height(first).Items(ui.Center).Gap(2).Shrink(0)
	if stacked {
		actions = actions.FillWidth().Gap(1)
	}
	actions.Children(func() {
		if !a.debugConsoleDraftButton(c, p, draft, ready) {
			run := i18n.Shared(lang, "workbench.run")
			hint := i18n.Shared(lang, "desktop.science.panels.hint")
			if s.active() == &integrations.R {
				hint = i18n.Shared(lang, "desktop.science.console.continuationKeys")
			}
			tip := run + "   " + hint
			if s.debugging != nil {
				tip = i18n.Shared(lang, "desktop.science.debug.session.reserved")
			}
			disabled := s.busy || s.debugging != nil || strings.TrimSpace(v.prompt.Text()) == ""
			if a.runToolButtonWithHint(c.Part("run"), run, tip, icons.Play, a.colors.Success, disabled) {
				c.After(func() { a.submitSciencePrompt(p) })
			}
		}
		if stacked {
			ui.Spacer(c)
		}
		a.scienceHintButton(c, s)
		a.scienceHistory(c, v)
		a.scienceOutputActions(c, &v.console, s.displayConsole(), s.clearConsole)
	})
}

func (s *scienceState) clearConsole() {
	s.panels.console.clear(&s.console)
	if live := s.live; live != nil {
		live.cleared, live.preview = live.latest, ""
	}
	if s.active() == &integrations.R {
		// The approved session_log tool must not expose previously cleared
		// diagnostics. Never widen that tool to the full R transcript.
		s.panels.log.clear(&s.log)
	}
}

func (a *App) scienceOutputActions(c ui.C, out *scienceTranscript, value string, clearOutput func()) {
	if _, clicked := a.toolIconButton(c.Part("wrap"), a.text.Console.Wrap, icons.WrapText, out.wrap, false); clicked {
		out.wrap = !out.wrap
	}
	if _, clicked := a.toolIconButton(c.Part("end"), a.text.Console.ScrollToEnd, icons.ArrowDownToLine, false, value == ""); clicked {
		c.After(out.view.ScrollToEnd)
	}
	if _, clicked := a.toolIconButton(c.Part("clear"), i18n.Shared(a.language(), "ui.clear"), icons.Eraser, false, value == ""); clicked {
		c.After(clearOutput)
	}
}

// textview lays out just the visible cells. The line index and horizontal
// extent depend on the incoming transcript, not on every scroll or repaint.
type scienceTranscript struct {
	failure        *scienceConsoleFailure
	code           *scienceCodeIndex
	view           textview.View
	find           outputFind
	findOrigin     scienceFindOrigin
	contentVersion uint64
	source, filter string
	lines          textview.Strings
	widest         int
	revision       uint64
	wrap           bool
}

func (out *scienceTranscript) sync(value, filter string) {
	if value == "" {
		out.failure = nil
	}
	if value == out.source && filter == out.filter {
		return
	}
	appendOnly := filter == out.filter && strings.HasPrefix(value, out.source)
	delta := value
	if appendOnly && strings.HasSuffix(out.source, "\n") {
		// Each append produces a new immutable transcript. Own just the new
		// bytes so the index never pins a full old transcript per chunk.
		delta = strings.Clone(value[len(out.source):])
	} else {
		if !appendOnly {
			if out.find.open {
				out.find.invalidate()
				out.findOrigin = scienceFindOrigin{}
			}
			out.view.Selection.Clear()
		}
		out.widest, out.lines, out.code = 0, nil, nil
	}
	out.source, out.filter = value, filter
	out.contentVersion++
	out.revision++
	if delta == "" {
		return
	}
	query := strings.ToLower(strings.TrimSpace(filter))
	delta = strings.TrimSuffix(delta, "\n")
	if query == "" && len(delta) >= 8192 {
		// Thousands of short output rows otherwise copy the entire slice
		// on successive grows. Count only large, unfiltered appends.
		out.lines = slices.Grow(out.lines, 1+strings.Count(delta, "\n"))
	}
	for line := range strings.SplitSeq(delta, "\n") {
		if query != "" && !strings.Contains(strings.ToLower(line), query) {
			continue
		}
		line = strings.TrimSuffix(line, "\r")
		out.lines = append(out.lines, line)
		out.widest = max(out.widest, scienceOutputCells(line, 0))
	}
}

func (a *App) scienceOutput(c ui.C, p *project, out *scienceTranscript, value, filter, label, empty string) {
	out.sync(value, filter)
	rConsole := out == &p.science.panels.console && p.science.active() == &integrations.R
	if rConsole {
		a.scienceFindBar(c, p, out)
	}
	if len(out.lines) == 0 {
		if value != "" {
			empty = a.text.Console.NoMatches
		}
		a.panelMessage(c, empty, a.colors.Subtle)
		return
	}
	help := out == &p.science.panels.help
	font := a.outputFont()
	spec := textview.Spec{
		Label: label, Source: out.lines, Revision: out.revision,
		Scroll: true, Follow: out == &p.science.panels.console || out == &p.science.panels.log, Wrap: help || out.wrap,
		Font: font.textStyle(), LineHeight: font.lineHeight(c.Canvas()), PadX: 10, PadY: 6,
		Selection: a.terminalLook().Selection, Copy: a.copyConsoleText,
	}
	spec.Font.Color = a.colors.Text
	if !spec.Wrap {
		advance, _ := c.Canvas().MonoCellSize(spec.Font.Size, spec.Font.MonoFace)
		spec.ContentWidth = float32(out.widest)*advance + 2*spec.PadX + 8
	}
	if help {
		spec.Spans = a.scienceTopicSpans
		spec.Open = func(_ int, link textview.Span) {
			a.requestScienceHelp(p, datasession.Request{Op: "help", Query: link.Label})
		}
	} else {
		spec.Spans = a.scienceOutputSpans
		if index := out.code; index != nil {
			spec.Spans = func(row int, line string, dst []textview.Span) []textview.Span {
				return a.scienceCodeSpans(index, row, line, dst)
			}
		}
		menu := &outputMenu{
			all:  func() string { return strings.Join(out.lines, "\n") },
			wrap: out.wrap, toggleWrap: func() { out.wrap = !out.wrap },
		}
		if rConsole {
			menu.find = func() { a.openScienceFind(p, c.Canvas().Focused(), surfaceContextMenu) }
			menu.clear = p.science.clearConsole
			a.highlightScienceMatches(&spec, &out.find)
		}
		spec.Menu = a.outputLineMenu(c, p, "", &out.view, out.lines, menu)
	}
	box := out.view.Declare(c.Part("output"), spec).FillWidth().Grow(1).MinHeight(0)
	if rConsole {
		out.manageFindScroll(box)
		out.revealScienceMatch(c, box, spec)
	}
	if rConsole && scienceClearShortcut(box) {
		c.After(func() {
			p.science.clearConsole()
			p.science.panels.focusConsole = true
		})
	}
}

func (a *App) scienceOutputSpans(_ int, line string, dst []textview.Span) []textview.Span {
	var color gfx.Color
	switch {
	case strings.HasPrefix(line, "> "), strings.HasPrefix(line, "+ "):
		color = a.colors.Accent
	case sasMessageLevel(line) == 1:
		color = a.theme.Danger
	case sasMessageLevel(line) == 2:
		color = a.colors.Warning
	case sasMessageLevel(line) == 3:
		color = a.colors.Subtle
	default:
		return dst
	}
	return append(dst, textview.Span{From: 0, To: len(line), Color: color})
}
