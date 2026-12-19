package workbench

import (
	"context"
	"errors"
	"time"

	"github.com/caovc/openide/desktop/internal/editorview"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/rformat"
	"github.com/caovc/openide/integrations"
)

type scienceAirFormat struct {
	cancel context.CancelFunc
}

func (d *document) cancelAirFormat() {
	if task := d.rFormat; task != nil {
		d.rFormat = nil
		task.cancel()
	}
}

func (p *project) cancelAirFormats() {
	for _, d := range p.docs.list {
		d.cancelAirFormat()
	}
}

// Air is an optional local formatter. It never opens an R session or
// participates in Ark's completion, execution or debugger channels.
func (a *App) startAirFormatting(p *project, d *document, selection bool) bool {
	exe := a.settings.Science.AirExecutable
	if exe == "" || scienceSource(p, d) != &integrations.R {
		return false
	}
	if p != a.project || a.closingProject || d.view.ReadOnly() || d.caretView().IsComposing() {
		return true
	}
	view := d.caretView()
	if view.ReadOnly() {
		return true
	}
	if d.scratch || d.path == "" {
		a.notifyError(i18n.Shared(a.language(), "desktop.science.air.scope"))
		return true
	}
	snapshot := d.view.TextSnapshot()
	if d.large || snapshot.Len() > rformat.MaxInput {
		a.notifyError(i18n.Shared(a.language(), "desktop.science.air.tooLarge"))
		return true
	}
	if view.HasExtraCarets() {
		a.notifyError(i18n.Shared(a.language(), "desktop.science.air.selection"))
		return true
	}
	anchor, caret := view.SelectionOffsets()
	path, root, revision := d.path, p.root, d.view.Revision()
	current := func() bool {
		if a.project != p || a.closingProject || p.root != root || p.docs.find(d.id) != d ||
			d.path != path || d.view.Revision() != revision || a.selectedEditorDocument() != d ||
			d.caretView() != view || d.view.ReadOnly() || view.ReadOnly() || view.IsComposing() || view.HasExtraCarets() ||
			a.settings.Science.AirExecutable != exe {
			return false
		}
		start, end := view.SelectionOffsets()
		return start == anchor && end == caret
	}
	a.requireProjectTrust(p, func() {
		if !current() || !p.trust.allowed() {
			return
		}
		trust := p.trust.revision
		d.cancelAirFormat()
		a.closeSemanticHover()
		a.closeSemanticCompletion()
		a.cancelSemanticKind(pluginSemanticFormatting)
		a.cancelSemanticKind(pluginSemanticRangeFormatting)
		if a.semantics.project == p && a.semantics.documentID == d.id {
			a.semantics.deferred = nil
		}
		job := &scienceAirFormat{}
		d.rFormat = job
		request := rformat.Request{Root: root, Path: path, Executable: exe, Trusted: p.trust.allowed}
		job.cancel = a.background(p, 15*time.Second, func(ctx context.Context) func(*App) {
			source := snapshot.String()
			input := rformat.Edit{Text: source, Anchor: anchor, Caret: caret}
			if !selection {
				input.Anchor = caret
			}
			result, err := request.Edit(ctx, input)
			var change editorview.TextChange
			changed := err == nil && result.Text != source
			if changed {
				change = editorview.PrepareTextChange(snapshot, result.Text, result.Caret)
			}
			return func(a *App) {
				if d.rFormat != job {
					return
				}
				d.rFormat = nil
				if !current() || !p.trust.allowed() || p.trust.revision != trust {
					return
				}
				if err != nil {
					if !errors.Is(err, context.Canceled) {
						a.operationFailed("science_air_format", err)
						a.notifyError(airFormatError(a.language(), err))
					}
					return
				}
				if !changed {
					a.notifyInfo(i18n.Shared(a.language(), "desktop.semantics.formatNothing"))
					return
				}
				if view.ApplyTextChange(change) && result.Anchor != result.Caret {
					view.SetSelection(result.Anchor, result.Caret)
				}
			}
		})
	})
	return true
}

func airFormatError(lang i18n.Language, err error) string {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return i18n.Shared(lang, "desktop.science.air.timedOut")
	case errors.Is(err, rformat.ErrScope):
		return i18n.Shared(lang, "desktop.science.air.scope")
	case errors.Is(err, rformat.ErrSelection):
		return i18n.Shared(lang, "desktop.science.air.selection")
	case errors.Is(err, rformat.ErrDirective):
		return i18n.Shared(lang, "desktop.science.air.directive")
	case errors.Is(err, rformat.ErrTooLarge):
		return i18n.Shared(lang, "desktop.science.air.tooLarge")
	case errors.Is(err, rformat.ErrUnavailable):
		return i18n.Shared(lang, "desktop.science.air.unavailable")
	default:
		return i18n.Shared(lang, "desktop.science.air.failed")
	}
}
