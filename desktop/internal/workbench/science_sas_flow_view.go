package workbench

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations/sasflow"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// Tests click these menus by id. The visible names are translated.
var (
	sasFlowPredecessorID = tree.ID(shellPage, "sas-flow-predecessor")
	sasFlowLinkWhenID    = tree.ID(shellPage, "sas-flow-link-when")
)

func (a *App) drawSASFlow(c ui.C, p *project) {
	v, lang := &p.science.sasFlowView, a.language()
	n := len(v.steps)
	locked := v.locked()
	ui.Container(c.Part("sas-flow")).Fill().Clip().Background(a.colors.Editor).Children(func() {
		v.wide, v.compact = c.AtLeast(ui.Width(680)), !c.AtLeast(ui.Width(356))
		minimum := float32(278)
		if v.compact {
			minimum = 216
		}
		sasFlowToolbar(c.Part("files"), minimum, func() {
			name := v.name
			if name == "" {
				name = i18n.Shared(lang, "desktop.sasFlow.untitled")
			}
			if v.dirty {
				name = i18n.SharedFormat(lang, "desktop.sasFlow.modified", map[string]string{"name": name})
			}
			ui.Text(c, name).Grow(1).Basis(0).MinWidth(0).Ellipsis().EllipsisTooltip(true).PadX(4)
			if _, ok := a.toolIconButton(c.Part("new"), i18n.Shared(lang, "desktop.sasFlow.new"), icons.File, false, locked); ok {
				c.After(func() { a.replaceSASFlow(p, "", nil) })
			}
			if _, ok := a.toolIconButton(c.Part("open"), i18n.Shared(lang, "desktop.sasFlow.open"), icons.FolderOpen, false, locked); ok {
				c.After(func() { a.openSASFlow(p) })
			}
			if _, ok := a.toolIconButton(c.Part("save"), i18n.Shared(lang, "desktop.sasFlow.save"), icons.Save, false, locked); ok {
				c.After(func() { a.saveSASFlow(p) })
			}
			ui.Column(c.Part("rule")).Width(1).Height(14).Background(a.colors.Line).Shrink(0).Margin(4)
			if _, ok := a.toolIconButton(c.Part("add"), i18n.Shared(lang, "desktop.sasFlow.add"), icons.Plus, false, locked || n >= sasflow.MaxSteps); ok {
				c.After(func() { v.edit(n) })
			}
			runAll := i18n.Shared(lang, "desktop.sasFlow.all")
			disabled := locked || n == 0 || p.science.busy
			var run bool
			if v.compact {
				run = a.runToolButton(c.Part("all"), runAll, icons.ListVideo, a.colors.Success, disabled)
			} else {
				run = ui.Button(c.Part("all"), runAll).Icon(icons.ListVideo).Small().Ghost().Shrink(0).Disabled(disabled).Clicked()
			}
			if run {
				c.After(func() { a.runSASFlow(p, 0, n) })
			}
			if a.runToolButton(c.Part("stop"), i18n.Shared(lang, "desktop.sasFlow.stop"), icons.Square, a.theme.Danger, v.run.Token == "" || v.run.Stopping) {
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
			a.sasFlowModes(c, v)
			// Viva retains scroll bounds by container. Compact rows must not
			// cap the scroll target of a taller diagram after a view switch.
			workspace := "diagram-workspace"
			if v.listView {
				workspace = "list-workspace"
			}
			ui.Row(c.Part(workspace)).Fill().MinHeight(0).Children(func() {
				a.sasFlowSteps(c, v)
				if v.wide && v.selected >= 0 && v.selected < n {
					ui.Divider(c).FillHeight()
					a.sasFlowPreview(c, p)
				}
			})
			ui.Divider(c)
			a.sasFlowControls(c, p)
		}
	})
	if v.editor != nil {
		a.sasFlowEditor(c.Part("step-editor"), v)
	}
}

func sasFlowToolbar(c ui.C, minimum float32, content func()) {
	ui.Container(c).FillWidth().Height(logToolbarHeight).Shrink(0).Clip().Children(func() {
		row := func() {
			ui.Row(c).FillWidth().Height(logToolbarHeight).Shrink(0).Items(ui.Center).Gap(2).PadX(6).Children(content)
		}
		// A sideways scroll area sizes itself to an unabridged filename.
		// Constrain the row, reserving scrolling for very narrow docks.
		if c.AtLeast(ui.Width(minimum)) {
			row()
			return
		}
		ui.Scroll(c).Sideways().Scrollbars().Fill().MinContentWidth(minimum).Children(func() {
			ui.Column(c).Width(minimum).Shrink(0).Children(row)
		})
	})
}

func (a *App) sasFlowModes(c ui.C, v *sasFlowView) {
	lang := a.language()
	ui.Row(c.Part("views")).FillWidth().Height(panelHeaderHeight).Shrink(0).Items(ui.Center).PadX(6).Gap(4).Children(func() {
		mode := 0
		if v.listView {
			mode = 1
		}
		labels := []string{i18n.Shared(lang, "desktop.sasFlow.diagram"), i18n.Shared(lang, "desktop.sasFlow.list")}
		a.toolTabsWith(c.Part("modes"), mode, labels, func(i int) { v.switchView(i == 1) })
		ui.Button(c.Part("info"), i18n.Shared(lang, "native.moreInformation")).Icon(icons.Info).IconOnly().Ghost().Size(18, 18).
			Tooltip(i18n.Shared(lang, "desktop.sasFlow.diagramHelp"))
		ui.Spacer(c)
		i := v.run.Index
		var label string
		color := a.colors.Accent
		switch v.run.Status(i) {
		case sasflow.Failed:
			label = i18n.SharedFormat(lang, "desktop.sasFlow.locateFailure", map[string]string{"index": strconv.Itoa(i + 1)})
			color = a.theme.Danger
		case sasflow.Executing:
			label = i18n.SharedFormat(lang, "desktop.sasFlow.locateRunning", map[string]string{"index": strconv.Itoa(i + 1)})
		default:
			return
		}
		locate := ui.Button(c.Part("locate"), label).Icon(icons.Locate).Small().Ghost().Color(color).Shrink(0)
		if v.compact {
			locate = locate.IconOnly().Size(shellHideSize, shellHideSize)
		}
		if locate.Tooltip(label + " · " + v.steps[i].Title).Clicked() {
			c.After(func() { v.selectStep(i) })
		}
	})
}

func (a *App) sasFlowSteps(c ui.C, v *sasFlowView) {
	lang := a.language()
	v.list.Label = func(i int) string { return v.steps[i].Title }
	v.list.Name = func(i int) string {
		_, _, status := a.sasFlowState(v.run.Status(i))
		return i18n.SharedFormat(lang, "desktop.sasFlow.stepLabel", map[string]string{
			"index": strconv.Itoa(i + 1), "name": v.steps[i].Title, "status": status,
		})
	}
	v.list.Reorder = nil
	if !v.locked() && len(v.steps) > 1 {
		v.list.Reorder = v.reorder
	}
	v.list.RowWidth = 244
	ui.List(c.Part("steps"), &v.list, len(v.steps), func(row ui.ListRow) {
		a.sasFlowRow(row, v)
	}).Scrollbars().Label(i18n.Shared(lang, "desktop.sasFlow.title")).FillHeight().Grow(1).Basis(0).MinWidth(0)
	// List.Select clamps to the previous frame's length. Reconcile after
	// declaration so a newly appended step is immediately selectable.
	if v.list.Changed() && v.list.Selected() >= 0 {
		v.selected = v.list.Selected()
	} else if v.list.Selected() != v.selected {
		v.list.Select(v.selected)
	}
	if i, ok := v.list.Submitted(); ok && !v.locked() {
		c.After(func() { v.edit(i) })
	}
}

// A large program stays in the step editor. Limit the read-only pane's
// line index and text measurement when browsing or following a running flow.
func (a *App) sasFlowPreview(c ui.C, p *project) {
	const previewLimit = 4 << 10
	v, lang := &p.science.sasFlowView, a.language()
	step := v.steps[v.selected]
	if v.preview.revision == 0 {
		v.preview.wrap = true
	}
	ui.Column(c.Part("preview")).FillHeight().Grow(1).Basis(0).MinWidth(0).Clip().Children(func() {
		ui.Row(c).FillWidth().Height(panelHeaderHeight).Shrink(0).PadX(10).Items(ui.Center).Gap(6).Children(func() {
			ui.Icon(c, icons.FileCode).Size(16, 16).Color(a.colors.Accent).Shrink(0)
			ui.Text(c, step.Title).Weight(gfx.WeightMedium).Grow(1).Basis(0).MinWidth(0).Ellipsis().EllipsisTooltip(true)
			if _, ok := a.toolIconButton(c.Part("wrap"), a.text.Console.Wrap, icons.WrapText, v.preview.wrap, false); ok {
				v.preview.wrap = !v.preview.wrap
			}
			if _, ok := a.toolIconButton(c.Part("copy"), i18n.Shared(lang, "desktop.sasTasks.copy"), icons.Copy, false, false); ok {
				c.After(func() { a.copyMenuText(step.Code) })
			}
		})
		ui.Divider(c)
		source := step.Code
		if len(source) > previewLimit {
			source = sasFlowPrefix(source, previewLimit)
			ui.Text(c, i18n.Shared(lang, "desktop.sasFlow.previewLimit")).FillWidth().PadX(10).PadY(4).Ellipsis().EllipsisTooltip(true).Color(a.colors.Subtle)
		}
		a.sasDocument(c, p, &v.preview, source, i18n.Shared(lang, "desktop.sasFlow.code"), "")
	})
}

// Step.Valid guarantees UTF-8. Only the cut can split a code point.
func sasFlowPrefix(source string, limit int) string {
	if len(source) <= limit {
		return source
	}
	for limit > 0 && !utf8.RuneStart(source[limit]) {
		limit--
	}
	return source[:limit]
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
	a.sasFlowPredecessor(c, p)
	a.sasFlowLinkWhen(c, p)
	minimum := float32(328)
	if v.compact {
		minimum = 216
	}
	sasFlowToolbar(c.Part("actions"), minimum, func() {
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
			ui.Text(c, position).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).Ellipsis().EllipsisTooltip(true).Grow(1).MinWidth(0).PadX(4)
		}
		if p.science.sasStepResult(i) >= 0 {
			label, icon := i18n.Shared(lang, "desktop.sasFlow.showResult"), icons.FileText
			if v.run.Status(i) == sasflow.Failed {
				label, icon = i18n.Shared(lang, "desktop.sasFlow.showLog"), icons.ScrollText
			}
			if _, ok := a.toolIconButton(c.Part("result"), label, icon, false, false); ok {
				c.After(func() { a.openSASStepResult(p, i) })
			}
		}
		if a.runToolButton(c.Part("one"), i18n.Shared(lang, "desktop.sasFlow.run"), icons.Play, a.colors.Success, locked || p.science.busy) {
			c.After(func() { a.runSASFlow(p, i, i+1) })
		}
		from := i18n.Shared(lang, "desktop.sasFlow.from")
		run := ui.Button(c.Part("from"), from).Ghost().Small().Icon(icons.ArrowDownToLine).Shrink(0)
		if v.compact {
			run = run.IconOnly().Size(shellHideSize, shellHideSize).Tooltip(from)
		}
		if run.Disabled(locked || p.science.busy).Clicked() {
			c.After(func() { a.runSASFlow(p, i, n) })
		}
	})
}

