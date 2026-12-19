package workbench

import (
	"path/filepath"
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/desktop/internal/shortcuts"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"
	"github.com/vivaui/viva/ui"
)

func scienceRChunkEngine(lang i18n.Language, info *datasession.RenderEngine) string {
	format := info.Format
	if format == "" {
		format = i18n.Shared(lang, "desktop.science.chunk.default")
	}
	engine := info.Engine
	switch engine {
	case "quarto":
		engine = "Quarto"
	case "":
		details := format + " · " + info.Path + " · "
		if strings.EqualFold(filepath.Ext(info.Path), ".qmd") {
			return details + i18n.Shared(lang, "desktop.science.chunk.missingQmd")
		}
		return details + i18n.Shared(lang, "desktop.science.chunk.missingRmd")
	}
	return engine + " · " + format + " · " + info.Path
}

func (a *App) scienceRChunksBar(c ui.C, p *project, d *document) {
	lang := a.language()
	v := d.rChunks
	if !v.current(p, d) {
		v = nil
	}
	ready := !d.view.IsComposing() && !a.closingProject && !p.trust.asking && !p.science.sasFlowView.locked()
	canRun := ready && !p.science.busy
	withKeys := func(label string, chord keymap.Chord) string {
		return i18n.SharedFormat(lang, "desktop.science.rExecution.actionKeys", map[string]string{
			"action": label, "keys": shortcuts.Keycaps(chord),
		})
	}
	// A split editor can show a file outside the focused group. Restore
	// keyboard focus and verify the source selection after the click.
	focus := func(action func()) {
		anchor, caret := d.view.SelectionOffsets()
		revision := d.view.Revision()
		if !d.hit.IsZero() {
			c.Canvas().RequestFocusOnce(d.hit)
		}
		c.After(func() {
			if a.project != p || p.selectedDocument(d.group) != d || d.view == nil || d.view.Revision() != revision {
				return
			}
			left, right := d.view.SelectionOffsets()
			if left != anchor || right != caret {
				return
			}
			p.docs.group = d.group
			a.focusDocument(d.id)
			action()
		})
	}
	button := func(part, label, hint string, icon gfx.Icon, showText, enabled bool, action func()) {
		b := ui.Button(c.Part(part), label).Small().Ghost().Icon(icon).Shrink(0).Disabled(!enabled).Tooltip(hint)
		if !showText {
			b = b.IconOnly().Size(24, 24)
		}
		if enabled {
			switch part {
			case "run":
				b = b.Color(a.colors.Success)
			case "jump":
				b = b.Color(a.theme.Danger)
			}
		}
		if b.Clicked() && enabled {
			focus(func() {
				a.performed("science.chunk."+part, surfaceButton)
				action()
			})
		}
	}
	ui.Container(c).FillWidth().MinWidth(0).Shrink(0).Clip().Children(func() {
		ui.Row(c.Part("actions")).FillWidth().Height(30).Items(ui.Center).Gap(3).PadX(5).Children(func() {
			current := i18n.Shared(lang, "desktop.science.chunk.current")
			playKeys := keymap.Chord{Modifiers: keymap.Primary | gfx.ModifierShift, Key: gfx.KeyEnter}
			button("run", current, withKeys(current, playKeys), icons.Play, c.AtLeast(ui.Width(310)), canRun, func() {
				a.startScienceRChunks(p, d, "chunkSource")
			})
			above := i18n.Shared(lang, "desktop.science.chunk.above")
			button("above", above, above, icons.ArrowUp, c.AtLeast(ui.Width(470)), canRun, func() {
				a.startScienceRChunks(p, d, "chunksAbove")
			})
			ui.Row(c).Size(1, 14).Shrink(0).Background(a.colors.Line)
			insert := i18n.Shared(lang, "desktop.science.chunk.insert")
			insertKeys := keymap.Chord{Modifiers: keymap.Primary | gfx.ModifierAlt, Char: 'i'}
			// On a failed run, prioritize the error location over the
			// insertion caption. Keep the insert icon available at all sizes.
			showInsert := c.AtLeast(ui.Width(620)) && (v == nil || v.errorLine == 0 || c.AtLeast(ui.Width(920)))
			button("insert", insert, withKeys(insert, insertKeys), icons.Plus, showInsert, ready, func() {
				a.insertScienceRChunk(p, d)
			})
			ui.Spacer(c)
			if v != nil && v.run != nil && p.science.busy && p.science.interrupt != nil {
				interrupt := p.science.interrupt
				if a.runToolButton(c.Part("stop"), i18n.Shared(lang, "desktop.science.interrupt"), icons.Square, a.theme.Danger, p.science.interrupting) {
					c.After(func() { a.interruptScience(p, interrupt, surfaceButton) })
				}
			}
			if v != nil && v.errorLine > 0 {
				jump := i18n.Shared(lang, "desktop.science.chunk.jump")
				button("jump", jump, jump, icons.CircleAlert, c.AtLeast(ui.Width(620)), ready, func() {
					if v == d.rChunks && v.current(p, d) && v.errorLine > 0 {
						at := d.view.TextSnapshot().LineStart(v.errorLine - 1)
						d.view.SetSelection(at, at)
					}
				})
			}
			inspect := i18n.Shared(lang, "desktop.science.chunk.inspect")
			button("inspect", inspect, i18n.Shared(lang, "desktop.science.chunk.inspectHint"), icons.Info, c.AtLeast(ui.Width(760)), canRun, func() {
				a.startScienceRChunks(p, d, "renderEngine")
			})
			clearOutput := i18n.Shared(lang, "desktop.science.chunk.clear")
			button("clear", clearOutput, clearOutput, icons.Trash2, false, v != nil && v.result != "" && v.run == nil, func() {
				if v == d.rChunks {
					v.clear()
				}
			})
		})
		if v != nil && v.engine != nil {
			ui.Row(c.Part("engine")).FillWidth().Height(26).Items(ui.Center).Gap(6).PadX(8).Children(func() {
				color := a.colors.Subtle
				if v.engine.Engine == "" {
					color = a.colors.Warning
				}
				ui.Text(c, scienceRChunkEngine(lang, v.engine)).Color(color).FontSize(a.theme.Metrics.FontSizeS).
					Grow(1).MinWidth(0).Ellipsis().EllipsisTooltip(true)
				if a.runToolButton(c.Part("hide"), i18n.Shared(lang, "ui.done"), icons.X, a.colors.Subtle, false) {
					c.After(func() {
						a.performed("science.chunk.hide", surfaceButton)
						v.engine = nil
					})
				}
			})
		}
		if v != nil && v.result != "" {
			ui.Column(c.Part("result")).FillWidth().Height(90).Shrink(0).Clip().Background(a.colors.Panel).Children(func() {
				label := i18n.Shared(lang, "desktop.science.chunk.output")
				a.scienceOutput(c, p, &v.output, v.result, "", label, "")
			})
		}
		ui.Row(c).FillWidth().Height(1).Shrink(0).Background(a.colors.Line)
	})
}
