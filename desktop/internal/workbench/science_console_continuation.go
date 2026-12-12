package workbench

import (
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/caovc/openide/integrations/rcode"
	"github.com/vivaui/viva/base"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
)

// Return and Run continue the entire unfinished draft. Shift+Return edits
// at the caret, replacing a selection just as the native editor would.
func (v *sciencePanels) insertConsoleBreak(continueDraft bool) {
	editor := v.prompt.GetEditor()
	if editor == nil || editor.CompositionActive() {
		return
	}
	target := editor.Selection()
	if continueDraft {
		target.Start, target.End = editor.RuneCount(), editor.RuneCount()
	}
	before := editor.String()[:editor.ByteOffset(target.Start)]
	indent := ""
	if len(before) <= scienceCodeLimit {
		indent = rcode.Indent(before)
	}
	editor.ReplaceRange(target, "\n"+indent)
	v.suggestions.close()
	v.depth, v.draft, v.focusConsole = 0, "", true
}

const sciencePromptGutter = 17

// The native textarea has already laid out the current frame. Follow its
// exact scroll and visual rows. Soft wraps aren't new lines of R source.
func drawSciencePromptMarkers(canvas *gfx.Canvas, layout *base.TextareaLayout, style gfx.TextStyle) {
	if layout.LineHeight <= 0 || layout.Content.Height <= 0 {
		return
	}
	value := layout.RowsText()
	gutter := layout.Content
	gutter.X -= sciencePromptGutter
	gutter.Width = sciencePromptGutter
	canvas.Clip(gutter)
	defer canvas.Unclip()
	for i := max(0, int(layout.Scroll/layout.LineHeight)); i < len(layout.Rows); i++ {
		bounds := gutter
		bounds.Y += float32(i)*layout.LineHeight - layout.Scroll
		if bounds.Y >= gutter.Y+gutter.Height {
			break
		}
		bounds.Height = layout.LineHeight
		offset := layout.Rows[i].Start
		if offset == 0 {
			canvas.Label(">", bounds, style)
		} else if offset <= len(value) && value[offset-1] == '\n' {
			canvas.Label("+", bounds, style)
		}
	}
}

type scienceConsoleFailure struct {
	code, preview string
	line, column  int
}

// Parse only R's machine-readable location prefix. The diagnostic itself
// stays in the transcript in the interpreter's language.
func (s *scienceState) noteConsoleReply(req datasession.Request, reply datasession.Response, err error) {
	if req.Op != "execute" || req.Complete || req.Silent || req.AgentCall != "" || s.active() != &integrations.R ||
		reply.Interrupted || err == nil && reply.Error == "" || req.Code == "" || len(req.Code) > scienceCodeLimit {
		return
	}
	failure := &scienceConsoleFailure{code: req.Code}
	if location, ok := strings.CutPrefix(reply.Error, "<text>:"); ok {
		row, rest, _ := strings.Cut(location, ":")
		col, _, found := strings.Cut(rest, ":")
		line, lineErr := strconv.Atoi(row)
		column, colErr := strconv.Atoi(col)
		if found && lineErr == nil && colErr == nil && line > 0 && column > 0 {
			failure.line, failure.column = line, column
		}
	}
	if failure.line == 0 {
		first, _, _ := strings.Cut(req.Code, "\n")
		failure.preview = truncateDisplayText(first, 120)
	}
	s.panels.console.failure = failure
}

// R reports one-based character columns with eight-column tab stops. Viva
// stores the caret as a rune offset, even inside a UTF-8 draft.
func (failure *scienceConsoleFailure) caret() int {
	line, column, caret := 1, 1, 0
	for _, r := range failure.code {
		if line == failure.line && (column >= failure.column || r == '\n') {
			break
		}
		switch r {
		case '\n':
			line, column = line+1, 1
		case '\t':
			column += 8 - (column-1)%8
		default:
			column++
		}
		caret++
	}
	return caret
}

func (a *App) recoverScienceCommand(p *project, failure *scienceConsoleFailure) {
	v := &p.science.panels
	editor := v.prompt.GetEditor()
	if p != a.project || p.scienceProfile() != &integrations.R || p.science.active() != &integrations.R ||
		failure == nil || failure != v.console.failure || editor == nil || editor.CompositionActive() {
		return
	}
	a.performed("science.console.recover", surfaceButton)
	v.suggestions.close()
	v.search.open = false
	// Never replace a newer draft on arrival of an error. Explicit retrieval
	// is a single undoable edit and does not submit the failed code again.
	editor.ReplaceRange(text.Range{End: editor.RuneCount()}, failure.code)
	if failure.line > 0 {
		editor.MoveTo(failure.caret(), false)
	}
	v.console.failure = nil
	v.depth, v.draft, v.focusConsole = 0, "", true
}

func (a *App) scienceConsoleRecovery(c ui.C, p *project) {
	v := &p.science.panels
	failure := v.console.failure
	if failure == nil || p.science.active() != &integrations.R {
		return
	}
	lang := a.language()
	location := failure.preview
	if failure.line > 0 {
		location = i18n.SharedFormat(lang, "desktop.science.console.errorLocation", map[string]string{
			"line": strconv.Itoa(failure.line), "column": strconv.Itoa(failure.column),
		})
	}
	ui.Row(c.Part("recover")).FillWidth().Height(logToolbarHeight).PadX(8).Gap(6).Items(ui.Center).Shrink(0).Children(func() {
		ui.Text(c, location).Ellipsis().EllipsisTooltip(true).Grow(1).MinWidth(0).Color(a.colors.Subtle).FontSize(a.theme.Metrics.FontSizeS)
		label := i18n.Shared(lang, "desktop.science.console.recover")
		editor := v.prompt.GetEditor()
		button := ui.Button(c.Part("edit-failed"), label).Ghost().Icon(icons.Undo2).Shrink(0).Disabled(editor != nil && editor.CompositionActive())
		if c.AtLeast(ui.Width(300)) {
			button.Small()
		} else {
			button.IconOnly().Size(shellHideSize, shellHideSize).Tooltip(label)
		}
		if button.Clicked() {
			c.After(func() { a.recoverScienceCommand(p, failure) })
		}
		if _, clicked := a.toolIconButton(c.Part("dismiss-failed"), i18n.Shared(lang, "ui.close"), icons.X, false, false); clicked {
			v.console.failure = nil
		}
	})
}
