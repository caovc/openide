package workbench

import (
	"path"
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/desktop/internal/treelist"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// Leave the transcript and prompt usable while a job is running. Closing the
// manager never cancels a job or clears its log, draft, or selected inputs.
func (a *App) scienceBackgroundJobs(c ui.C, p *project) {
	s, lang := &p.science, a.language()
	jobs := &s.jobs
	send := func(req datasession.Request) {
		c.After(func() { a.dispatchScienceJob(p, req) })
	}
	title := i18n.Shared(lang, "desktop.science.job.title")
	ui.Container(c.Part("job-strip")).Row().FillWidth().Height(logToolbarHeight).Shrink(0).Items(ui.Center).PadX(8).Gap(6).Children(func() {
		result := a.consoleFrameResult(p)
		open := ui.Button(c.Part("open"), title).Small().Ghost().Icon(icons.Timer)
		if (result != nil || jobs.current != nil || jobs.failure != "") && !c.AtLeast(ui.Width(370)) {
			open.IconOnly().Size(shellHideSize, shellHideSize).Tooltip(title)
		}
		if open.Shrink(0).Clicked() {
			a.performed("science.job.open", surfaceButton)
			jobs.open = true
			if jobs.script.Text() == "" {
				if script := a.scienceJobEditorScript(p); script != "" {
					jobs.script.SetText(script)
				}
			}
		}
		if result != nil {
			a.drawConsoleFrameResult(c, p, result, jobs.current != nil || jobs.failure != "")
		}
		if jobs.failure != "" {
			ui.Text(c, jobs.failure).Grow(1).MinWidth(0).Ellipsis().EllipsisTooltip(true).Color(a.theme.Danger)
		}
		job := jobs.current
		if job == nil {
			return
		}
		state := scienceJobStateLabel(lang, job.State)
		if !c.AtLeast(ui.Width(260)) {
			// At the minimum dock width the job and Stop controls leave
			// room for just one short job label. Keep the full state on hover.
			if jobs.failure == "" {
				short, tip := state, job.Name+" · "+state
				if job.Progress != nil && job.State == "running" {
					short = scienceJobProgressLabel(lang, job.Progress)
					tip += " · " + short
				}
				ui.Row(c.Part("job-state")).Grow(1).MinWidth(0).Height(shellHideSize).Items(ui.Center).
					HitWith(ui.ID(c), tip, gfx.HitOptions{Role: gfx.RoleStatus, SkipFocus: true}).Tooltip(tip).Children(func() {
					ui.Text(c, short).Grow(1).MinWidth(0).Ellipsis()
				})
			}
		} else {
			if jobs.failure == "" {
				ui.Text(c, job.Name).Grow(1).MinWidth(0).Ellipsis().EllipsisTooltip(true)
			}
			ui.Text(c, state).Shrink(0).Color(a.colors.Subtle)
			if job.Progress != nil {
				ui.Text(c, scienceJobProgressLabel(lang, job.Progress)).Shrink(0)
			}
		}
		if !jobs.open && job.State == "running" {
			a.scienceJobStop(c, s, lang, send)
		}
	})
	if jobs.open {
		bounds := c.Bounds()
		ui.Modal(c.Part("job-manager"), &jobs.open, title, ui.ModalSpec{Width: 780}, func() {
			ui.Scroll(c.Part("body")).Scrollbars().FillWidth().MaxHeight(max(100, min(540, bounds.Height-150))).Children(func() {
				a.scienceJobBar(c.Part("job"), p, send)
			})
		}, func() {
			if ui.Button(c.Part("done"), i18n.Shared(lang, "ui.done")).Outline().Clicked() {
				jobs.open = false
			}
		})
		if !jobs.open {
			jobs.replace = false
		}
	}
	if a.windowInactive || !a.canSwitchScienceProfile(p) || !p.trust.allowed() || s.client == nil {
		return
	}
	if wait, ok := s.jobPoll(c.Canvas().Now()); ok {
		if wait > 0 {
			c.Canvas().RequestFrameIn(wait)
		} else {
			// Timer repaints have no input event, so c.After may not run.
			// Reserve a token only on the UI wake, after checking this is
			// still the same console and no foreground work started.
			job, generation, client := jobs.current, s.rGeneration, s.client
			jobs.nextPoll = 0
			a.post(func(a *App) {
				if a.windowInactive || !a.canSwitchScienceProfile(p) || !p.trust.allowed() ||
					s.rGeneration != generation || s.client != client || jobs.current != job || jobs.paused {
					return
				}
				if req, ready := s.jobStatusRequest(); ready {
					a.dispatchScienceJob(p, req)
				}
			})
		}
	}
}

func (a *App) scienceJobBar(c ui.C, p *project, send func(datasession.Request)) {
	if p == nil || p.science.active() != &integrations.R {
		return
	}
	jobs, lang := &p.science.jobs, a.language()
	jobs.syncSupply(p.science.objects)
	ui.Container(c).FillWidth().MinWidth(0).Shrink(0).Gap(6).Children(func() {
		if jobs.failure != "" {
			ui.Text(c, jobs.failure).FillWidth().Ellipsis().EllipsisTooltip(true).Color(a.theme.Danger)
		}
		if jobs.current != nil {
			a.scienceJobStatus(c, p, lang, send)
			a.scienceJobLog(c, jobs)
			ui.Divider(c)
		}
		if jobs.current != nil && c.AtLeast(ui.Width(670)) {
			ui.Row(c.Part("forms")).FillWidth().Items(ui.Start).Gap(8).Children(func() {
				ui.Column(c.Part("launch")).Grow(1).Basis(0).MinWidth(0).Children(func() {
					a.scienceJobStart(c, p, lang, send)
				})
				ui.Column(c.Part("results")).Grow(1).Basis(0).MinWidth(0).Children(func() {
					a.scienceJobChooser(c, p, lang, send)
				})
			})
		} else {
			a.scienceJobStart(c, p, lang, send)
			if jobs.current != nil {
				ui.Divider(c)
				a.scienceJobChooser(c, p, lang, send)
			}
		}
	})
}

func (a *App) scienceJobStop(c ui.C, s *scienceState, lang i18n.Language, send func(datasession.Request)) {
	if a.runToolButtonWithHint(c.Part("stop"), i18n.Shared(lang, "desktop.science.job.cancel"), i18n.Shared(lang, "desktop.science.job.cancelHint"), icons.Square, a.theme.Danger, s.busy || s.jobs.token != 0) {
		a.performed("science.job.cancel", surfaceButton)
		if req, ok := s.jobCancelRequest(); ok {
			send(req)
		}
	}
}

func (a *App) scienceJobStatus(c ui.C, p *project, lang i18n.Language, send func(datasession.Request)) {
	s, jobs := &p.science, &p.science.jobs
	job := jobs.current
	busy := s.busy || jobs.token != 0
	running := job.State == "running"
	unsaved := p.scienceJobUnsaved(job.Path)
	ui.Row(c.Part("status")).FillWidth().Height(logToolbarHeight).Shrink(0).Items(ui.Center).PadX(8).Gap(6).Children(func() {
		if len(jobs.recent) > 1 {
			selected := scienceJobRef{id: job.ID, name: job.Name}
			label := func(item scienceJobRef) string {
				return i18n.SharedFormat(lang, "desktop.science.job.historyItem", map[string]string{"id": strconv.Itoa(item.id), "name": item.name})
			}
			if ui.Select(c.Part("recent"), &selected, jobs.recent, label).Label(i18n.Shared(lang, "desktop.science.job.recent")).Grow(1).MinWidth(0).Disabled(busy || running).Changed() {
				a.performed("science.job.recent", surfaceButton)
				if req, ok := s.jobHistoryRequest(selected.id); ok {
					send(req)
				}
			}
		} else {
			ui.Text(c, job.Name).Grow(1).MinWidth(0).Bold().Ellipsis().EllipsisTooltip(true)
		}
		color := a.colors.Subtle
		switch job.State {
		case "running":
			color = a.colors.Accent
		case "finished":
			color = a.colors.Success
		case "failed":
			color = a.theme.Danger
		}
		ui.Text(c, scienceJobStateLabel(lang, job.State)).Shrink(0).Color(color)
		ui.Text(c, scienceJobProgressLabel(lang, job.Progress)).Shrink(0)
		if elapsed, ok := scienceJobElapsedLabel(lang, job.Elapsed); ok {
			ui.Text(c, elapsed).Shrink(0)
		}
		if _, clicked := a.toolIconButton(c.Part("refresh"), i18n.Shared(lang, "desktop.science.job.refresh"), icons.RefreshCw, false, busy); clicked {
			a.performed("science.job.refresh", surfaceButton)
			if req, ok := s.jobStatusRequest(); ok {
				send(req)
			}
		}
		hint := i18n.Shared(lang, "desktop.science.job.rerunHint")
		if unsaved {
			hint = i18n.Shared(lang, "desktop.science.job.saveFirst")
		}
		if a.runToolButtonWithHint(c.Part("rerun"), i18n.Shared(lang, "desktop.science.job.rerun"), hint, icons.RotateCcw, a.colors.Success, busy || running || unsaved) {
			a.performed("science.job.rerun", surfaceButton)
			if req, ok := s.jobRerunRequest(); ok {
				send(req)
			}
		}
		if running {
			a.scienceJobStop(c, s, lang, send)
		}
	})
	if job.Path != "" || job.Directory != "" || jobs.supplyReport.total != 0 {
		ui.Row(c.Part("details")).FillWidth().Items(ui.Center).Gap(8).PadX(8).Children(func() {
			if job.Path != "" {
				ui.Icon(c, icons.FileCode).Size(14, 14).Color(a.colors.Subtle)
				ui.Text(c, job.Path).Shrink(1).MinWidth(0).Ellipsis().EllipsisTooltip(true).Color(a.colors.Subtle)
			}
			directory := job.Directory
			if directory == "" {
				directory = i18n.Shared(lang, "desktop.science.job.directoryRoot")
			}
			ui.Icon(c, icons.Folder).Size(14, 14).Color(a.colors.Subtle)
			ui.Text(c, directory).Shrink(1).MinWidth(0).Ellipsis().EllipsisTooltip(true).Color(a.colors.Subtle)
			if report := jobs.supplyReport; report.total > 0 {
				ui.Spacer(c)
				a.scienceJobTransferLabel(c, report, true)
			}
		})
	}
}

func (a *App) scienceJobTransferLabel(c ui.C, report scienceJobTransfer, inputs bool) {
	lang := a.language()
	var label string
	if inputs {
		label = i18n.SharedFormat(lang, "desktop.science.job.supplyReport", map[string]string{
			"count": strconv.Itoa(report.copied), "total": strconv.Itoa(report.total),
		})
	} else {
		label = i18n.SharedFormat(lang, "desktop.science.job.copyReport", map[string]string{
			"count": strconv.Itoa(report.copied), "total": strconv.Itoa(report.total),
		})
	}
	line := ui.Row(c.Part("transfer")).Shrink(0)
	if report.copied < report.total {
		line.Hit(ui.ID(c.Part("transfer")), label).Tooltip(i18n.Shared(lang, "desktop.science.job.skipHint"))
	}
	line.Children(func() { ui.Text(c, label).Color(a.colors.Subtle) })
}

func (a *App) scienceJobLog(c ui.C, jobs *scienceJobs) {
	lines := jobs.reportedLogLines()
	if len(lines) == 0 {
		return
	}
	lang := a.language()
	jobs.logList.Key = func(i int) int { return i + 1 }
	ui.Row(c.Part("logArea")).FillWidth().Shrink(0).Items(ui.Start).Children(func() {
		ui.List(c.Part("log"), &jobs.logList, len(lines), func(row ui.ListRow) {
			if row.Index < 0 || row.Index >= len(lines) {
				return
			}
			line := lines[row.Index]
			a.scienceListRow(row).Children(func() {
				ui.Text(row.C, line).Mono().Grow(1).MinWidth(0).Ellipsis().EllipsisTooltip(true)
			})
		}).Scrollbars().Label(i18n.Shared(lang, "desktop.science.job.log")).Grow(1).MinWidth(0).Height(scienceJobPreviewHeight(len(lines)))
		ui.Row(c.Part("log-actions")).Items(ui.Center).Shrink(0).Gap(2).PadX(4).Children(func() {
			if _, clicked := a.toolIconButton(c.Part("copy-log"), i18n.Shared(lang, "desktop.science.job.copyLog"), icons.Copy, false, false); clicked {
				a.performed("science.job.copyLog", surfaceButton)
				value := jobs.logText
				c.After(func() { a.copyMenuText(value) })
			}
			if _, clicked := a.toolIconButton(c.Part("end"), i18n.Shared(lang, "desktop.science.job.logEnd"), icons.ArrowDownToLine, false, false); clicked {
				a.performed("science.job.logEnd", surfaceButton)
				c.After(jobs.logList.ScrollToEnd)
			}
		})
	})
}

func (a *App) scienceJobStart(c ui.C, p *project, lang i18n.Language, send func(datasession.Request)) {
	jobs := &p.science.jobs
	active := a.scienceJobEditorScript(p)
	draft := strings.TrimSpace(jobs.script.Text())
	dir := strings.TrimSpace(jobs.directory.Text())
	invalid := ""
	switch {
	case draft != "" && !scienceJobScriptPath(draft):
		invalid = i18n.Shared(lang, "desktop.science.job.invalidPath")
	case dir != "" && !scienceJobRelativePath(dir):
		invalid = i18n.Shared(lang, "desktop.science.job.invalidDirectory")
	case p.scienceJobUnsaved(draft):
		invalid = i18n.Shared(lang, "desktop.science.job.saveFirst")
	}
	ready := p.science.jobStartReady() && invalid == ""
	ui.Row(c.Part("script-row")).FillWidth().Height(logToolbarHeight).Shrink(0).Items(ui.Center).PadX(8).Gap(6).Children(func() {
		script := i18n.Shared(lang, "desktop.science.job.script")
		ui.TextField(c.Part("script"), &jobs.script, script, script).Grow(1).MinWidth(0).Shrink(1)
		if a.runToolButtonWithHint(c.Part("editor"), i18n.Shared(lang, "desktop.science.job.editor"), i18n.Shared(lang, "desktop.science.job.editorHint"), icons.FileInput, a.colors.Text, active == "") {
			a.performed("science.job.editor", surfaceButton)
			jobs.script.SetText(active)
		}
		if ui.Button(c.Part("start"), i18n.Shared(lang, "desktop.science.job.start")).Small().Shrink(0).Disabled(!ready).Clicked() {
			a.performed("science.job.start", surfaceButton)
			if req, ok := p.science.jobStartRequest(); ok {
				send(req)
			}
		}
		ui.Button(c.Part("start-help"), i18n.Shared(lang, "native.moreInformation")).Icon(icons.Info).IconOnly().Ghost().Size(18, 18).Shrink(0).Tooltip(i18n.Shared(lang, "desktop.science.job.startHelp"))
	})
	ui.Row(c.Part("directory-row")).FillWidth().Height(logToolbarHeight).Shrink(0).Items(ui.Center).PadX(8).Gap(6).Children(func() {
		directory := i18n.Shared(lang, "desktop.science.job.directory")
		ui.Text(c, directory).Color(a.colors.Subtle).Shrink(0)
		ui.TextField(c.Part("working-directory"), &jobs.directory, directory, i18n.Shared(lang, "desktop.science.job.directoryRoot")).Grow(1).MinWidth(0)
		if _, clicked := a.toolIconButton(c.Part("script-dir"), i18n.Shared(lang, "desktop.science.job.scriptFolder"), icons.Folder, false, !scienceJobScriptPath(draft)); clicked {
			a.performed("science.job.scriptFolder", surfaceButton)
			parent := path.Dir(draft)
			if parent == "." {
				parent = ""
			}
			jobs.directory.SetText(parent)
		}
		ui.Button(c.Part("directory-help"), i18n.Shared(lang, "native.moreInformation")).Icon(icons.Info).IconOnly().Ghost().Size(18, 18).Shrink(0).Tooltip(i18n.Shared(lang, "desktop.science.job.directoryHint"))
	})
	if invalid != "" {
		ui.Text(c, invalid).Color(a.theme.Danger).FillWidth().Ellipsis().EllipsisTooltip(true)
	}
	if len(jobs.supply) > 0 {
		a.scienceJobChoices(c.Part("inputs"), jobs, true, true)
	}
}

func (a *App) scienceJobChooser(c ui.C, p *project, lang i18n.Language, send func(datasession.Request)) {
	jobs := &p.science.jobs
	allowed := p.science.jobCanImport()
	count := jobs.chosenCount()
	ui.Row(c.Part("choose")).FillWidth().Height(logToolbarHeight).Shrink(0).Items(ui.Center).PadX(8).Gap(6).Children(func() {
		if ui.Button(c.Part("preview"), i18n.Shared(lang, "desktop.science.job.preview")).Small().Outline().Shrink(0).Disabled(!allowed).Clicked() {
			a.performed("science.job.previewNames", surfaceButton)
			if req, ok := p.science.jobImportPreviewRequest(); ok {
				send(req)
			}
		}
		blocked := !allowed || count == 0 || count > scienceJobImportNameLimit || jobs.conflicts > 0 && !jobs.replace
		if ui.Button(c.Part("copy"), i18n.Shared(lang, "desktop.science.job.copySelected")).Small().Shrink(0).Disabled(blocked).Clicked() {
			a.performed("science.job.copySelected", surfaceButton)
			if req, ok := p.science.jobImportCopyRequest(); ok {
				send(req)
			}
		}
		ui.Button(c.Part("choose-help"), i18n.Shared(lang, "native.moreInformation")).Icon(icons.Info).IconOnly().Ghost().Size(18, 18).Shrink(0).Tooltip(i18n.Shared(lang, "desktop.science.job.chooseHelp"))
	})
	if jobs.previewed && len(jobs.names) == 0 {
		ui.Text(c, i18n.Shared(lang, "desktop.science.job.none")).Color(a.colors.Subtle)
	}
	if len(jobs.names) > 0 {
		a.scienceJobChoices(c.Part("results"), jobs, false, allowed)
	}
	if jobs.conflicts > 0 {
		label := i18n.SharedFormat(lang, "desktop.science.job.replace", map[string]string{"count": strconv.Itoa(jobs.conflicts)})
		ui.Row(c.Part("approval")).PadX(8).Height(logToolbarHeight).Items(ui.Center).Children(func() {
			ui.Checkbox(c.Part("replace"), &jobs.replace, label).Disabled(!allowed)
		})
	}
	if jobs.truncated {
		ui.Text(c, i18n.Shared(lang, "desktop.science.job.truncated")).FillWidth().Ellipsis().EllipsisTooltip(true).Color(a.colors.Subtle)
	}
	if report := jobs.copyReport; report.total > 0 {
		a.scienceJobTransferLabel(c, report, false)
	}
}

func scienceJobPreviewHeight(count int) float32 {
	return float32(min(scienceJobPreviewVisible, max(1, count))) * float32(treelist.RowHeight+4)
}

func (a *App) scienceJobChoices(c ui.C, jobs *scienceJobs, inputs, enabled bool) {
	lang := a.language()
	items, catalog, count, toggle := jobs.names, &jobs.resultsCatalog, jobs.chosenCount(), jobs.toggleName
	label, filter := i18n.Shared(lang, "desktop.science.job.names"), i18n.Shared(lang, "desktop.science.job.filterResults")
	heading := i18n.SharedFormat(lang, "desktop.science.job.results", map[string]string{"count": strconv.Itoa(count), "limit": strconv.Itoa(scienceJobImportNameLimit)})
	if inputs {
		items, catalog, count, toggle = jobs.supply, &jobs.supplyCatalog, jobs.supplyCount(), jobs.toggleSupply
		label, filter = i18n.Shared(lang, "desktop.science.job.supply"), i18n.Shared(lang, "desktop.science.job.filterInputs")
		heading = i18n.SharedFormat(lang, "desktop.science.job.inputs", map[string]string{"count": strconv.Itoa(count), "limit": strconv.Itoa(scienceJobImportNameLimit)})
	}
	ui.Column(c).FillWidth().Shrink(0).Children(func() {
		ui.Row(c.Part("filter")).FillWidth().Height(logToolbarHeight).Shrink(0).Items(ui.Center).Gap(6).PadX(8).Children(func() {
			ui.Text(c, heading).Bold().Shrink(0)
			if len(items) > scienceJobPreviewVisible || catalog.query != "" {
				ui.TextField(c.Part("query"), &catalog.query, filter, filter).Icon(icons.Search).Grow(1).MinWidth(0)
				if catalog.query != "" {
					if _, clicked := a.toolIconButton(c.Part("clear"), i18n.Shared(lang, "ui.clear"), icons.X, false, false); clicked {
						catalog.query = ""
					}
				}
			}
		})
		catalog.filter(items, false, func(item scienceJobPreviewName, q string) bool {
			return q == "" || strings.Contains(strings.ToLower(item.name), q)
		})
		if len(catalog.indices) == 0 {
			ui.Text(c, a.text.Console.NoMatches).Color(a.colors.Subtle)
			return
		}
		catalog.list.Key = func(i int) int {
			if i < 0 || i >= len(catalog.indices) {
				return i + 1
			}
			return items[catalog.indices[i]].id
		}
		catalog.list.Label = func(i int) string {
			if i < 0 || i >= len(catalog.indices) {
				return ""
			}
			return items[catalog.indices[i]].name
		}
		full := count >= scienceJobImportNameLimit
		ui.List(c.Part("objects"), &catalog.list, len(catalog.indices), func(row ui.ListRow) {
			if row.Index < 0 || row.Index >= len(catalog.indices) {
				return
			}
			item := items[catalog.indices[row.Index]]
			chosen := item.chosen
			blocked := !enabled || item.blocked || (!chosen && full)
			box := a.scienceListRow(row)
			changed := false
			box.Children(func() {
				check := ui.Checkbox(row.C.Part("pick"), &chosen, "").Label(item.name).Disabled(blocked)
				changed = check.Changed()
				ui.Text(row.C, item.name).Mono().Grow(1).MinWidth(0).Ellipsis().EllipsisTooltip(true)
				switch {
				case item.blocked:
					check.Tooltip(i18n.Shared(lang, "desktop.science.job.protectedHint"))
					ui.Text(row.C, i18n.Shared(lang, "desktop.science.job.protected")).Color(a.colors.Subtle).Shrink(0)
				case item.attempted && !item.copied:
					check.Tooltip(i18n.Shared(lang, "desktop.science.job.skipHint"))
					ui.Text(row.C, i18n.Shared(lang, "desktop.science.job.skipped")).Color(a.colors.Warning).Shrink(0)
				case item.copied && (inputs || !chosen):
					text := i18n.Shared(lang, "desktop.science.job.copied")
					if inputs {
						text = i18n.Shared(lang, "desktop.science.job.supplied")
					}
					ui.Text(row.C, text).Color(a.colors.Success).Shrink(0)
				case item.conflict:
					ui.Text(row.C, i18n.Shared(lang, "desktop.science.job.conflict")).Color(a.colors.Warning).Shrink(0)
				}
			})
			if !blocked && (changed || box.Clicked()) {
				row.C.After(func() { toggle(item.id) })
			}
		}).Scrollbars().Label(label).FillWidth().Height(scienceJobPreviewHeight(len(catalog.indices))).Shrink(0)
	})
}