// sasFlowPredecessor lets the selected step wait for one other step. The
// choice may sit later in the file; run all still uses the sasflow schedule.
// The first option clears the predecessor. A cycle or dangling index is
// refused by setSASFlowPredecessor and this control snaps back next frame.
func (a *App) sasFlowPredecessor(c ui.C, p *project) {
	v, lang := &p.science.sasFlowView, a.language()
	step, n := v.selected, len(v.steps)
	if step < 0 || step >= n || n < 2 {
		return
	}
	choices := make([]int, 0, n)
	choices = append(choices, -1)
	for i := range n {
		if i != step {
			choices = append(choices, i)
		}
	}
	label := i18n.Shared(lang, "desktop.sasFlow.predecessor")
	help := i18n.Shared(lang, "desktop.sasFlow.predecessorHelp")
	chosen := v.predecessorOf(step)
	ui.Row(c.Part("predecessor")).FillWidth().Height(logToolbarHeight).Shrink(0).Items(ui.Center).Gap(6).PadX(8).Children(func() {
		ui.Text(c, label).Shrink(1).MinWidth(0).Ellipsis().EllipsisTooltip(true)
		sel := ui.Select(c.Part("predecessor-choice"), &chosen, choices, func(index int) string {
			return a.sasFlowPredecessorOption(v, index)
		}, ui.WithID(sasFlowPredecessorID)).Label(label).Hint(help).
			Height(shellHideSize).Grow(1).Basis(0).MinWidth(0).Disabled(v.locked())
		if sel.Changed() {
			picked := chosen
			c.After(func() { a.setSASFlowPredecessor(p, step, picked) })
		}
		ui.Button(c.Part("predecessor-info"), i18n.Shared(lang, "native.moreInformation")).Icon(icons.Info).IconOnly().Ghost().
			Size(18, 18).Shrink(0).Tooltip(help)
	})
}

