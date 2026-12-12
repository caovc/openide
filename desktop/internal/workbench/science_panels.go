package workbench

import (
	"slices"
	"strings"

	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
	"github.com/1lck/Lithe-IDEA/desktop/internal/i18n"
	"github.com/1lck/Lithe-IDEA/desktop/internal/icons"
	"github.com/vivaui/viva/app"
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
	back               []datasession.Request
	doc                datasession.Request

	prompt                    ui.Field
	fieldID                   gfx.ID
	editor                    *text.Editor
	input                     app.TextInput
	focusConsole, historyOpen bool
	history                   []string
	depth                     int
	draft                     string

	objects                     scienceCatalog[datasession.Object]
	packages                    scienceCatalog[datasession.Package]
	tablesOnly, environmentMenu bool
	pending                     datasession.Request
	confirming                  bool
}

func (a *App) drawSciencePanels(c ui.C, p *project, pane string) {
	s := &p.science
	ui.Column(c.Key(pane)).Fill().Background(a.colors.Editor).Children(func() {
		switch pane {
		case itemScience:
			a.scienceOutput(c, p, &s.panels.console, s.console, "", i18n.Shared(a.language(), "desktop.science.console"), i18n.Shared(a.language(), "desktop.science.panels.emptyConsole"))
			ui.Divider(c)
			a.sciencePrompt(c, p)
		case itemScienceLog:
			a.scienceLog(c, p)
		case itemScienceVariables:
			a.scienceObjects(c, p)
		case itemSciencePackages:
			a.sciencePackages(c, p)
		case itemScienceHelp:
			a.scienceHelp(c, p)
		}
	})
}

// A history step never runs a command. Returning past the most recent entry
// restores the draft the user was editing when they first pressed Up.
func (v *sciencePanels) remember(code string) {
	v.depth, v.draft = 0, ""
	if len(code) > 64<<10 || strings.TrimSpace(code) == "" {
		return
	}
	if n := len(v.history); n != 0 && v.history[n-1] == code {
		return
	}
	const limit = 100
	if len(v.history) == limit {
		v.history = slices.Delete(v.history, 0, 1)
	}
	v.history = append(v.history, strings.Clone(code))
}

func (v *sciencePanels) recall(depth int) {
	if depth == v.depth || depth < 0 || depth > len(v.history) {
		return
	}
	if v.depth == 0 {
		v.draft = v.prompt.Text()
	}
	v.depth = depth
	if depth == 0 {
		v.prompt.SetText(v.draft)
	} else {
		v.prompt.SetText(v.history[len(v.history)-depth])
	}
}

func (a *App) submitSciencePrompt(p *project) {
	v := &p.science.panels
	code := v.prompt.Text()
	if p != a.project || p.standalone || p.remote != nil || p.science.busy || strings.TrimSpace(code) == "" {
		return
	}
	if len(code) > scienceCodeLimit {
		a.notify(i18n.Shared(a.language(), "desktop.science.tooLarge"))
		return
	}
	// A trust prompt can outlive the draft. Keep it intact if the request is
	// refused and never run a draft the user has since replaced.
	a.requireProjectTrust(p, func() {
		if p != a.project || p.science.busy || !p.trust.allowed() || v.prompt.Text() != code {
			return
		}
		a.sendScience(p, datasession.Request{Op: "execute", Code: code})
		v.prompt.SetText("")
		if v.editor != nil {
			v.editor.ClearHistory()
		}
		v.focusConsole = true
	})
}

