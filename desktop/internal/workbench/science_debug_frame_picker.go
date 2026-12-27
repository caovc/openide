package workbench

import (
	"fmt"
	"strconv"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// Use the debugger's cached frame names and source revisions. The
// selected frame follows the picker, not necessarily the top of the stack.
func (a *App) debugConsoleFrameLocation(p *project, index int) string {
	d := &p.debug
	frame := d.frames[index]
	path := frame.SourcePath
	if path == "" {
		return ""
	}
	session := d.activeSession()
	if session.sourcePathEdited(p, path) {
		return i18n.Shared(a.language(), "desktop.debug.breakpoint.changed")
	}
	if frame.SourceReference != nil || len(path) > 4096 || session.ambiguousSource(path) != "" {
		return i18n.Shared(a.language(), "desktop.science.debug.noProjectSource")
	}
	file := d.frameShort[path]
	if file == "" {
		file = debugFileName(path)
	}
	file = debugExpressionPreview(file)
	if frame.Line > 0 {
		file += ":" + strconv.FormatInt(frame.Line, 10)
	}
	return file
}

func (a *App) canSwitchConsoleFrame(p *project, draft debugConsoleDraft) bool {
	return draft.session != nil && len(p.debug.frames) > 1 && a.consoleDebugFrame(p) &&
		!p.science.panels.search.open && !draft.editor.CompositionActive()
}

// Switch the inspection target only. Opening the frame's file would take
// focus from the draft, and evaluation is always a separate, explicit action.
func (a *App) switchConsoleFrame(p *project, shown debugConsoleDraft, index int, frameID int64) {
	current, _ := a.consoleDraftTarget(p)
	frames := p.debug.frames
	if current != shown || !a.canSwitchConsoleFrame(p, current) ||
		index < 0 || index >= len(frames) || frames[index].ID != frameID {
		return
	}
	v := &p.science.panels
	v.suggestions.close()
	if index != shown.frame {
		a.selectDebugFrame(p, index)
	}
	v.focusConsole = true
	a.invalidator.Invalidate()
}

func (a *App) debugConsoleFramePicker(c ui.C, p *project, draft debugConsoleDraft, caption bool) {
	lang := a.language()
	number := strconv.Itoa(draft.frame + 1)
	label := i18n.SharedFormat(lang, "desktop.science.debug.session.selectFrame", map[string]string{"number": number})
	hint := label + " · " + debugExpressionPreview(p.debug.frames[draft.frame].Name)
	if place := a.debugConsoleFrameLocation(p, draft.frame); place != "" {
		hint += " · " + place
	}
	enabled := a.canSwitchConsoleFrame(p, draft)
	color := a.colors.Subtle
	if enabled {
		color = a.colors.Text
	}
	key := fmt.Sprintf("picker/%s/%d/%d/%d/%d/%d", draft.session.id, draft.frameID, draft.selection, draft.serial, draft.generation, draft.trust)
	menuState := ui.State[struct {
		open   bool
		target debugConsoleDraft
	}](c, "frame-menu")
	box := ui.Row(c.Part("target")).Height(shellHideSize).PadX(5).Gap(3).Items(ui.Center).Shrink(0).Radius(a.theme.Metrics.RadiusItem()).
		HitWith(ui.ID(c.Key(key)), label, gfx.HitOptions{Role: gfx.RoleButton, Cursor: gfx.PointerCursorHand, Hint: hint}).
		Tooltip(hint).TooltipOn(ui.TooltipTop).Disabled(!enabled)
	a.chromeHover(box).Children(func() {
		if caption {
			ui.Text(c, i18n.SharedFormat(lang, "desktop.science.debug.session.frameButton", map[string]string{"number": number})).FontSize(a.theme.Metrics.FontSizeS).Color(color)
		} else if c.AtLeast(ui.Width(190)) {
			ui.Text(c, "#"+number).FontSize(a.theme.Metrics.FontSizeS).Color(color)
		}
		ui.Icon(c, icons.ChevronDown).Size(14, 14).Shrink(0).Color(color)
	})
	if enabled && box.Clicked() {
		menuState.open = !menuState.open
		menuState.target = draft
		p.science.panels.suggestions.close()
	}
	if !enabled || !menuState.open || menuState.target != draft {
		menuState.open = false
		menuState.target = debugConsoleDraft{}
		return
	}
	d := &p.debug
	ui.Menu(c.Part("stack"), box, &menuState.open, func(menu *ui.MenuItems) {
		menu.Above()
		menu.WidthRange(205, 390)
		for index, frame := range d.frames {
			title := i18n.SharedFormat(lang, "desktop.science.debug.session.frameButton", map[string]string{"number": strconv.Itoa(index + 1)}) + " · " + debugExpressionPreview(frame.Name)
			item := menu.Item(title).Chosen(index == draft.frame)
			if place := a.debugConsoleFrameLocation(p, index); place != "" {
				item = item.Description(place)
			}
			if item.Clicked() {
				c.After(func() { a.switchConsoleFrame(p, draft, index, frame.ID) })
			}
		}
	})
}
