package workbench

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/documentio"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations/sasflow"
	"github.com/vivaui/viva/app"
)

func (a *App) sasFlowFileError(err error, saving bool) {
	if errors.Is(err, app.ErrCanceled) || errors.Is(err, context.Canceled) {
		return
	}
	a.operationFailed("sas_flow_file", documentLogError(err))
	lang := a.language()
	message := i18n.Shared(lang, "desktop.sasFlow.openFailed")
	if saving {
		message = i18n.Shared(lang, "desktop.sasFlow.saveFailed")
	}
	if errors.Is(err, sasflow.ErrLimit) || errors.Is(err, documentio.ErrTooLarge) {
		message = i18n.Shared(lang, "desktop.sasFlow.limit")
	}
	a.notifyError(message)
}

// An imported file replaces the editable document only. It has no run state,
// commands, or hooks that could start a session when it opens.
func (a *App) replaceSASFlow(p *project, name string, steps []sasflow.Step) {
	a.installSASFlow(p, name, steps, nil)
}

func (a *App) installSASFlow(p *project, name string, steps []sasflow.Step, links []sasflow.Link) {
	if !a.sasFlowProject(p) {
		return
	}
	v := &p.science.sasFlowView
	if v.locked() {
		return
	}
	ticket := core.NewOperation()
	v.pending = ticket
	apply := func(confirmed bool) {
		if !a.sasFlowProject(p) || v.pending != ticket {
			return
		}
		v.pending = ""
		if !confirmed {
			return
		}
		*v = sasFlowView{name: name, steps: steps, links: slices.Clone(links), revision: core.NewOperation(), listView: v.listView, wide: v.wide, compact: v.compact}
		v.selectStep(0)
	}
	if !v.dirty {
		apply(true)
		return
	}
	lang := a.language()
	a.prompts.queue = append(a.prompts.queue, &pluginPrompt{
		title: i18n.Shared(lang, "desktop.sasFlow.discard"), text: i18n.Shared(lang, "desktop.sasFlow.discardText"),
		actions:  []string{i18n.Shared(lang, "ui.cancel"), i18n.Shared(lang, "desktop.sasFlow.discardButton")},
		onAnswer: func(choice *int) { apply(choice != nil && *choice == 1) },
	})
}

func (a *App) openSASFlow(p *project) {
	if !a.sasFlowProject(p) || p.science.sasFlowView.locked() {
		return
	}
	v, lang := &p.science.sasFlowView, a.language()
	ticket := core.NewOperation()
	v.pending = ticket
	options := app.OpenFileOptions{Title: i18n.Shared(lang, "desktop.sasFlow.open"), Filters: []app.FileFilter{{Name: i18n.Shared(lang, "desktop.sasFlow.file"), Pattern: "*.json"}}}
	a.background(p, 0, func(ctx context.Context) func(*App) {
		paths, err := app.OpenFiles(options)
		var steps []sasflow.Step
		var links []sasflow.Link
		if err == nil && len(paths) > 0 && ctx.Err() == nil {
			var data []byte
			data, err = documentio.ReadFileLimit(paths[0], sasflow.MaxFileBytes)
			if err == nil {
				steps, links, err = sasflow.DecodeFlow(data)
			}
		}
		return func(a *App) {
			if !a.sasFlowProject(p) || v.pending != ticket {
				return
			}
			v.pending = ""
			if err != nil {
				a.sasFlowFileError(err, false)
			} else if len(paths) > 0 && steps != nil {
				a.installSASFlow(p, filepath.Base(paths[0]), steps, links)
			}
		}
	})
}

// The baseline must be captured before asking to replace a file. A file
// created or changed after that point causes a conflict instead of data loss.
type sasFlowSave struct {
	path           string
	data, baseline []byte
	exists         bool
}

func prepareSASFlowSave(path string, steps []sasflow.Step, links []sasflow.Link) (sasFlowSave, error) {
	if filepath.Ext(path) == "" {
		path += ".json"
	}
	if !strings.EqualFold(filepath.Ext(path), ".json") {
		return sasFlowSave{}, sasflow.ErrInvalid
	}
	data, err := sasflow.EncodeFlow(steps, links)
	if err != nil {
		return sasFlowSave{}, err
	}
	before, err := documentio.ReadFileLimit(path, sasflow.MaxFileBytes)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return sasFlowSave{}, err
	}
	return sasFlowSave{path: path, data: data, baseline: before, exists: err == nil}, nil
}

func (s sasFlowSave) write(ctx context.Context, replace bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !s.exists {
		return documentio.WriteMissingText(s.path, documentio.Bytes(s.data), sasflow.MaxFileBytes)
	}
	if !replace {
		return context.Canceled
	}
	return documentio.WriteGuardedText(s.path, documentio.Bytes(s.data), documentio.Bytes(s.baseline), nil, sasflow.MaxFileBytes)
}