// sasFlowLinkWhen chooses the predecessor outcome that starts this step.
// Failure writes when=failed. Success clears that choice, so the saved link
// omits when and still runs only after success. The menu stays disabled until
// a predecessor exists; the information button stays available either way.
func (a *App) sasFlowLinkWhen(c ui.C, p *project) {
	v, lang := &p.science.sasFlowView, a.language()
	step, n := v.selected, len(v.steps)
	if step < 0 || step >= n || n < 2 {
		return
	}
	label := i18n.Shared(lang, "desktop.sasFlow.linkWhen")
	help := i18n.Shared(lang, "desktop.sasFlow.linkWhenHelp")
	choices := []sasflow.When{sasflow.WhenCompleted, sasflow.WhenFailed}
	chosen := v.linkWhen(step)
	ui.Row(c.Part("link-when")).FillWidth().Height(logToolbarHeight).Shrink(0).Items(ui.Center).Gap(6).PadX(8).Children(func() {
		ui.Text(c, label).Shrink(1).MinWidth(0).Ellipsis().EllipsisTooltip(true)
		ui.Button(c.Part("link-when-info"), i18n.Shared(lang, "native.moreInformation")).Icon(icons.Info).IconOnly().Ghost().
			Size(18, 18).Shrink(0).Tooltip(help)
		sel := ui.Select(c.Part("link-when-choice"), &chosen, choices, func(when sasflow.When) string {
			return a.sasFlowLinkWhenOption(when)
		}, ui.WithID(sasFlowLinkWhenID)).Label(label).Hint(help).
			Height(shellHideSize).Grow(1).Basis(0).MinWidth(0).Disabled(v.locked() || v.predecessorOf(step) < 0)
		if sel.Changed() {
			picked := chosen
			c.After(func() { a.setSASFlowLinkWhen(p, step, picked) })
		}
	})
}