// Keep Viva's multiline editing, input method and paste support. Shift+Enter
// is TextInsertLineBreak and reaches the editor; only a plain Return submits.
func (a *App) scienceConsoleInput(id gfx.ID, original *app.TextInput) *app.TextInput {
	p := a.project
	if p == nil || !a.chrome.isOpen(catalogIndex[itemScience]) || id.IsZero() || p.science.panels.fieldID != id || original == nil || original.Editor == nil {
		return original
	}
	v := &p.science.panels
	editor := original.Editor
	v.editor, v.input = editor, *original
	v.input.NavigationKeys = true
	v.input.Editor = nil
	v.input.State = app.TextStateOf(editor)
	v.input.OnEvent = func(event app.TextEvent) (app.TextState, error) {
		if event.Kind == app.TextCommandEvent && event.Command == app.TextInsertNewline && !editor.CompositionActive() {
			a.submitSciencePrompt(p)
		} else {
			event.Apply(editor)
		}
		state := app.TextStateOf(editor)
		state.Redraw = true
		return state, nil
	}
	return &v.input
}

func (a *App) scienceConsoleKey(event gfx.KeyEvent) gfx.EventResult {
	p := a.project
	if p == nil || !a.chrome.isOpen(catalogIndex[itemScience]) || event.Release || event.Target.IsZero() {
		return gfx.EventResult{}
	}
	v := &p.science.panels
	if event.Target != v.fieldID || v.editor == nil || v.editor.CompositionActive() {
		return gfx.EventResult{}
	}
	switch {
	case event.Key == gfx.KeyEnter && (event.Modifiers == 0 || event.Modifiers == ui.Primary):
		a.submitSciencePrompt(p)
	case event.Modifiers == 0 && (event.Key == gfx.KeyUp || event.Key == gfx.KeyDown):
		// Preserve vertical cursor movement within a multiline draft.
		sel := v.editor.Selection()
		cursor := v.editor.ByteOffset(v.editor.Caret())
		code := v.editor.String()
		if sel.Start != sel.End {
			return gfx.EventResult{}
		}
		if event.Key == gfx.KeyUp && !strings.Contains(code[:cursor], "\n") {
			v.recall(v.depth + 1)
		} else if event.Key == gfx.KeyDown && !strings.Contains(code[cursor:], "\n") {
			v.recall(v.depth - 1)
		} else {
			return gfx.EventResult{}
		}
	default:
		return gfx.EventResult{}
	}
	return gfx.EventResult{Handled: true, Repaint: true}
}

func (a *App) sciencePrompt(c ui.C, p *project) {
	s := &p.science
	v, lang := &s.panels, a.language()
	ui.Row(c.Part("entry")).FillWidth().Shrink(0).PadSides(4, 8, 4, 8).Gap(4).Items(ui.Center).Children(func() {
		ui.Icon(c, icons.ChevronRight).Size(16, 16).Shrink(0).Color(a.colors.Accent)
		v.fieldID = ui.ID(c.Part("entry-field"))
		if v.focusConsole {
			c.Canvas().RequestFocus(v.fieldID)
			v.focusConsole = false
		}
		ui.TextArea(c, &v.prompt, i18n.Shared(lang, "desktop.science.panels.input"), i18n.Shared(lang, "desktop.science.panels.hint"), ui.WithID(v.fieldID)).
			Grow(1).MinWidth(0).AutoGrow(4).MinHeight(28).MaxHeight(96).PadSides(6, 6, 6, 6).
			Border(0, gfx.Color{}).Background(gfx.Color{}).Shadow(gfx.ShadowNone)
		disabled := s.busy || strings.TrimSpace(v.prompt.Text()) == ""
		if _, clicked := a.toolIconButton(c.Part("run"), i18n.Shared(lang, "workbench.run"), icons.Play, false, disabled); clicked {
			c.After(func() { a.submitSciencePrompt(p) })
		}
		anchor, clicked := a.toolIconButton(c.Part("history"), i18n.Shared(lang, "desktop.science.panels.history"), icons.History, v.historyOpen, len(v.history) == 0)
		if clicked {
			v.historyOpen = !v.historyOpen
		}
		if v.historyOpen {
			ui.Menu(c.Part("history-menu"), anchor, &v.historyOpen, func(menu *ui.MenuItems) {
				menu.WidthRange(180, 460)
				for depth := 1; depth <= min(20, len(v.history)); depth++ {
					label := truncateDisplayText(v.history[len(v.history)-depth], 85)
					if menu.Item(label).Clicked() {
						c.After(func() {
							v.recall(depth)
							v.focusConsole = true
						})
					}
				}
			})
		}
		a.scienceOutputActions(c, &v.console, &s.console)
	})
}

