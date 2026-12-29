package workbench

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func (a *App) scienceGridFindButton(c ui.C, g *scienceGrid) {
	lang := a.language()
	disabled := g.findDisabled()
	label := i18n.Shared(lang, "desktop.science.grid.find.toggle")
	hint := i18n.Shared(lang, "desktop.science.grid.find.hint")
	if _, clicked := a.iconButtonWithTooltip(c, label, hint, icons.Search, g.find.open, disabled); clicked {
		g.toggleFind()
	}
	if g.find.restoreFocus {
		g.find.restoreFocus = false
		if !disabled && (!g.inspecting || g.viewport >= 580) {
			g.focusLoadedRow(c.Canvas(), g.currentRow())
		}
	}
}

func (g *scienceGrid) findKey(event gfx.KeyEvent) gfx.EventResult {
	f := &g.find
	if event.Release || !f.open || f.gridFindSession == nil || f.page != g.page || g.stale {
		return gfx.EventResult{}
	}
	if editor := f.field.GetEditor(); editor != nil && editor.CompositionActive() {
		return gfx.EventResult{}
	}
	switch {
	case event.Key == gfx.KeyEscape && event.Modifiers == 0:
		g.toggleFind()
	case event.Key == gfx.KeyEnter && event.Modifiers == ui.Alt:
		// This handler belongs only to the Find field. The editor's
		// intention action and the terminal keep their own Alt+Enter.
		g.selectFindColumn()
	case (event.Key == gfx.KeyEnter || event.Key == gfx.KeyF3) && event.Modifiers == ui.Shift, event.Key == gfx.KeyUp && event.Modifiers == 0:
		g.moveFind(true)
	case (event.Key == gfx.KeyEnter || event.Key == gfx.KeyDown || event.Key == gfx.KeyF3) && event.Modifiers == 0:
		g.moveFind(false)
	default:
		return gfx.EventResult{}
	}
	return gfx.EventResult{Handled: true, Repaint: true}
}