func (a *App) sasFlowLinkWhenOption(when sasflow.When) string {
	lang := a.language()
	if when == sasflow.WhenFailed {
		return i18n.Shared(lang, "desktop.sasFlow.linkWhenFailure")
	}
	return i18n.Shared(lang, "desktop.sasFlow.linkWhenSuccess")
}

func (a *App) sasFlowPredecessorOption(v *sasFlowView, index int) string {
	lang := a.language()
	if index < 0 || index >= len(v.steps) {
		return i18n.Shared(lang, "desktop.sasFlow.predecessorNone")
	}
	_, _, status := a.sasFlowState(v.run.Status(index))
	return i18n.SharedFormat(lang, "desktop.sasFlow.stepLabel", map[string]string{
		"index": strconv.Itoa(index + 1), "name": v.steps[index].Title, "status": status,
	})
}

func (a *App) sasFlowState(status sasflow.Status) (gfx.Icon, gfx.Color, string) {
	lang := a.language()
	icon, color, state := icons.CircleDot, a.colors.Subtle, i18n.Shared(lang, "desktop.sasFlow.ready")
	switch status {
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
	return icon, color, state
}

func (a *App) sasFlowRow(row ui.ListRow, v *sasFlowView) {
	i, c := row.Index, row.C
	step := v.steps[i]
	status := v.run.Status(i)
	icon, color, state := a.sasFlowState(status)
	contents := func() {
		if v.list.Reorder != nil {
			ui.Icon(c, icons.GripVertical).Size(12, 12).Shrink(0).Color(a.colors.Subtle)
		}
		numberWidth := float32(len(strconv.Itoa(len(v.steps)))) * a.theme.Metrics.FontSizeM * 0.75
		ui.Text(c, strconv.Itoa(i+1)).Mono().Width(numberWidth).TextEnd().Color(a.colors.Subtle).Shrink(0)
		ui.Column(c.Part("content")).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
			ui.Row(c).FillWidth().Items(ui.Center).Gap(5).Children(func() {
				ui.Text(c, step.Title).Weight(gfx.WeightMedium).Ellipsis().EllipsisTooltip(true).Grow(1).MinWidth(0)
				ui.Icon(c, icon).Size(14, 14).Shrink(0).Color(color)
				ui.Text(c, state).Color(color).FontSize(a.theme.Metrics.FontSizeS).Shrink(0)
			})
			if !v.listView {
				preview := sasFlowPrefix(step.Code, 512)
				ui.Text(c, truncateDisplayText(preview, 120)).Mono().FillWidth().Ellipsis().FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle)
			}
		})
	}
	if v.listView {
		a.scienceListRow(row).Children(contents)
		return
	}
	row.Element.Column().FillWidth().Height(64).PadX(10).Items(ui.Center).Children(func() {
		if i > 0 {
			link := a.colors.Subtle
			if v.run.Status(i-1) == sasflow.Completed {
				link = a.colors.Success
			}
			ui.Icon(c, icons.ArrowDown).Size(16, 16).Shrink(0).Color(link)
		} else {
			ui.Column(c).Height(8).Shrink(0)
		}
		border, fill := a.theme.Border, a.colors.Ground
		if status == sasflow.Failed || status == sasflow.Executing {
			border = color
		}
		node := ui.Row(c.Part("node")).FillWidth().Height(48).Shrink(0).PadX(8).Gap(8).Items(ui.Center).Radius(6)
		if i == v.selected {
			fill = a.theme.Selection
			if status != sasflow.Failed {
				border = a.colors.Accent
			}
		} else {
			node = node.StateFrom(row.Element).Hover(ui.Look{}.Background(a.colors.Hover))
		}
		node.Stroke(1, border).Background(fill).Children(contents)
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
