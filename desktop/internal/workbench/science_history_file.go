package workbench

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/caovc/openide/desktop/internal/documentio"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/caovc/openide/integrations/rcode"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

// Native dialogs can return after a session was restarted or a project was
// closed. A file operation belongs to the console that chose it. The picker
// is the only way to specify a file; opening a project never reads history.
type scienceHistoryFile struct {
	root              string
	generation, trust uint64
	snapshot          []string
	cancel            context.CancelFunc
	question          *pluginPrompt
}

type historyFileData struct {
	path     string
	incoming rcode.HistoryFile
	export   documentio.Bytes
	expected documentio.Baseline
}

var errHistoryDocument = errors.New("R history has an editor draft")

func (a *App) cancelHistoryFile(p *project) {
	h := &p.science.panels.historyPane
	if f := h.file; f != nil {
		f.cancel()
		if f.question != nil {
			a.dropPrompt(f.question)
		}
		h.file = nil
	}
}

func canReadHistory(v *sciencePanels) bool {
	editor := v.prompt.GetEditor()
	return !v.historyPane.confirming && v.historyPane.file == nil && (editor == nil || !editor.CompositionActive())
}

func (a *App) historyFileButtons(c ui.C, p *project) bool {
	v, lang := &p.science.panels, a.language()
	load := i18n.Shared(lang, "desktop.science.history.loadFile")
	save := i18n.Shared(lang, "desktop.science.history.saveFile")
	enabled := canReadHistory(v)
	if _, clicked := a.toolIconButton(c.Part("load-history"), load, icons.FolderOpen, false, !enabled); clicked {
		a.performed("science.history.load", surfaceButton)
		c.After(func() { a.chooseHistoryFile(p, false, nativeHistoryPath) })
		return true
	}
	if _, clicked := a.toolIconButton(c.Part("save-history"), save, icons.Save, false, !enabled || len(v.history) == 0); clicked {
		a.performed("science.history.save", surfaceButton)
		c.After(func() { a.chooseHistoryFile(p, true, nativeHistoryPath) })
		return true
	}
	return false
}

func nativeHistoryPath(lang i18n.Language, saving bool) (string, error) {
	filters := []app.FileFilter{{Name: i18n.Shared(lang, "desktop.science.history.files"), Pattern: "*.Rhistory;*.rhistory"}}
	if saving {
		return app.SaveFile(app.SaveFileOptions{Title: i18n.Shared(lang, "desktop.science.history.saveFile"), SuggestedName: "history.Rhistory", DefaultExtension: "Rhistory", Filters: filters})
	}
	paths, err := app.OpenFiles(app.OpenFileOptions{Title: i18n.Shared(lang, "desktop.science.history.loadFile"), Filters: filters, ShowHiddenFiles: true})
	if err != nil || len(paths) != 1 {
		return "", err
	}
	return paths[0], nil
}

// Preserve an existing empty file as a non-nil baseline. Neither a new
// destination nor an existing one can change while consent is pending.
func prepareHistoryFile(path string, history []string, saving bool) (historyFileData, error) {
	var data historyFileData
	if saving && filepath.Ext(path) == "" {
		path += ".Rhistory"
	}
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || !strings.EqualFold(filepath.Ext(path), ".Rhistory") ||
		strings.IndexFunc(path, unicode.IsControl) >= 0 {
		return data, rcode.ErrHistoryText
	}
	data.path = path
	bytes, err := documentio.ReadFileLimit(path, rcode.MaxHistoryFile)
	if !saving {
		if err == nil {
			data.incoming, err = rcode.ParseHistory(bytes)
		}
		return data, err
	}
	if err == nil {
		data.expected = documentio.Bytes(bytes)
	} else if !errors.Is(err, os.ErrNotExist) {
		return data, err
	}
	data.export, err = rcode.EncodeHistory(history)
	return data, err
}

func (a *App) historyFileFailed(err error) {
	if errors.Is(err, app.ErrCanceled) || errors.Is(err, context.Canceled) {
		return
	}
	lang := a.language()
	message := i18n.Shared(lang, "desktop.science.history.fileFailed")
	switch {
	case errors.Is(err, rcode.ErrHistoryText), errors.Is(err, documentio.ErrTooLarge):
		message = i18n.Shared(lang, "desktop.science.history.invalidFile")
	case errors.Is(err, errHistoryDocument):
		message = i18n.Shared(lang, "desktop.science.history.openDocument")
	}
	// Never send filenames, parser input or commands to the operation log.
	a.operationRejected("science_history_file", "unavailable")
	a.notifyError(message)
}

func (a *App) chooseHistoryFile(p *project, saving bool, choose func(i18n.Language, bool) (string, error)) {
	if p == nil || p != a.project || a.closingProject || p.remote != nil || p.standalone ||
		p.scienceProfile() != &integrations.R || p.science.active() != &integrations.R || p.trust.asking {
		return
	}
	v := &p.science.panels
	if !canReadHistory(v) || saving && len(v.history) == 0 {
		return
	}
	ctx, cancel := context.WithCancel(p.ctx)
	f := &scienceHistoryFile{root: p.root, generation: p.science.rGeneration, trust: p.trust.revision, snapshot: slices.Clone(v.history), cancel: cancel}
	v.historyPane.file = f
	lang := a.language()
	a.background(p, 0, func(context.Context) func(*App) {
		path, err := choose(lang, saving)
		var data historyFileData
		if err == nil && path != "" && ctx.Err() == nil {
			data, err = prepareHistoryFile(path, f.snapshot, saving)
		}
		return func(a *App) {
			if !a.currentHistoryFile(p, f) {
				return
			}
			if err != nil || data.path == "" {
				a.cancelHistoryFile(p)
				if err != nil {
					a.historyFileFailed(err)
				}
				return
			}
			a.confirmHistoryFile(p, f, data, ctx)
		}
	})
}

