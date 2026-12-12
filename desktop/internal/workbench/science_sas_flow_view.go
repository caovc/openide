package workbench

import (
	"strconv"
	"strings"

	"github.com/1lck/Lithe-IDEA/desktop/internal/i18n"
	"github.com/1lck/Lithe-IDEA/desktop/internal/icons"
	"github.com/caovc/openide/integrations/sasflow"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func (a *App) drawSASFlow(c ui.C, p *project) {
	v, lang := &p.science.sasFlowView, a.language()
	n := len(v.steps)
	locked := v.locked()
	ui.Column(c.Part("sas-flow")).Fill().Background(a.colors.Editor).Children(func() {
		ui.Row(c.Part("files")).FillWidth().Height(logToolbarHeight).Shrink(0).Items(ui.Center).PadX(6).Gap(2).Children(func() {
			name := v.name
			if name == "" {
				name = i18n.Shared(lang, "desktop.sasFlow.untitled")
			}
			if v.dirty {
				name = i18n.SharedFormat(lang, "desktop.sasFlow.modified", map[string]string{"name": name})
			}
			ui.Text(c, name).Grow(1).MinWidth(0).Ellipsis().PadX(4)
			if _, ok := a.toolIconButton(c.Part("new"), i18n.Shared(lang, "desktop.sasFlow.new"), icons.File, false, locked); ok {
				c.After(func() { a.replaceSASFlow(p, "", nil) })
			}
			if _, ok := a.toolIconButton(c.Part("open"), i18n.Shared(lang, "desktop.sasFlow.open"), icons.FolderOpen, false, locked); ok {
				c.After(func() { a.openSASFlow(p) })
			}
			if _, ok := a.toolIconButton(c.Part("save"), i18n.Shared(lang, "desktop.sasFlow.save"), icons.Download, false, locked); ok {
				c.After(func() { a.saveSASFlow(p) })
			}
			ui.Column(c.Part("rule")).Width(1).Height(14).Background(a.colors.Line).Shrink(0).Margin(4)
			if _, ok := a.toolIconButton(c.Part("add"), i18n.Shared(lang, "desktop.sasFlow.add"), icons.Plus, false, locked || n >= sasflow.MaxSteps); ok {
				c.After(func() { v.edit(n) })
			}
			if ui.Button(c.Part("all"), i18n.Shared(lang, "desktop.sasFlow.all")).Icon(icons.Play).Small().Ghost().Shrink(0).Disabled(locked || n == 0 || p.science.busy).Clicked() {
				c.After(func() { a.runSASFlow(p, 0, n) })
			}
			if _, ok := a.toolIconButton(c.Part("stop"), i18n.Shared(lang, "desktop.sasFlow.stop"), icons.Square, false, v.run.Token == "" || v.run.Stopping); ok {
				c.After(func() { v.run.Stop() })
			}
		})
		ui.Divider(c)
		if n == 0 {
			ui.Column(c.Part("empty")).FillWidth().Grow(1).Center().Gap(8).PadX(18).Children(func() {
				ui.Icon(c, icons.ListChecks).Size(24, 24).Color(a.colors.Subtle)
				ui.Paragraph(c, i18n.Shared(lang, "desktop.sasFlow.empty"), 3).FillWidth().TextCenter().Color(a.colors.Subtle)
				if ui.Button(c.Part("create"), i18n.Shared(lang, "desktop.sasFlow.add")).Outline().Icon(icons.Plus).Disabled(locked).Clicked() {
					c.After(func() { v.edit(0) })
				}
			})
		} else {
			v.list.Label = func(i int) string { return v.steps[i].Title }
			ui.List(c.Part("steps"), &v.list, n, func(row ui.ListRow) {
				a.sasFlowRow(row, v)
			}).Scrollbars().Label(i18n.Shared(lang, "desktop.sasFlow.title")).FillWidth().Grow(1).MinHeight(0)
			// List.Select clamps to the previous frame's length. Reconcile after
			// declaration so a newly appended step is immediately selectable.
			if v.list.Changed() && v.list.Selected() >= 0 {
				v.selected = v.list.Selected()
			} else if v.list.Selected() != v.selected {
				v.list.Select(v.selected)
			}
			if i, ok := v.list.Submitted(); ok && !locked {
				c.After(func() { v.edit(i) })
			}
			ui.Divider(c)
			a.sasFlowControls(c, p)
		}
	})
	if v.editor != nil {
		a.sasFlowEditor(c.Part("step-editor"), v)
	}
}

func (a *App) sasFlowControls(c ui.C, p *project) {
	v, lang := &p.science.sasFlowView, a.language()
	i, n := v.selected, len(v.steps)
	locked := v.locked() || i < 0 || i >= n
	if v.run.Stopping || v.name != "" && v.run.Token == "" && v.run.Status(i) == sasflow.Ready {
		hint := i18n.Shared(lang, "desktop.sasFlow.review")
		if v.run.Stopping {
			hint = i18n.Shared(lang, "desktop.sasFlow.stopping")
		}
		ui.Text(c, hint).Color(a.colors.Subtle).FontSize(a.theme.Metrics.FontSizeS).FillWidth().Ellipsis().PadX(8).PadY(3).Shrink(0)
	}
	ui.Row(c).FillWidth().Height(logToolbarHeight).Shrink(0).Items(ui.Center).Gap(2).PadX(6).Children(func() {
		if _, ok := a.toolIconButton(c.Part("edit"), i18n.Shared(lang, "desktop.sasFlow.edit"), icons.Pencil, false, locked); ok {
			c.After(func() { v.edit(i) })
		}
		if _, ok := a.toolIconButton(c.Part("up"), i18n.Shared(lang, "desktop.sasFlow.up"), icons.ArrowUp, false, locked || i == 0); ok {
			c.After(func() { v.move(i, -1) })
		}
		if _, ok := a.toolIconButton(c.Part("down"), i18n.Shared(lang, "desktop.sasFlow.down"), icons.ArrowDown, false, locked || i == n-1); ok {
			c.After(func() { v.move(i, 1) })
		}
		if _, ok := a.toolIconButton(c.Part("remove"), i18n.Shared(lang, "desktop.sasFlow.remove"), icons.Trash2, false, locked); ok {
			c.After(func() { a.removeSASFlowStep(p, i) })
		}
		if i >= 0 && i < n {
			position := i18n.SharedFormat(lang, "desktop.sasFlow.position", map[string]string{"index": strconv.Itoa(i + 1), "total": strconv.Itoa(n)})
			ui.Text(c, position).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).Ellipsis().Grow(1).MinWidth(0).PadX(4)
		}
		if _, ok := a.toolIconButton(c.Part("one"), i18n.Shared(lang, "desktop.sasFlow.run"), icons.Play, false, locked || p.science.busy); ok {
			c.After(func() { a.runSASFlow(p, i, i+1) })
		}
		if ui.Button(c.Part("from"), i18n.Shared(lang, "desktop.sasFlow.from")).Ghost().Small().Icon(icons.ArrowDownToLine).Shrink(0).Disabled(locked || p.science.busy).Clicked() {
			c.After(func() { a.runSASFlow(p, i, n) })
		}
	})
}

