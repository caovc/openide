package workbench

import (
	"context"
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// debugExceptionInfo declares the exception info button of the exceptions section and the account it
// fetched. The button shows while the thread is stopped and the adapter negotiated the request; the
// answer is kept until the thread resumes.
func (a *App) debugExceptionInfo(c ui.C, p *project) {
	d := &p.debug
	if d.state != "paused" || d.activeSession() == nil {
		return
	}
	if d.showingRCondition() {
		a.debugRCondition(c.Part("r-condition"), p)
	} else if d.showingException() && d.exceptionStop.Description != "" {
		// This text is the adapter's condition, not an error in the session.
		ui.Text(c, d.exceptionStop.Description).FillWidth().Shrink(0).PadX(8).LineHeight(debugRowHeight).
			FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Warning).Ellipsis().EllipsisTooltip(true)
	}
	// Ark reports the class inside the R condition dialog. Do not add
	// a generic exception button to ordinary breakpoints and steps.
	if d.pausedThread == nil || d.capabilities == nil || !d.capabilities.SupportsExceptionInfoRequest || d.negotiatedArkConditionInfo() {
		return
	}
	ui.Row(c).FillWidth().Height(panelHeaderHeight).Shrink(0).Items(ui.Center).Gap(6).PadX(8).Children(func() {
		if ui.Button(c, i18n.Shared(a.language(), "desktop.debug.exceptionInfo")).Outline().Clicked() {
			c.After(func() { a.requestExceptionInfo(p) })
		}
	})
	info := d.exception
	if info == nil {
		return
	}
	ui.Column(c).FillWidth().Gap(2).PadX(8).Children(func() {
		ui.Text(c, info.ExceptionID).FontSize(12).Weight(gfx.WeightMedium).Color(a.theme.Danger).Ellipsis()
		if info.Description != "" {
			ui.Wrap(c, info.Description).FontSize(12).Color(a.colors.Text)
		}
		if message := info.Details.Message; message != "" && message != info.Description {
			ui.Wrap(c, message).FontSize(12).Color(a.colors.Text)
		}
		for _, inner := range info.Details.InnerExceptions {
			ui.Text(c, "↳ "+strings.TrimSpace(inner.FullTypeName+" "+inner.Message)).FontSize(11.5).Color(a.colors.Subtle).Ellipsis()
		}
		if stack := strings.TrimSpace(info.Details.StackTrace); stack != "" {
			for _, line := range strings.Split(stack, "\n") {
				ui.Text(c, line).FontSize(11.5).Color(a.colors.Subtle).Mono().Ellipsis()
			}
		}
	})
}

// Preserve the exact message from stopped, including line breaks. The
// optional exceptionInfo class is displayed separately and never copied
// as part of the original message.
type debugRConditionDialog struct {
	open     bool
	stop     *core.DebugEvent
	message  ui.Field
	source   *debugRSourceReturn
	location string
	class    string
	pending  string
}

// An error in an external helper can select a project caller. Identify
// the displayed frame without claiming that its line raised the error.
func (a *App) debugRConditionSource(c ui.C, p *project, dialog *debugRConditionDialog) {
	d, source := &p.debug, dialog.source
	title := dialog.location
	color := a.colors.Accent
	ready := source.current()
	if !ready {
		color = a.colors.Subtle
	}
	ui.Row(c).FillWidth().Height(26).Shrink(0).Items(ui.Center).Children(func() {
		link := ui.Button(c.Part("source"), title).Small().Link().Tooltip(title).Disabled(!ready).MinWidth(0).Shrink(1)
		link.Children(func() {
			ui.Icon(c, icons.Locate).Size(14, 14).Color(color)
			debugSourceCaption(c, title, title, 460, color)
		})
		if link.Clicked() {
			c.After(func() {
				if d.conditionDialog != dialog || !dialog.open || dialog.stop != d.exceptionStop ||
					!d.showingRCondition() || !source.current() {
					return
				}
				dialog.open = false
				d.vars.takePending(dialog.pending)
				d.conditionDialog = nil
				source.run(surfaceButton)
			})
		}
	})
}

func (d *debugState) showingRCondition() bool {
	s := d.activeSession()
	return s != nil && s.adapterID == integrations.R.DebugAdapterID && d.state == "paused" &&
		d.showingException() && (d.exceptionStop.Description != "" || d.negotiatedArkConditionInfo())
}

