package workbench

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/desktop/internal/shortcuts"
	"github.com/vivaui/viva/gfx"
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

func (a *App) scienceRChunkHint(part, title string) string {
	if chord := a.scienceRChunkKey(part); chord.Valid() {
		return i18n.SharedFormat(a.language(), "desktop.science.rExecution.actionKeys", map[string]string{
			"action": title, "keys": shortcuts.Keycaps(chord),
		})
	}
	return title
}

// A report may run in the ordinary console or a paired console that is
// currently parked. Neither a new chunk nor a replacement interpreter
// should receive a press that began on the previous target.
type scienceRChunkTarget struct {
	document, revision, anchor, caret int
	generation, trust, token          uint64
	path                              string
	mode                              rDocumentMode
	active                            *datasession.Client
	dedicated                         scienceSessionTarget
}

func scienceRChunkTargetFor(p *project, d *document) scienceRChunkTarget {
	s := &p.science
	target := scienceRChunkTarget{
		document: d.id, revision: d.view.Revision(), path: d.path, mode: d.rSessionMode,
		active: s.client, generation: s.rGeneration, trust: p.trust.revision,
	}
	target.anchor, target.caret = d.view.SelectionOffsets()
	if d.rChunks != nil {
		target.token = d.rChunks.token
	}
	if d.usesDedicatedR() {
		if rec := s.rDocumentRecord(d); rec != nil {
			target.dedicated = scienceSessionTarget{rec.rDocumentClient(s), rec.id}
		}
	}
	return target
}