func (a *App) sasFlowRow(row ui.ListRow, v *sasFlowView) {
	i, c, lang := row.Index, row.C, a.language()
	step := v.steps[i]
	icon, color, state := icons.CircleDot, a.colors.Subtle, i18n.Shared(lang, "desktop.sasFlow.ready")
	switch v.run.Status(i) {
	case sasflow.Queued:
		icon, state = icons.Clock, i18n.Shared(lang, "desktop.sasFlow.queued")
	case sasflow.Executing:
		icon, color, state = icons.Play, a.colors.Accent, i18n.Shared(lang, "desktop.sasFlow.running")
	case sasflow.Completed:
		icon, color, state = icons.CircleCheck, a.colors.Success, i18n.Shared(lang, "desktop.sasFlow.success")
	case sasflow.Failed:
		icon, color, state = icons.CircleX, a.theme.Danger, i18n.Shared(lang, "desktop.sasFlow.failed")
	case sasflow.Skipped:
		icon, state = icons.Pause, i18n.Shared(lang, "desktop.sasFlow.skipped")
	}
	box := row.Element.FillWidth().Height(52).PadX(10).Gap(8).Items(ui.Center)
	if i == v.selected {
		box = box.Background(a.colors.Selection)
	} else {
		box = box.Hover(ui.Look{}.Background(a.colors.Hover))
	}
	box.Children(func() {
		ui.Column(c.Part("node")).Width(18).Shrink(0).Items(ui.Center).Children(func() {
			segment := func(key string, visible bool) {
				line := gfx.Color{}
				if visible {
					line = a.colors.Line
				}
				ui.Column(c.Part(key)).Width(1).Height(18).Shrink(0).Background(line)
			}
			segment("before", i > 0)
			ui.Icon(c, icon).Size(16, 16).Shrink(0).Color(color)
			segment("after", i+1 < len(v.steps))
		})
		ui.Column(c.Part("content")).Grow(1).MinWidth(0).Gap(3).Children(func() {
			ui.Row(c).FillWidth().Items(ui.Center).Gap(6).Children(func() {
				ui.Text(c, strconv.Itoa(i+1)).Mono().Color(a.colors.Subtle).Shrink(0)
				ui.Text(c, step.Title).Weight(gfx.WeightMedium).Ellipsis().Grow(1).MinWidth(0)
				ui.Text(c, state).Color(color).FontSize(a.theme.Metrics.FontSizeS).Shrink(0)
			})
			preview := strings.ToValidUTF8(step.Code[:min(len(step.Code), 512)], "")
			ui.Text(c, truncateDisplayText(preview, 120)).Mono().FillWidth().Ellipsis().FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle)
		})
	})
}

