package workbench

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// Only the window thread touches the execution. Keep the preview out of the
// committed transcript: Ark returns the complete output in its final frame.
type scienceRExecution struct {
	latest, cleared, preview string
	input                    *scienceRInput
	shiny                    *scienceShiny
}

type scienceRInput struct {
	request        *datasession.InputRequest
	field          ui.Field
	id             gfx.ID
	focus, sending bool
}

func (s *scienceState) displayConsole() string {
	if s.live != nil && s.live.preview != "" {
		return s.live.preview
	}
	return s.console
}

func (live *scienceRExecution) finish(final string, failed bool) string {
	if live.shiny != nil {
		live.closeShinyPage()
	}
	if failed && final == "" {
		final = live.latest
	}
	return strings.TrimPrefix(final, live.cleared)
}

func (live *scienceRExecution) show(s *scienceState, snapshot, omitted string) {
	live.latest = snapshot
	live.preview = s.console
	scienceAppend(&live.preview, strings.TrimPrefix(snapshot, live.cleared), omitted)
}

func (a *App) runScienceRequest(ctx context.Context, p *project, client *datasession.Client, req datasession.Request, started func(string), live *scienceRExecution) (datasession.Response, error) {
	if req.WorkspaceOperation() {
		return client.DoWorkspace(ctx, req)
	}
	if live == nil {
		return client.DoWithStartup(ctx, req, started)
	}
	current := func(a *App) bool {
		return a.project == p && p.science.live == live && p.science.busy && p.trust.allowed()
	}
	// The worker may be faster than a hidden or stalled window. Retain
	// only the newest cumulative snapshot and one queued wake.
	var mu sync.Mutex
	var pending string
	output := func(text string) {
		mu.Lock()
		queued := pending != ""
		pending = text
		mu.Unlock()
		if queued {
			return
		}
		a.post(func(a *App) {
			mu.Lock()
			snapshot := pending
			pending = ""
			mu.Unlock()
			omitted := i18n.Shared(a.language(), "desktop.science.truncated")
			if current(a) {
				live.show(&p.science, snapshot, omitted)
				return
			}
			// The calculation kept running after the user showed another session.
			if a.project == p && p.trust.allowed() {
				if away := p.science.parkedExecution(live); away != nil {
					tmp := scienceState{console: away.console}
					live.show(&tmp, snapshot, omitted)
				}
			}
		})
	}
	input := func(request *datasession.InputRequest) {
		a.post(func(a *App) {
			if a.project != p || !p.trust.allowed() {
				return
			}
			if !current(a) {
				if away := p.science.parkedExecution(live); away != nil && !away.interrupting {
					away.dropInput()
					away.inputSequence++
					live.input = &scienceRInput{request: request, focus: true}
				}
				return
			}
			if p.science.interrupting {
				return
			}
			s := &p.science
			s.dropRInput()
			s.inputSequence++
			live.input = &scienceRInput{request: request, focus: true}
			s.panels.suggestions.close()
			s.panels.search.open = false
			if p.scienceProfile() == &integrations.R {
				a.selectScienceTool(p, itemScience)
			} else {
				a.notify(i18n.Shared(a.language(), "desktop.science.input.waiting"))
			}
		})
	}
	if run := live.shiny; run != nil {
		// Revoke the route on the worker as soon as Ark returns, even if
		// the window has not yet processed its final response.
		defer run.end()
		return client.DoShiny(ctx, req, started, output, input, func(address string) {
			a.post(func(a *App) {
				if a.project != p || !p.trust.allowed() || p.trust.revision != run.trust || run.ctx.Err() != nil || run.address != "" {
					return
				}
				if current(a) || p.science.parkedExecution(live) != nil {
					run.address = address
				}
			})
		})
	}
	return client.DoInteractive(ctx, req, started, output, input)
}

func (s *scienceState) dropRInput() {
	if s.live == nil || s.live.input == nil {
		return
	}
	s.live.input.field.Wipe()
	s.live.input = nil
	s.panels.focusConsole = true
}

func (a *App) sendRInput(p *project, in *scienceRInput) {
	s := &p.science
	if a.project != p || s.live == nil || s.live.input != in || !s.busy || s.interrupting || in.sending ||
		!p.trust.allowed() || p.scienceProfile() != &integrations.R || in.field.GetEditor() == nil || in.field.GetEditor().CompositionActive() {
		return
	}
	value := in.field.Text()
	request := in.request
	if !request.ValidInput(value) {
		limit := datasession.MaxInputBytes
		if request.Password {
			limit = datasession.MaxPasswordBytes
		}
		a.notifyError(i18n.SharedFormat(a.language(), "desktop.science.input.invalid", map[string]string{"limit": strconv.Itoa(limit)}))
		in.focus = true
		return
	}
	in.sending = true
	in.field.Wipe()
	live := s.live
	a.background(p, 0, func(ctx context.Context) func(*App) {
		err := request.Reply(ctx, value)
		return func(a *App) {
			a.finishRInput(p, live, in, err)
		}
	})
}