func (a *App) scienceRChunksBar(c ui.C, p *project, d *document) {
	lang := a.language()
	v := d.rChunks
	display := v
	if !v.current(p, d) {
		if !v.belongs(p, d) || v.renderLog && len(v.history.items) == 0 {
			display = nil
		}
		v = nil
	} else {
		v.followChunkCursor(d, i18n.Shared(lang, "desktop.science.truncated"))
	}
	ready := !d.view.IsComposing() && !a.closingProject && !p.trust.asking && !p.science.sasFlowView.locked()
	rendering := v != nil && v.render != nil
	canRun := ready && !a.scienceRDocumentBusy(p, d) && !rendering
	target := scienceRChunkTargetFor(p, d)
	// A split editor can show a file outside the focused group. Restore
	// keyboard focus and verify the source selection after the click.
	focus := func(action func()) {
		if !d.hit.IsZero() {
			c.Canvas().RequestFocusOnce(d.hit)
		}
		c.After(func() {
			if a.project != p || a.closingProject || p.selectedDocument(d.group) != d || d.view == nil || d.view.IsComposing() || scienceRChunkTargetFor(p, d) != target {
				return
			}
			p.docs.group = d.group
			a.focusDocument(d.id)
			action()
		})
	}
	// A split editor can shrink to 160 px. Keep the run target, history,
	// interruption and navigation visible even at that width. The menu
	// reuses the same actions and focus checks as the full-size toolbar.
	var compact, narrow bool
	type menuAction struct {
		part, label string
		icon        gfx.Icon
		enabled     bool
		action      func()
	}
	type menuState struct {
		target  scienceRChunkTarget
		entries int
		open    bool
	}
	var more []menuAction
	button := func(part, label, hint string, icon gfx.Icon, showText, enabled bool, action func()) {
		if compact && (part == "insert" || part == "preview" || part == "inspect" || part == "clear") ||
			narrow && (part == "above" || part == "below" || part == "all") {
			more = append(more, menuAction{part, label, icon, enabled, action})
			return
		}
		hit := actionTargetID(c, "report/"+part, target)
		b := ui.Button(c.Part(part), label).Hit(hit, label).Small().Ghost().Icon(icon).Shrink(0).Disabled(!enabled).Tooltip(a.scienceRChunkHint(part, hint))
		if !showText {
			b = b.IconOnly().Size(24, 24)
		} else {
			b = b.Shrink(1).MinWidth(36)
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
	showMore := func() {
		// Never keep a menu open when switching sources or moving
		// actions to another row index at a resize breakpoint.
		state := ui.State[menuState](c, "chunk-more")
		if state.target != target || state.entries != len(more) {
			*state = menuState{target: target, entries: len(more)}
		}
		if len(more) > 0 {
			title := i18n.Shared(lang, "desktop.science.chunk.more")
			icon := icons.Ellipsis
			if !compact {
				title = i18n.Shared(lang, "desktop.science.render.document.formats")
				icon = icons.ChevronDown
			}
			anchor := ui.Button(c.Part("more"), title).Ghost().Small().Icon(icon).IconOnly().Size(24, 24).Shrink(0).Tooltip(title)
			if anchor.Clicked() {
				state.open = !state.open
			}
			if state.open {
				ui.Menu(c.Part("chunk-actions"), anchor, &state.open, func(menu *ui.MenuItems) {
					for _, entry := range more {
						item := menu.Item(entry.label).Icon(entry.icon).Disabled(!entry.enabled)
						if key := a.scienceRChunkKey(entry.part); key.Valid() {
							item = item.Keys(key.Modifiers, key.Name())
						}
						if item.Clicked() {
							focus(func() {
								a.performed("science.chunk."+entry.part, surfaceMenu)
								entry.action()
							})
						}
					}
				})
			}
		}
	}
	ui.Container(c).FillWidth().MinWidth(0).Shrink(0).Clip().Children(func() {
		compact, narrow = !c.AtLeast(ui.Width(380)), !c.AtLeast(ui.Width(250))
		ui.Row(c.Part("actions")).FillWidth().Height(30).Items(ui.Center).Gap(3).PadX(5).Children(func() {
			current := i18n.Shared(lang, "desktop.science.chunk.current")
			button("run", current, current, icons.Play, c.AtLeast(ui.Width(355)), canRun, func() {
				a.startScienceRChunks(p, d, "chunkSource")
			})
			above := i18n.Shared(lang, "desktop.science.chunk.above")
			directions := c.AtLeast(ui.Width(750))
			button("above", above, above, icons.ArrowUp, directions, canRun, func() {
				a.startScienceRChunks(p, d, "chunksAbove")
			})
			below := i18n.Shared(lang, "desktop.science.chunkBelow.run")
			button("below", below, i18n.Shared(lang, "desktop.science.chunkBelow.hint"), icons.ArrowDown, directions, canRun, func() {
				a.startScienceRChunks(p, d, "chunksBelow")
			})
			all := i18n.Shared(lang, "desktop.science.chunkAll.run")
			button("all", all, i18n.Shared(lang, "desktop.science.chunkAll.hint"),
				icons.ListVideo, c.AtLeast(ui.Width(1430)), canRun, func() {
					a.startScienceRChunks(p, d, "chunksAll")
				})
			if !compact {
				ui.Row(c).Size(1, 14).Shrink(0).Background(a.colors.Line)
			}
			insert := i18n.Shared(lang, "desktop.science.chunk.insert")
			// On a failed run, prioritize the error location over the
			// insertion caption.
			showInsert := c.AtLeast(ui.Width(1105)) && (v == nil || v.errorLine == 0 || c.AtLeast(ui.Width(1225)))
			button("insert", insert, insert, icons.Plus, showInsert, ready, func() {
				a.insertScienceRChunk(p, d)
			})
			showPreview := c.AtLeast(ui.Width(990)) && (v == nil || v.errorLine == 0 || c.AtLeast(ui.Width(1110)))
			button("preview", i18n.Shared(lang, "desktop.science.render.preview"), i18n.Shared(lang, "desktop.science.render.hint"),
				icons.FileOutput, showPreview, canRun && p.science.render == nil, func() {
					a.startScienceRChunks(p, d, "previewHTML")
				})
			canRender := canRun && p.science.render == nil
			more = append(more,
				menuAction{"word", i18n.Shared(lang, "desktop.science.render.document.word"), icons.FileText, canRender, func() { a.startScienceRChunks(p, d, "renderWord") }},
				menuAction{"pdf", i18n.Shared(lang, "desktop.science.render.document.pdf"), icons.FileOutput, canRender, func() { a.startScienceRChunks(p, d, "renderPDF") }},
			)
			// Keep the format dropdown adjacent to HTML preview. At compact widths
			// all three formats share the overflow menu at the end of the toolbar.
			if !compact {
				showMore()
			}
			ui.Spacer(c)
			a.scienceRDocumentSessionPicker(c.Key("session"), p, d)
			if v != nil && v.run != nil && v.ownsActive(p, d) && p.science.busy && p.science.interrupt != nil {
				interrupt := p.science.interrupt
				stop := i18n.Shared(lang, "desktop.science.interrupt")
				hit := actionTargetID(c, "report-interrupt", interrupt)
				if a.runToolIconWithHint(c.Part("stop"), hit, stop, stop, icons.Square, a.theme.Danger, false, p.science.interrupting,
					gfx.HitOptions{Role: gfx.RoleButton, Disabled: p.science.interrupting}) {
					c.After(func() { a.interruptScience(p, interrupt, surfaceButton) })
				}
			}
			if v != nil && v.errorLine > 0 {
				jump := i18n.Shared(lang, "desktop.science.chunk.jump")
				button("jump", jump, jump, icons.CircleAlert, c.AtLeast(ui.Width(645)), ready, func() {
					if v == d.rChunks && v.current(p, d) && v.errorLine > 0 {
						at := d.view.TextSnapshot().LineStart(v.errorLine - 1)
						d.view.SetSelection(at, at)
						if v.renderLog {
							v.history.cursor = v.errorLine
						}
					}
				})
			}
			inspect := i18n.Shared(lang, "desktop.science.chunk.inspect")
			showDetails := c.AtLeast(ui.Width(1280)) && (v == nil || v.errorLine == 0 || c.AtLeast(ui.Width(1400)))
			button("inspect", inspect, i18n.Shared(lang, "desktop.science.chunk.inspectHint"), icons.Info, showDetails, canRun, func() {
				a.startScienceRChunks(p, d, "renderEngine")
			})
			if !narrow || display == nil || display.run == nil {
				a.scienceRChunkHistoryMenu(c.Key("outputs"), p, d, display, focus)
			}
			clearOutput := i18n.Shared(lang, "desktop.science.chunk.clear")
			canClear := display != nil && (display.result != "" || len(display.history.items) != 0) && display.run == nil && display.render == nil
			button("clear", clearOutput, clearOutput, icons.Trash2, false, canClear, func() {
				if display == d.rChunks && display.belongs(p, d) && display.run == nil && display.render == nil {
					display.clear()
				}
			})
			if compact {
				showMore()
			}
		})
		readyToSave := v != nil && v.preview != nil && (slices.Contains(p.science.renderPaths, v.preview.path) || slices.Contains(p.science.reportPaths, v.preview.path))
		if rendering || readyToSave {
			ui.Row(c.Part("render")).FillWidth().Height(28).Items(ui.Center).Gap(6).PadX(8).Children(func() {
				if rendering {
					job := v.render
					ui.Text(c, job.format.status(lang, true)).Color(a.colors.Subtle).
						FontSize(a.theme.Metrics.FontSizeS).Grow(1).MinWidth(0).Ellipsis()
					stop := i18n.Shared(lang, "desktop.science.render.stop")
					hit := actionTargetID(c, "report-stop-render", job)
					if a.runToolIconWithHint(c.Part("stop-render"), hit, stop, stop, icons.Square, a.theme.Danger, false, job.stopped,
						gfx.HitOptions{Role: gfx.RoleButton, Disabled: job.stopped}) {
						c.After(func() {
							if a.project != p || d.rChunks != v || v.render != job || job.stopped {
								return
							}
							a.performed("science.render.stop", surfaceButton)
							job.stop()
						})
					}
				} else {
					ui.Text(c, v.preview.format.status(lang, false)).Color(a.colors.Success).
						FontSize(a.theme.Metrics.FontSizeS).Grow(1).MinWidth(0).Ellipsis()
					if v.renderLog && v.result != "" {
						log := i18n.Shared(lang, "desktop.science.render.log")
						button("log", log, log, icons.ScrollText, false, ready, func() { v.logOpen = !v.logOpen })
					}
					save := v.preview.format.saveLabel(lang)
					button("save", save, save, icons.Save, c.AtLeast(ui.Width(365)), ready && !v.savingPreview, func() {
						a.saveScienceRPreview(p, d, v)
					})
				}
			})
		}
		if v != nil && v.engine != nil {
			ui.Row(c.Part("engine")).FillWidth().Height(26).Items(ui.Center).Gap(6).PadX(8).Children(func() {
				color := a.colors.Subtle
				if v.engine.Engine == "" {
					color = a.colors.Warning
				}
				info := *v.engine
				if rendering {
					info.Format = v.render.format.name()
				} else if readyToSave {
					info.Format = v.preview.format.name()
				}
				ui.Text(c, scienceRChunkEngine(lang, &info)).Color(color).FontSize(a.theme.Metrics.FontSizeS).
					Grow(1).MinWidth(0).Ellipsis().EllipsisTooltip(true)
				if a.runToolButton(c.Part("hide"), i18n.Shared(lang, "ui.done"), icons.X, a.colors.Subtle, false) {
					c.After(func() {
						a.performed("science.chunk.hide", surfaceButton)
						v.engine = nil
					})
				}
			})
		}
		if display != nil && !display.renderLog && display.result != "" {
			active := func() bool { return d.rChunks == display && display.ownsActive(p, d) && p.trust.allowed() }
			label := i18n.Shared(lang, "desktop.science.chunk.output")
			if record, ok := display.selectedRecord(); ok {
				label = scienceRChunkTitle(lang, record.line, record.label)
				if record.widget.owner != nil && v != nil && !v.folded {
					widget, line := record.widget, record.line
					a.cellWidgetBar(c, p, d, widget, i18n.Shared(lang, "desktop.science.chunkInline.widget"), button, func() bool {
						if d.rChunks != v || !v.current(p, d) || v.run != nil || v.render != nil || v.folded {
							return false
						}
						selected, ok := v.selectedRecord()
						return ok && selected.line == line && selected.widget == widget
					})
				}
			}
			if display.owner != nil {
				rec := p.science.activeRRecord()
				if display.owner != p.science.client {
					rec = p.science.parkedByClient(display.owner)
				}
				if rec != nil {
					name := rec.name
					if name == "" {
						name = i18n.SharedFormat(lang, "desktop.science.session.name", map[string]string{"index": "1"})
					}
					label += " · " + name
				}
			}
			a.drawScienceCellOutput(c, p, &display.scienceCellOutput, label, v == nil, active, button)
		} else if v != nil && v.renderLog && v.logOpen && v.result != "" {
			ui.Column(c.Part("result")).FillWidth().Height(132).Shrink(0).Clip().Background(a.colors.Panel).Children(func() {
				label := i18n.Shared(lang, "desktop.science.render.log")
				a.scienceOutput(c, p, &v.output, v.result, "", label, "")
			})
		}
		ui.Row(c).FillWidth().Height(1).Shrink(0).Background(a.colors.Line)
	})
}