func (a *App) saveSASFlow(p *project) {
	if !a.sasFlowProject(p) || p.science.sasFlowView.locked() {
		return
	}
	a.saveSASFlowAs(p, func(bool) {})
}

// Process shutdown approval never grants permission to discard an unsaved
// flow. A close can save a local copy without starting SAS or executing code.
func (a *App) confirmSASFlowExit(p *project, proceed, cancelled func()) {
	finish := func(ok bool) {
		if ok && a.project == p {
			proceed()
		} else if cancelled != nil {
			cancelled()
		}
	}
	v, lang := &p.science.sasFlowView, a.language()
	if a.project != p {
		finish(false)
		return
	}
	if v.editor != nil || v.pending != "" {
		a.notify(i18n.Shared(lang, "desktop.sasFlow.finishEdit"))
		finish(false)
		return
	}
	if !v.dirty {
		proceed()
		return
	}
	name := v.name
	if name == "" {
		name = i18n.Shared(lang, "desktop.sasFlow.untitled")
	}
	ticket := core.NewOperation()
	v.pending = ticket
	a.prompts.queue = append(a.prompts.queue, &pluginPrompt{
		title: i18n.Shared(lang, "desktop.sasFlow.closeTitle"),
		text:  i18n.SharedFormat(lang, "desktop.sasFlow.closeText", map[string]string{"name": name}),
		actions: []string{
			i18n.Shared(lang, "ui.cancel"),
			i18n.Shared(lang, "desktop.sasFlow.discardButton"),
			i18n.Shared(lang, "desktop.sasFlow.save"),
		},
		onAnswer: func(choice *int) {
			if a.project != p || v.pending != ticket {
				finish(false)
				return
			}
			v.pending = ""
			if choice != nil && *choice == 2 {
				a.saveSASFlowAs(p, finish)
				return
			}
			finish(choice != nil && *choice == 1)
		},
	})
}

func (a *App) saveSASFlowAs(p *project, done func(bool)) {
	v, lang := &p.science.sasFlowView, a.language()
	choose := v.chooseSavePath
	if choose == nil {
		choose = app.SaveFile
	}
	ticket := core.NewOperation()
	v.pending = ticket
	name := v.name
	if name == "" {
		name = i18n.Shared(lang, "desktop.sasFlow.filename")
	}
	options := app.SaveFileOptions{
		Title: i18n.Shared(lang, "desktop.sasFlow.save"), SuggestedName: name, DefaultExtension: "json",
		Filters: []app.FileFilter{{Name: i18n.Shared(lang, "desktop.sasFlow.file"), Pattern: "*.json"}},
	}
	steps := slices.Clone(v.steps)
	links := slices.Clone(v.links)
	a.background(p, 0, func(ctx context.Context) func(*App) {
		path, err := choose(options)
		var save sasFlowSave
		if err == nil && path != "" && ctx.Err() == nil {
			save, err = prepareSASFlowSave(path, steps, links)
		}
		return func(a *App) {
			if v.pending != ticket {
				done(false)
				return
			}
			if err != nil || save.path == "" {
				v.pending = ""
				if err != nil {
					a.sasFlowFileError(err, true)
				}
				done(false)
				return
			}
			a.confirmSASFlowSave(p, ticket, save, done)
		}
	})
}

func (a *App) confirmSASFlowSave(p *project, ticket string, save sasFlowSave, done func(bool)) {
	v, lang := &p.science.sasFlowView, a.language()
	write := func(replace bool) {
		if a.project != p || v.pending != ticket {
			done(false)
			return
		}
		if save.exists && !replace {
			v.pending = ""
			done(false)
			return
		}
		a.background(p, 0, func(ctx context.Context) func(*App) {
			err := save.write(ctx, replace)
			return func(a *App) {
				if v.pending != ticket {
					done(false)
					return
				}
				v.pending = ""
				if err != nil {
					a.sasFlowFileError(err, true)
					done(false)
					return
				}
				v.name, v.dirty = filepath.Base(save.path), false
				a.notifySuccess(i18n.SharedFormat(lang, "desktop.sasFlow.saved", map[string]string{"name": v.name}))
				done(true)
			}
		})
	}
	if !save.exists {
		write(false)
		return
	}
	a.prompts.queue = append(a.prompts.queue, &pluginPrompt{
		title: i18n.Shared(lang, "desktop.sasFlow.replace"), text: i18n.SharedFormat(lang, "desktop.sasFlow.replaceText", map[string]string{"path": save.path}),
		actions:  []string{i18n.Shared(lang, "ui.cancel"), i18n.Shared(lang, "desktop.sasFlow.replaceButton")},
		onAnswer: func(choice *int) { write(choice != nil && *choice == 1) },
	})
}