func (a *App) scienceOutputActions(c ui.C, out *scienceTranscript, value *string) {
	if _, clicked := a.toolIconButton(c.Part("wrap"), a.text.Console.Wrap, icons.WrapText, out.wrap, false); clicked {
		out.wrap = !out.wrap
	}
	if _, clicked := a.toolIconButton(c.Part("end"), a.text.Console.ScrollToEnd, icons.ArrowDownToLine, false, *value == ""); clicked {
		c.After(out.view.ScrollToEnd)
	}
	if _, clicked := a.toolIconButton(c.Part("clear"), i18n.Shared(a.language(), "ui.clear"), icons.Eraser, false, *value == ""); clicked {
		c.After(func() {
			*value = ""
			out.view.Selection.Clear()
		})
	}
}

func (a *App) scienceLog(c ui.C, p *project) {
	s := &p.science
	v, lang := &s.panels, a.language()
	ui.Row(c.Part("toolbar")).FillWidth().Height(logToolbarHeight).Shrink(0).PadX(8).Items(ui.Center).Gap(4).Children(func() {
		label := i18n.Shared(lang, "desktop.science.panels.logSearch")
		ui.TextField(c, &v.logFilter, label, label).Icon(icons.Search).Grow(1).MinWidth(0).MaxWidth(360)
		ui.Spacer(c)
		if _, clicked := a.toolIconButton(c.Part("copy"), a.text.Console.CopyAll, icons.Copy, false, s.log == ""); clicked {
			c.After(func() { a.copyConsoleText(s.log) })
		}
		a.scienceOutputActions(c, &v.log, &s.log)
	})
	ui.Divider(c)
	a.scienceOutput(c, p, &v.log, s.log, v.logFilter, a.text.Logs.Logs, i18n.Shared(lang, "desktop.science.panels.emptyLog"))
}

// textview lays out just the visible cells. The line index and horizontal
// extent depend on the incoming transcript, not on every scroll or repaint.
type scienceTranscript struct {
	view           textview.View
	source, filter string
	lines          textview.Strings
	widest         int
	revision       uint64
	wrap           bool
}

func (out *scienceTranscript) sync(value, filter string) {
	if value == out.source && filter == out.filter {
		return
	}
	if filter != out.filter || !strings.HasPrefix(value, out.source) {
		out.view.Selection.Clear()
	}
	out.source, out.filter = value, filter
	out.revision++
	out.widest = 0
	out.lines = nil
	if value == "" {
		return
	}
	query := strings.ToLower(strings.TrimSpace(filter))
	for line := range strings.SplitSeq(strings.TrimSuffix(value, "\n"), "\n") {
		if query != "" && !strings.Contains(strings.ToLower(line), query) {
			continue
		}
		line = strings.TrimSuffix(line, "\r")
		out.lines = append(out.lines, line)
		out.widest = max(out.widest, outputLineCells(line))
	}
}

func (a *App) scienceOutput(c ui.C, p *project, out *scienceTranscript, value, filter, label, empty string) {
	out.sync(value, filter)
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
		Scroll: true, Follow: !help, Wrap: help || out.wrap,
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
		spec.Menu = a.outputLineMenu(c, p, "", &out.view, out.lines, &outputMenu{
			all:  func() string { return strings.Join(out.lines, "\n") },
			wrap: out.wrap, toggleWrap: func() { out.wrap = !out.wrap },
		})
	}
	out.view.Declare(c.Part("output"), spec).FillWidth().Grow(1).MinHeight(0)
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