func (a *App) scienceGridFindBar(c ui.C, g *scienceGrid) {
	f, lang := &g.find, a.language()
	if !f.open || f.gridFindSession == nil || f.page != g.page || g.stale {
		return
	}
	ui.Container(c).FillWidth().Shrink(0).MinWidth(0).Background(a.colors.Panel).Children(func() {
		id := ui.ID(c.Part("find-cell"))
		withNames := f.hasRowNames() || f.options.rowNames
		extra := float32(0)
		if withNames {
			extra = 30
		}
		stacked := !c.AtLeast(ui.Width(520 + extra))
		compact := !c.AtLeast(ui.Width(240 + extra))
		if f.startHint == "" || f.lang != lang {
			f.labels(lang)
		}
		scope := func() string {
			if f.options.rowNames {
				if !f.hasRowNames() {
					return i18n.Shared(lang, "desktop.science.grid.find.namesUnavailable")
				}
				return i18n.Shared(lang, "desktop.science.grid.find.namesScope")
			}
			if f.options.columnOnly {
				return f.startScope
			}
			return i18n.Shared(lang, "desktop.science.grid.find.scope")
		}
		scopes := func() {
			if withNames {
				label := i18n.Shared(lang, "desktop.science.grid.find.rowNames")
				hint := i18n.Shared(lang, "desktop.science.grid.find.namesHint")
				button := ui.Toggle(c.Part("row-names"), &f.options.rowNames, label).Small().Size(26, shellHideSize).Shrink(0).Pad(0).
					Tooltip(hint).Disabled(len(f.page.Columns) == 0)
				if button.Changed() {
					f.options.columnOnly = false
					c.Canvas().RequestFocusOnce(id)
				}
				if f.options.rowNames {
					button = button.Background(a.colors.Selection).Border(1, a.colors.Accent)
				}
				button.Children(func() { ui.Icon(c, icons.Tag).Size(14, 14) })
			}
			if len(f.page.Columns) == 0 {
				return
			}
			label := i18n.Shared(lang, "desktop.science.grid.find.startOnly")
			// Row names have no column restriction. Leave the shortcut and its
			// tooltip available without showing a competing column number.
			showMark := !f.options.rowNames && f.startMark != ""
			width := float32(26)
			if showMark {
				width = max(width, float32(len(f.startMark)*8+8))
			}
			button := ui.Toggle(c.Part("start-column"), &f.options.columnOnly, label).Small().Size(width, shellHideSize).Shrink(0).Pad(0).Tooltip(f.startHint).Disabled(f.startColumn == 0 && f.outside == nil)
			if button.Changed() {
				f.options.rowNames = false
				c.Canvas().RequestFocusOnce(id)
			}
			if f.options.columnOnly {
				button = button.Background(a.colors.Selection).Border(1, a.colors.Accent)
			}
			button.Children(func() {
				if !showMark {
					ui.Icon(c, icons.Columns2).Size(14, 14)
				} else {
					caption := ui.Text(c, f.startMark).Mono().FontSize(a.theme.Metrics.FontSizeS)
					if f.options.columnOnly {
						caption.Bold()
					}
				}
			})
		}
		field := func() {
			label := i18n.Shared(lang, "desktop.science.grid.find.input")
			if f.options.rowNames {
				label = i18n.Shared(lang, "desktop.science.grid.find.nameInput")
			}
			entry := ui.TextField(c, f.field, label, label, ui.WithID(id)).MinWidth(0).Grow(1).Basis(0).
				Tooltip(i18n.Shared(lang, "desktop.science.grid.find.scopeHint")).OnKey(g.findKey)
			if f.options.rowNames {
				entry.Tooltip(i18n.Shared(lang, "desktop.science.grid.find.namesHint"))
			} else if f.options.columnOnly {
				entry.Tooltip(f.startHint)
			}
			if f.field.Text() != "" && entry.Action(icons.X, i18n.Shared(lang, "desktop.science.grid.find.clear")).ActionClicked() {
				f.field.SetText("")
				f.focus = true
			}
			if f.focus {
				c.Canvas().RequestFocusOnce(id)
				f.focus = false
			}
		}
		modes := func() {
			toggle := func(part, label, mark, hint string, enabled *bool) {
				button := ui.Toggle(c.Part(part), enabled, label).Small().Size(26, shellHideSize).Shrink(0).Pad(0).Tooltip(hint)
				if button.Changed() {
					c.Canvas().RequestFocusOnce(id)
				}
				if *enabled {
					button = button.Background(a.colors.Selection).Border(1, a.colors.Accent)
				}
				button.Children(func() {
					text := ui.Text(c, mark).Mono().FontSize(a.theme.Metrics.FontSizeM)
					if *enabled {
						text.Bold()
					}
				})
			}
			caseLabel := i18n.Shared(lang, "desktop.editorFind.case")
			wholeLabel := i18n.Shared(lang, "desktop.science.grid.find.whole")
			if f.options.rowNames {
				wholeLabel = i18n.Shared(lang, "desktop.science.grid.find.namesWhole")
			}
			regexHint := i18n.SharedFormat(lang, "desktop.science.grid.find.regexHint", map[string]string{"seconds": strconv.Itoa(int(gridFindTimeout / time.Second))})
			toggle("match-case", caseLabel, i18n.Shared(lang, "desktop.science.grid.find.caseMark"), caseLabel, &f.options.matchCase)
			toggle("whole-cell", wholeLabel, i18n.Shared(lang, "desktop.science.grid.find.cellMark"), wholeLabel, &f.options.whole)
			toggle("regex", i18n.Shared(lang, "desktop.editorFind.regex"), i18n.Shared(lang, "desktop.science.grid.find.regexMark"), regexHint, &f.options.regex)
			if !compact {
				scopes()
			}
			g.updateFind()
			if f.pending {
				ui.Effect(c, f.effect, f.key)
				if result, err, ready := f.effect.Take(); ready {
					if err != nil {
						if !errors.Is(err, context.Canceled) {
							a.operationFailed("grid_find", err)
							result.problem.timeout = true
						}
					}
					g.applyGridFind(result)
					c.Canvas().RequestFrame()
				}
			}
		}
		count := func() {
			if f.count == "" {
				return
			}
			color := a.colors.Text
			if f.total == 0 && !f.pending {
				color = a.colors.Warning
			}
			status := ui.Text(c, f.count).Color(color).FontSize(a.theme.Metrics.FontSizeS).MinWidth(0).MaxWidth(108).Shrink(1).Ellipsis().EllipsisTooltip(true)
			description := scope()
			if f.outside != nil && f.options.columnOnly {
				description = f.startHint
				if c.AtLeast(ui.Width(160)) {
					status.Shrink(0)
				}
			}
			status.HitWith(ui.ID(c.Part("result-count")), f.count, gfx.HitOptions{Role: gfx.RoleStatus, SkipFocus: true, Live: gfx.LivePolite, Value: f.location, Description: description})
		}
		controls := func() {
			if f.location == "" || c.AtLeast(ui.Width(820)) {
				ui.Text(c, scope()).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).
					Shrink(1).MinWidth(0).Ellipsis().EllipsisTooltip(true)
			}
			if f.location != "" {
				location := f.location
				if !c.AtLeast(ui.Width(600)) {
					location = f.compactLocation
				}
				if c.AtLeast(ui.Width(820)) {
					ui.Divider(c).Height(14)
				}
				ui.Text(c, location).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).MinWidth(0).Shrink(1).Ellipsis().EllipsisTooltip(true).OverflowTooltip(f.location)
				if !stacked {
					ui.Divider(c).Height(14)
				}
			}
			if stacked {
				ui.Spacer(c)
			}
			if !compact {
				count()
			}
			if _, clicked := a.toolIconButton(c.Part("previous"), i18n.Shared(lang, "desktop.science.grid.find.previous"), icons.ChevronUp, false, f.total == 0); clicked {
				g.moveFind(true)
				c.Canvas().RequestFocusOnce(id)
			}
			if _, clicked := a.toolIconButton(c.Part("next"), i18n.Shared(lang, "desktop.science.grid.find.next"), icons.ChevronDown, false, f.total == 0); clicked {
				g.moveFind(false)
				c.Canvas().RequestFocusOnce(id)
			}
			label := i18n.Shared(lang, "desktop.science.grid.find.selectColumn")
			if f.options.rowNames {
				label = i18n.Shared(lang, "desktop.science.grid.find.selectRows")
			}
			hint := f.selectionHint
			if hint == "" {
				hint = label
			}
			if _, clicked := a.iconButtonWithTooltip(c.Part("select-column"), label, hint, icons.ListChecks, false, !g.canSelectFindColumn()); clicked {
				g.selectFindColumn()
				return
			}
			if _, clicked := a.toolIconButton(c.Part("close"), i18n.Shared(lang, "desktop.science.grid.find.close"), icons.X, false, false); clicked {
				g.toggleFind()
			}
		}
		line := func() ui.Box {
			return ui.Row(c).FillWidth().Height(logToolbarHeight).PadX(6).Gap(4).Items(ui.Center).Shrink(0)
		}
		switch {
		case compact:
			line().Children(func() { field(); scopes() })
			line().Height(shellHideSize + 3).Children(func() { modes(); ui.Spacer(c); count() })
			navigation := line().Height(shellHideSize + 3).Justify(ui.End)
			if !c.AtLeast(ui.Width(190)) {
				// Retain both coordinates without shrinking any click target.
				navigation.Gap(0).PadX(4)
			}
			navigation.Children(controls)
		case stacked:
			line().Children(func() { field(); modes() })
			line().Height(shellHideSize + 3).Justify(ui.End).Children(controls)
		default:
			line().Children(func() { field(); modes(); controls() })
		}
		if f.open && f.field.Invalid {
			message := f.problem.label(lang)
			ui.Wrap(c.Part("find-validation"), message).FillWidth().PadX(8).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Deleted).
				HitWith(ui.ID(c.Part("validation-status")), message, gfx.HitOptions{Role: gfx.RoleStatus, SkipFocus: true, Live: gfx.LivePolite})
		}
	})
}