func (a *App) sasFlowEditor(c ui.C, v *sasFlowView) {
	d, lang := v.editor, a.language()
	title := i18n.Shared(lang, "desktop.sasFlow.edit")
	if d.index == len(v.steps) {
		title = i18n.Shared(lang, "desktop.sasFlow.add")
	}
	apply := false
	ui.Modal(c, &d.open, title, ui.ModalSpec{Width: 640, Height: 440}, func() {
		ui.Column(c.Part("form")).Fill().Gap(8).Children(func() {
			label := i18n.Shared(lang, "desktop.sasFlow.name")
			ui.TextField(c.Part("name"), &d.name, label, label).FillWidth().Shrink(0)
			code := i18n.Shared(lang, "desktop.sasFlow.code")
			ui.TextArea(c.Part("source"), &d.code, code, code).FillWidth().Grow(1).MinHeight(0)
			if d.problem != "" {
				ui.Paragraph(c, d.problem, 2).FillWidth().Shrink(0).Color(a.theme.Danger)
			}
		})
	}, func() {
		if ui.Button(c.Part("cancel"), i18n.Shared(lang, "ui.cancel")).Outline().Clicked() {
			d.open = false
		}
		if ui.Button(c.Part("apply"), i18n.Shared(lang, "desktop.sasFlow.apply")).Clicked() {
			apply = true
		}
	})
	if !d.open {
		v.editor = nil
		return
	}
	if apply {
		step := sasflow.Step{Title: strings.TrimSpace(d.name), Code: d.code.Text()}
		if !step.Valid() {
			d.problem = i18n.Shared(lang, "desktop.sasFlow.invalid")
			return
		}
		v.editor = nil
		if !v.put(d.index, step) {
			d.problem = i18n.Shared(lang, "desktop.sasFlow.limit")
			v.editor = d
		}
	}
}
