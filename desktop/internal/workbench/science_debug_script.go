package workbench

import (
	"fmt"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// The script bar names the shared workspace explicitly. The title bar
// still launches an independent process for the current file.
type scienceScriptDebug struct {
	key, title, hint string
	enabled, paused  bool
	run              func(actionSurface)
}

func (a *App) scriptDebugAction(p *project, d *document) scienceScriptDebug {
	s := &p.science
	if a.selectedEditorDocument() != d || p.scienceProfile() != &integrations.R || s.active() != &integrations.R ||
		!p.trust.allowed() || !s.rStarted || s.client == nil || s.client.ArkDirectory() == "" {
		return scienceScriptDebug{}
	}
	if a.hasPausedRDebugger(p) && p.debug.activeSession() == s.debugging {
		action := a.pausedRDebuggerButton(p)
		frame := &p.debug.vars
		return scienceScriptDebug{
			key:   fmt.Sprintf("show-debug/%d/%d/%d/%d/%s", d.id, s.rGeneration, frame.selection, frame.sourceSerial, s.debugging.id),
			title: action.label, hint: action.hint, enabled: true, paused: true,
			run: func(actionSurface) {
				if a.selectedEditorDocument() == d {
					action.run()
				}
			},
		}
	}
	if p.debug.activeSession() != nil || p.debug.preparing || s.debugging != nil {
		return scienceScriptDebug{}
	}
	cmd := a.debugConsoleCommand(p, d)
	if cmd.id == "" {
		return scienceScriptDebug{}
	}
	hint := i18n.Shared(a.language(), "desktop.science.debug.session.hint")
	if !cmd.enabled {
		hint = i18n.Shared(a.language(), "desktop.science.busy")
		if s.client.ArkDebugFailed() {
			hint = i18n.Shared(a.language(), "desktop.science.debug.session.cleanup")
		}
	}
	revision := d.view.Revision()
	return scienceScriptDebug{
		key:   fmt.Sprintf("debug-current/%d/%d/%d/%d/%t/%s", d.id, revision, s.rGeneration, p.trust.revision, cmd.enabled, d.path),
		title: cmd.title, hint: hint, enabled: cmd.enabled,
		run: func(surface actionSurface) {
			if a.selectedEditorDocument() == d && d.view != nil && d.view.Revision() == revision {
				cmd.runFrom(surface)
			}
		},
	}
}

func (a *App) scriptDebugButton(c ui.C, p *project, action scienceScriptDebug) {
	color, text := a.colors.Success, a.colors.Text
	if action.paused {
		color = a.colors.Warning
	}
	if !action.enabled {
		color, text = a.colors.Subtle, a.colors.Subtle
	}
	box := ui.Row(c.Part("script-debug")).Height(24).Items(ui.Center).PadX(5).Gap(5).Shrink(0).Radius(a.theme.Metrics.RadiusItem()).
		HitWith(actionTargetID(c, "script-debug", scienceSessionTarget{p.science.client, action.key}), action.title, gfx.HitOptions{Role: gfx.RoleButton, Cursor: gfx.PointerCursorHand, Hint: action.hint}).
		Tooltip(action.hint).TooltipOn(ui.TooltipBottom).Disabled(!action.enabled)
	a.chromeHover(box).Children(func() {
		ui.Icon(c, icons.Bug).Size(14, 14).Shrink(0).Color(color)
		ui.Text(c, action.title).FontSize(a.theme.Metrics.FontSizeS).Color(text)
	})
	if action.enabled && box.Clicked() {
		c.After(func() { action.run(surfaceButton) })
	}
}
