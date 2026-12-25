package workbench

import (
	"context"
	"errors"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

type rWorkspaceFile struct{ question *pluginPrompt }

func (a *App) cancelRWorkspace(p *project) {
	if file := p.science.workspaceFile; file != nil {
		if file.question != nil {
			a.dropPrompt(file.question)
		}
		p.science.workspaceFile = nil
	}
}

// Release the reservation on picker failure or dismissal, but retain it
// across an in-flight transfer and its confirmation dialog.
func (a *App) finishRWorkspace(p *project, file *rWorkspaceFile) {
	if p.science.workspaceFile == file && file.question == nil && !p.science.busy {
		a.cancelRWorkspace(p)
	}
}

// Never start an interpreter or change the user's selected environment for
// a workspace file. A native dialog or confirmation can outlive its project.
func (a *App) canUseRWorkspace(p *project) bool {
	return a.rWorkspaceHost(p) && !p.science.rSessionDialogOpen()
}

func (a *App) rWorkspaceHost(p *project) bool {
	if !a.scienceProfileIdle(p) || !p.trust.allowed() || p.ctx == nil || p.ctx.Err() != nil {
		return false
	}
	s := &p.science
	return s.active() == &integrations.R && p.scienceProfile() == &integrations.R &&
		s.panels.objects.environment == "" && s.client != nil && s.client.ArkDirectory() != ""
}

func (a *App) rWorkspaceGuard(p *project) func() bool {
	s := &p.science
	file, c, session, revision, root := s.workspaceFile, s.client, s.rGeneration, p.trust.revision, p.root
	return func() bool {
		return a.rWorkspaceHost(p) && file == s.workspaceFile && s.client == c && s.rGeneration == session && p.trust.revision == revision && root == p.root
	}
}

func (a *App) rWorkspaceButton(c ui.C, p *project) {
	lang := a.language()
	open := ui.State[bool](c, "workspace-menu")
	enabled := a.canUseRWorkspace(p)
	label := i18n.Shared(lang, "desktop.science.rWorkspace.menu")
	hint := label
	if !enabled {
		hint = i18n.Shared(lang, "desktop.science.rWorkspace.hint")
		*open = false
	}
	anchor, clicked := a.iconButtonWithTooltip(c.Part("workspace"), label, hint, icons.Archive, *open, !enabled)
	if clicked {
		*open = !*open
	}
	if !*open {
		return
	}
	ui.Menu(c.Part("workspace-actions"), anchor, open, func(menu *ui.MenuItems) {
		current := a.rWorkspaceGuard(p)
		menu.Label(i18n.Shared(lang, "desktop.science.rWorkspace.title"))
		load := menu.Item(i18n.Shared(lang, "desktop.science.rWorkspace.open")).Icon(icons.FolderOpen)
		saveIcon := icons.Save
		if p.science.panels.objects.workspaceBlocked {
			saveIcon = icons.Lock
		}
		save := menu.Item(i18n.Shared(lang, "desktop.science.rWorkspace.save")).Icon(saveIcon).Disabled(len(p.science.objects) == 0)
		loading, saving := load.Clicked(), save.Clicked()
		if loading || saving {
			c.After(func() {
				if current() {
					a.chooseRWorkspace(p, saving, nativeRWorkspacePath)
				}
			})
		}
	})
}

func nativeRWorkspacePath(lang i18n.Language, saving bool) (string, error) {
	filters := []app.FileFilter{{Name: i18n.Shared(lang, "desktop.science.rWorkspace.files"), Pattern: "*.RData;*.rdata;*.Rdata;*.rda;*.Rda;*.RDA"}}
	if saving {
		return app.SaveFile(app.SaveFileOptions{Title: i18n.Shared(lang, "desktop.science.rWorkspace.save"), SuggestedName: "workspace.RData", DefaultExtension: "RData", Filters: filters})
	}
	names, err := app.OpenFiles(app.OpenFileOptions{Title: i18n.Shared(lang, "desktop.science.rWorkspace.open"), Filters: filters, ShowHiddenFiles: true})
	if err != nil || len(names) != 1 {
		return "", err
	}
	return names[0], nil
}

func (a *App) chooseRWorkspace(p *project, saving bool, choose func(i18n.Language, bool) (string, error)) {
	if !a.canUseRWorkspace(p) || len(a.prompts.queue) != 0 || saving && len(p.science.objects) == 0 {
		return
	}
	if saving && p.science.panels.objects.workspaceBlocked {
		a.notifyError(i18n.Shared(a.language(), "desktop.science.rWorkspace.private"))
		return
	}
	file := &rWorkspaceFile{}
	p.science.workspaceFile = file
	current := a.rWorkspaceGuard(p)
	lang, root, recovery := a.language(), p.root, a.recovery
	a.background(p, 0, func(context.Context) func(*App) {
		path, err := choose(lang, saving)
		implicit := saving && path != "" && filepath.Ext(path) == ""
		if implicit {
			path += ".RData"
		}
		valid := datasession.WorkspaceImage(path)
		if valid && saving && recovery != nil {
			_, draft, readErr := recovery.store.Load(root, path)
			valid = !draft && readErr == nil
		}
		return func(a *App) {
			if p.science.workspaceFile != file {
				return
			}
			defer a.finishRWorkspace(p, file)
			if a.project != p || a.closingProject || errors.Is(err, app.ErrCanceled) || errors.Is(err, context.Canceled) || path == "" && err == nil {
				return
			}
			if !current() || len(a.prompts.queue) != 0 {
				a.notify(i18n.Shared(a.language(), "desktop.science.rWorkspace.changed"))
				return
			}
			if !valid || err != nil || saving && (p.docs.opening[path] || p.docs.byPath(path) != nil) {
				a.notifyError(i18n.Shared(a.language(), "desktop.science.rWorkspace.invalid"))
				return
			}
			if saving {
				a.sendScience(p, datasession.Request{Op: "workspaceSave", WorkspacePath: path, WorkspaceNewFile: implicit, Silent: true})
				return
			}
			// Unserializing an .RData file can load namespaces and run code.
			// Get explicit consent before examining even the object names.
			question := &pluginPrompt{
				title:   i18n.Shared(lang, "desktop.science.rWorkspace.openTitle"),
				text:    i18n.SharedFormat(lang, "desktop.science.rWorkspace.openWarning", map[string]string{"file": strconv.Quote(path)}),
				actions: []string{i18n.Shared(lang, "desktop.science.rWorkspace.preview"), i18n.Shared(lang, "ui.cancel")},
				onAnswer: func(answer *int) {
					file.question = nil
					defer a.finishRWorkspace(p, file)
					if answer == nil || *answer != 0 {
						return
					}
					if current() {
						a.sendScience(p, datasession.Request{Op: "workspacePreview", WorkspacePath: path, Silent: true})
					} else if a.project == p && !a.closingProject {
						a.notify(i18n.Shared(lang, "desktop.science.rWorkspace.changed"))
					}
				},
			}
			file.question = question
			a.prompts.queue = append(a.prompts.queue, question)
		}
	})
}

func workspaceNames(names []string) string {
	quoted := make([]string, len(names))
	for i, name := range names {
		quoted[i] = strconv.Quote(name)
	}
	return strings.Join(quoted, ", ")
}

func (a *App) reviewRWorkspace(p *project, path string, info *datasession.WorkspaceSummary) {
	file := p.science.workspaceFile
	if !a.rWorkspaceHost(p) || info == nil || file == nil {
		a.cancelRWorkspace(p)
		return
	}
	current, lang := a.rWorkspaceGuard(p), a.language()
	fresh := info.Count - info.Conflicts
	text := i18n.SharedFormat(lang, "desktop.science.rWorkspace.summary", map[string]string{
		"file": strconv.Quote(filepath.Base(path)), "count": strconv.Itoa(info.Count),
		"new": strconv.Itoa(fresh), "conflicts": strconv.Itoa(info.Conflicts),
	})
	if len(info.Examples) > 0 {
		text += "\n\n" + i18n.SharedFormat(lang, "desktop.science.rWorkspace.new", map[string]string{"names": workspaceNames(info.Examples)})
	}
	if len(info.Duplicates) > 0 {
		text += "\n" + i18n.SharedFormat(lang, "desktop.science.rWorkspace.same", map[string]string{"names": workspaceNames(info.Duplicates)})
	}
	if info.Protected > 0 {
		text += "\n\n" + i18n.SharedFormat(lang, "desktop.science.rWorkspace.locked", map[string]string{"protected": strconv.Itoa(info.Protected)})
	}
	var actions []string
	add, replace := -1, -1
	if fresh > 0 {
		add = len(actions)
		actions = append(actions, i18n.Shared(lang, "desktop.science.rWorkspace.add"))
	}
	if info.Conflicts > 0 && info.Protected == 0 {
		replace = len(actions)
		actions = append(actions, i18n.Shared(lang, "desktop.science.rWorkspace.replace"))
	}
	// Last action receives initial focus. Enter cannot overwrite bindings.
	actions = append(actions, i18n.Shared(lang, "ui.cancel"))
	ticket := info.ID
	question := &pluginPrompt{
		title: i18n.Shared(lang, "desktop.science.rWorkspace.review"), text: text, actions: actions,
		onAnswer: func(answer *int) {
			file.question = nil
			defer a.finishRWorkspace(p, file)
			if !current() {
				if a.project == p && !a.closingProject && answer != nil {
					a.notify(i18n.Shared(lang, "desktop.science.rWorkspace.changed"))
				}
				return
			}
			req := datasession.Request{Op: "workspaceCancel", WorkspaceID: ticket, Silent: true}
			if answer != nil && *answer >= 0 && (*answer == add || *answer == replace) {
				req.Op = "workspaceApply"
				req.WorkspaceReplace = *answer == replace
			}
			a.sendScience(p, req)
		},
	}
	file.question = question
	a.prompts.queue = append(a.prompts.queue, question)
}

func rWorkspaceError(lang i18n.Language, code string) string {
	switch code {
	case "workspaceFile":
		return i18n.Shared(lang, "desktop.science.rWorkspace.invalid")
	case "workspaceLimit":
		return i18n.Shared(lang, "desktop.science.rWorkspace.limit")
	case "workspaceStream":
		return i18n.Shared(lang, "desktop.science.rWorkspace.stream")
	case "workspaceNames":
		return i18n.Shared(lang, "desktop.science.rWorkspace.names")
	case "workspacePrivate":
		return i18n.Shared(lang, "desktop.science.rWorkspace.private")
	}
	return ""
}

func (a *App) receiveRWorkspace(p *project, req datasession.Request, r datasession.Response) {
	if a.project != p || req.Op == "workspaceCancel" {
		return
	}
	// A close can still be abandoned at the next save prompt. Reconcile
	// an accepted merge and release any unreviewed preview in either case.
	if req.Op == "workspaceApply" && r.OK && r.Workspace != nil {
		if r.Workspace.Count > 0 {
			p.science.tables.markStale()
		}
		if r.Workspace.CatalogOmitted {
			p.science.consoleIndex = integrations.ConsoleIndex{}
			p.science.panels.suggestions.close()
		}
	}
	if a.closingProject {
		a.cancelRWorkspace(p)
		return
	}
	lang := a.language()
	if !r.OK || r.Workspace == nil {
		message := rWorkspaceError(lang, r.ErrorCode)
		if message == "" {
			message = i18n.Shared(lang, "desktop.science.rWorkspace.failed")
		}
		a.notifyError(message)
		return
	}
	count := strconv.Itoa(r.Workspace.Count)
	switch req.Op {
	case "workspacePreview":
		a.reviewRWorkspace(p, req.WorkspacePath, r.Workspace)
	case "workspaceApply":
		if r.Workspace.CatalogOmitted {
			a.notify(i18n.SharedFormat(lang, "desktop.science.rWorkspace.noCatalog", map[string]string{"count": count}))
			return
		}
		a.notifySuccess(i18n.SharedFormat(lang, "desktop.science.rWorkspace.loaded", map[string]string{"count": count}))
	case "workspaceSave":
		a.notifySuccess(i18n.SharedFormat(lang, "desktop.science.rWorkspace.saved", map[string]string{"count": count, "file": strconv.Quote(filepath.Base(req.WorkspacePath))}))
	}
}