func (a *App) finishRInput(p *project, live *scienceRExecution, in *scienceRInput, err error) {
	// A fast script may have asked its next question or finished while
	// another console was on screen. Only the original question may be wiped.
	if a.project != p || live.input != in {
		return
	}
	s := &p.science
	away := s.parkedExecution(live)
	if s.live == live {
		s.dropRInput()
	} else if away != nil {
		away.dropInput()
	} else {
		return
	}
	// log-exempt: 输入可能含密码。中断和会话关闭都会撤销问题。
	if err == nil || errors.Is(err, os.ErrClosed) || errors.Is(err, context.Canceled) {
		return
	}
	message := i18n.Shared(a.language(), "desktop.science.input.failed")
	if away != nil {
		scienceAppend(&away.console, "! "+message, i18n.Shared(a.language(), "desktop.science.truncated"))
	} else {
		a.notifyError(message)
	}
}

func (a *App) scienceRInputKey(event gfx.KeyEvent) bool {
	p := a.project
	if event.Release || event.Target.IsZero() || p == nil || p.science.live == nil || a.root.Overlay() {
		return false
	}
	s := &p.science
	in := s.live.input
	if in == nil || event.Target != in.id || in.field.GetEditor() == nil || in.field.GetEditor().CompositionActive() ||
		!a.chrome.isOpen(catalogIndex[itemScience]) || p.scienceProfile() != &integrations.R {
		return false
	}
	switch {
	case event.Key == gfx.KeyEscape && event.Modifiers == 0:
		a.interruptScience(p, s.interrupt, surfaceShortcut)
	case (event.Modifiers == gfx.ModifierControl || event.Modifiers == ui.Primary) && strings.EqualFold(event.Text, "l"):
		s.clearConsole()
	default:
		return false
	}
	return true
}

// Separate from the R code editor so replies never enter history, completion,
// draft recovery or the syntax highlighter. Each question owns its undo stack.
func (a *App) drawRInput(c ui.C, p *project, in *scienceRInput) {
	s, lang := &p.science, a.language()
	c = c.Key(strconv.FormatUint(s.rGeneration, 10) + "/" + strconv.Itoa(s.inputSequence))
	label := i18n.Shared(lang, "desktop.science.input.answer")
	hint := i18n.Shared(lang, "desktop.science.input.submit")
	disabled := in.sending || s.interrupting
	ui.Container(c).FillWidth().MinWidth(0).Shrink(0).PadSides(6, 8, 6, 10).Gap(4).Children(func() {
		if prompt := strings.TrimSpace(in.request.Prompt); prompt != "" {
			ui.Text(c, prompt).Mono().FontSize(a.theme.Metrics.FontSizeM).Color(a.colors.Text).FillWidth().Ellipsis().EllipsisTooltip(true)
		}
		ui.Row(c.Part("response")).FillWidth().Items(ui.Center).Gap(6).Children(func() {
			if in.request.Password {
				label = i18n.Shared(lang, "desktop.science.input.password")
				ui.Icon(c, icons.Lock).Size(14, 14).Shrink(0).Color(a.colors.Warning)
			}
			// Moving between an expanded panel and its dock changes the
			// widget identity, but the pending question stays the same.
			if id := ui.ID(c.Part("answer")); id != in.id || s.panels.focusConsole {
				in.id, in.focus = id, true
				s.panels.focusConsole = false
			}
			if in.focus && !a.root.Overlay() && !disabled {
				// A late prompt must not turn the next search keystroke
				// or script edit into an answer to the running code.
				focus := c.Canvas().Focused()
				if !s.panels.console.find.open && a.focusedDocument(focus) == nil &&
					a.focusedTerminal(focus) == nil && a.agentComposerConversation(focus) == nil {
					c.Canvas().RequestFocus(in.id)
				}
				in.focus = false
			}
			field := ui.TextField(c, &in.field, label, label, ui.WithID(in.id)).Grow(1).MinWidth(0).Disabled(disabled)
			if in.request.Password {
				field = field.Secure().Tooltip(label)
			}
			clicked := a.runToolButtonWithHint(c.Part("submit"), i18n.Shared(lang, "desktop.science.input.answer"), hint, icons.Check, a.colors.Accent, disabled)
			if !disabled && (field.Submitted() || clicked) {
				c.After(func() { a.sendRInput(p, in) })
			}
			if c.AtLeast(ui.Width(272)) {
				a.scienceOutputActions(c, &s.panels.console, s.displayConsole(), s.clearConsole)
			}
		})
	})
}