func (a *App) currentHistoryFile(p *project, f *scienceHistoryFile) bool {
	if a.project != p || p.science.panels.historyPane.file != f {
		return false
	}
	if p.root != f.root || a.closingProject || p.scienceProfile() != &integrations.R ||
		p.science.active() != &integrations.R || p.science.rGeneration != f.generation || p.trust.revision != f.trust {
		a.cancelHistoryFile(p)
		return false
	}
	return true
}

func (a *App) confirmHistoryFile(p *project, f *scienceHistoryFile, data historyFileData, ctx context.Context) {
	lang := a.language()
	name := filepath.Base(data.path)
	saving := data.export != nil
	title := i18n.Shared(lang, "desktop.science.history.loadFile")
	action := i18n.Shared(lang, "desktop.science.history.merge")
	var message string
	if saving {
		title = i18n.Shared(lang, "desktop.science.history.saveFile")
		action = i18n.Shared(lang, "desktop.science.history.save")
		message = i18n.SharedFormat(lang, "desktop.science.history.saveSummary", map[string]string{"count": strconv.Itoa(len(f.snapshot)), "name": name})
		if data.expected != nil {
			message += "\n" + i18n.Shared(lang, "desktop.science.history.overwrite")
		}
	} else {
		in := &data.incoming
		if len(in.Commands) > 0 && len(f.snapshot) > 0 && f.snapshot[len(f.snapshot)-1] == in.Commands[0] {
			in.Commands = in.Commands[1:]
		}
		if len(in.Commands) == 0 {
			a.cancelHistoryFile(p)
			if in.Oversize > 0 {
				a.notify(i18n.SharedFormat(lang, "desktop.science.history.oversize", map[string]string{"count": strconv.Itoa(in.Oversize)}))
			} else {
				a.notify(i18n.Shared(lang, "desktop.science.history.none"))
			}
			return
		}
		removed := max(0, len(f.snapshot)+len(in.Commands)-rcode.MaxHistoryEntries)
		message = i18n.SharedFormat(lang, "desktop.science.history.loadSummary", map[string]string{
			"name": name, "count": strconv.Itoa(len(in.Commands)), "removed": strconv.Itoa(removed),
			"older": strconv.Itoa(in.Earlier), "oversize": strconv.Itoa(in.Oversize)})
	}
	q := &pluginPrompt{title: title, text: message, actions: []string{i18n.Shared(lang, "ui.cancel"), action}}
	q.onAnswer = func(choice *int) {
		if !a.currentHistoryFile(p, f) {
			return
		}
		f.question = nil
		if choice == nil || *choice != 1 {
			a.cancelHistoryFile(p)
			return
		}
		v := &p.science.panels
		editor := v.prompt.GetEditor()
		if !slices.Equal(f.snapshot, v.history) || editor != nil && editor.CompositionActive() {
			a.cancelHistoryFile(p)
			a.notify(i18n.Shared(lang, "desktop.science.history.changed"))
			return
		}
		if saving {
			a.writeHistoryFile(p, f, data, ctx)
			return
		}
		a.cancelHistoryFile(p)
		for _, code := range data.incoming.Commands {
			v.appendHistory(code)
		}
		v.suggestions.close()
		v.search = scienceConsoleSearch{}
		v.historyPane.query = ""
		v.historyPane.filter(v.history)
		a.notifySuccess(i18n.SharedFormat(lang, "desktop.science.history.loaded", map[string]string{"count": strconv.Itoa(len(data.incoming.Commands))}))
	}
	f.question = q
	a.prompts.queue = append(a.prompts.queue, q)
}

func (a *App) writeHistoryFile(p *project, f *scienceHistoryFile, data historyFileData, ctx context.Context) {
	d := p.docs.byPath(data.path)
	if p.docs.opening[data.path] || d != nil && (d.saving || d.conflicted || d.conflictMissing || d.editorComposing() || d.dirty()) {
		a.cancelHistoryFile(p)
		a.historyFileFailed(errHistoryDocument)
		return
	}
	recovery := a.recovery
	a.background(p, 0, func(context.Context) func(*App) {
		var err error
		if recovery != nil {
			if _, draft, readErr := recovery.store.Load(f.root, data.path); readErr != nil || draft {
				err = errHistoryDocument
			}
		}
		if err == nil {
			err = documentio.WriteAtomicText(ctx, data.path, data.export, data.expected, rcode.MaxHistoryFile)
		}
		return func(a *App) {
			if !a.currentHistoryFile(p, f) {
				return
			}
			a.cancelHistoryFile(p)
			if err != nil {
				a.historyFileFailed(err)
				return
			}
			a.notifySuccess(i18n.SharedFormat(a.language(), "desktop.science.history.saved", map[string]string{"name": filepath.Base(data.path)}))
		}
	})
}