func (a *App) debugRCondition(c ui.C, p *project) {
	d := &p.debug
	stop := d.exceptionStop
	title := i18n.Shared(a.language(), "desktop.science.debug.condition")
	ui.Row(c).FillWidth().Height(debugRowHeight).Shrink(0).Items(ui.Center).Gap(4).PadX(8).Children(func() {
		line, _, more := strings.Cut(strings.TrimSpace(stop.Description), "\n")
		if more {
			line += "…"
		} else if line == "" {
			line = title
		}
		ui.Text(c, line).Grow(1).MinWidth(0).Shrink(1).FontSize(a.theme.Metrics.FontSizeS).
			Color(a.colors.Warning).Ellipsis().EllipsisTooltip(true)
		if ui.Button(c.Part("show"), title).Ghost().Icon(icons.Info).IconOnly().Size(20, 20).Shrink(0).Tooltip(title).Clicked() {
			dialog := &debugRConditionDialog{open: true, stop: stop}
			dialog.message.ReadOnly = true
			dialog.message.SetText(stop.Description)
			dialog.message.Select(0, 0)
			d.conditionDialog = dialog
			if d.negotiatedArkConditionInfo() {
				c.After(func() { a.inspectArkCondition(p, dialog) })
			}
		}
	})
	dialog := d.conditionDialog
	if dialog == nil || dialog.stop != stop {
		return
	}
	lang := a.language()
	// The condition can arrive before its stack. Bind the link once,
	// when a verified project location first becomes available.
	if dialog.source == nil && d.vars.source == nil {
		if source := a.debugRReturnToSource(p); source != nil {
			frame := d.frames[d.vars.frame]
			if path, local := debugScriptRelative(p.root, frame.SourcePath); local {
				dialog.source = source
				dialog.location = i18n.SharedFormat(lang, "desktop.science.debug.conditionSource", map[string]string{
					"number":   strconv.Itoa(d.vars.frame + 1),
					"location": path + ":" + strconv.FormatInt(frame.Line, 10),
				})
			}
		}
	}
	spec := ui.ModalSpec{Width: 576}
	heading := title
	if dialog.class != "" {
		heading = i18n.SharedFormat(lang, "desktop.science.debug.conditionClass", map[string]string{"name": dialog.class})
		// The modal title is one unwrapped line next to the close button.
		// A long class fits in the wrapping description below it instead.
		m := a.theme.Metrics
		width := min(spec.Width, c.Bounds().Width-2*m.PadSurface) - 2*(m.PadSurface+m.GapItem) - m.ControlHeight
		if c.Canvas().TextWidthWeight(heading, m.FontSizeM+2, gfx.WeightMedium) > width {
			heading, spec.Description = title, dialog.class
		}
	}
	ui.Modal(c.Part("condition-dialog"), &dialog.open, heading, spec, func() {
		source := dialog.source != nil && p.trust.allowed()
		height := c.Bounds().Height - 160
		if source {
			height -= 38
		}
		ui.TextArea(c.Part("message"), &dialog.message, title, "").FillWidth().
			AutoGrow(14).MaxHeight(max(84, height))
		if source {
			a.debugRConditionSource(c.Part("location"), p, dialog)
		}
	}, func() {
		if ui.Button(c.Part("copy"), i18n.Shared(lang, "desktop.science.debug.copyMessage")).Icon(icons.Copy).Outline().Clicked() {
			c.After(func() { a.copyDebugRCondition(p, dialog) })
		}
		if ui.Button(c.Part("with-stack"), i18n.Shared(lang, "desktop.science.debug.copyWithStack")).
			Outline().Disabled(!d.currentRFrame() || !p.trust.allowed()).Clicked() {
			c.After(a.copyDebugRStack(p, dialog))
		}
		if ui.Button(c.Part("done"), i18n.Shared(lang, "ui.done")).Clicked() {
			dialog.open = false
		}
	})
	if !dialog.open {
		d.vars.takePending(dialog.pending)
		d.conditionDialog = nil
	}
}

func (a *App) copyDebugRCondition(p *project, dialog *debugRConditionDialog) {
	d := &p.debug
	if a.project != p || a.closingProject || d.state != "paused" || d.conditionDialog != dialog ||
		d.exceptionStop != dialog.stop || !d.showingException() {
		return
	}
	a.performed("debug.condition.copy", surfaceButton)
	_ = app.SetClipboardText(dialog.stop.Description)
}

// requestExceptionInfo asks the adapter for the exception the paused thread stopped on.
func (a *App) requestExceptionInfo(p *project) {
	if p == nil || p.debug.activeSession() == nil || p.debug.pausedThread == nil {
		return
	}
	thread := *p.debug.pausedThread
	a.inspectThreadException(p, thread, debugOperationHandlers{done: func(a *App, result core.DebugOperationResult) {
		if result.Kind != "exceptionInfo" || result.ExceptionInfo == nil {
			return
		}
		p.debug.exception = result.ExceptionInfo
	}})
}

func (a *App) inspectThreadException(p *project, thread int64, handlers debugOperationHandlers) string {
	return a.debugOperation(p, "exceptionInfo", func(ctx context.Context, session *debugSession, operationID string) (core.DebugUpdate, error) {
		return a.kernel.InspectDebug(ctx, core.DebugInspectRequest{
			SessionID: session.id, OperationID: operationID, Kind: "exceptionInfo", ThreadID: &thread,
		})
	}, handlers)
}
