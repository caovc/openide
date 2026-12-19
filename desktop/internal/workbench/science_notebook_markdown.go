package workbench

import (
	"context"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/desktop/internal/markdownhtml"
	"github.com/caovc/openide/desktop/internal/shortcuts"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"
	"github.com/vivaui/viva/markdown"
	"github.com/vivaui/viva/ui"
)

// One preview per notebook. The source field stays mounted so that
// selection, undo and IME composition remain in the original editor.
type notebookMarkdownState struct {
	enabled bool
	page    *notebookMarkdownPage
}

type notebookMarkdownPage struct {
	source  string
	cancel  context.CancelFunc
	content *markdownFragment
	failed  bool
}

func (s *notebookMarkdownState) clear() {
	if s.page != nil && s.page.cancel != nil {
		s.page.cancel()
	}
	s.page = nil
}

func (s *notebookMarkdownState) toggle() {
	s.enabled = !s.enabled
	if !s.enabled {
		s.clear()
	}
}

// Reuse the workbench's native Markdown dialect. Input here is passive
// document text: no web view, external or local assets, browser actions,
// fenced block evaluation, package loading or calls to a kernel.
func (a *App) notebookMarkdownPage(p *project, d *document, v *scienceNotebook, source string) *notebookMarkdownPage {
	s := &v.markdown
	if s.page != nil && s.page.source == source {
		return s.page
	}
	editing := s.page != nil
	s.clear()
	page := &notebookMarkdownPage{source: source}
	s.page = page
	if strings.TrimSpace(source) == "" || !notebookMarkdownFits(source) {
		return page
	}
	registry := a.syntaxRegistry()
	timeout := func(a *App) {
		if a.project == p && s.page == page && v.current(p, d) {
			page.cancel = nil
			page.failed = true
		}
	}
	page.cancel = a.background(p, markdownRenderTimeout, func(ctx context.Context) func(*App) {
		if editing {
			timer := time.NewTimer(120 * time.Millisecond)
			defer timer.Stop()
			select {
			case <-ctx.Done():
				return timeout
			case <-timer.C:
			}
		}
		var parsed markdown.Document
		parsed.Parse(source)
		if ctx.Err() != nil {
			return timeout
		}
		text := &markdownFragment{}
		markdownhtml.Apply(&text.doc, &parsed, source)
		text.tokens = hoverCodeTokens(ctx, registry, markdownCodeBlocks(&text.doc, ""))
		if ctx.Err() != nil {
			return timeout
		}
		return func(a *App) {
			if a.project != p || s.page != page || !s.enabled || !v.current(p, d) || !v.selected() || v.book.Cells[v.index].Source != source {
				return
			}
			page.content = text
			page.cancel = nil
		}
	})
	return page
}

// Bound the amount of text and the tallest possible layout on the UI
// thread independently from the notebook file and cell editing limits.
func notebookMarkdownFits(source string) bool {
	return len(source) <= 64<<10 && strings.Count(source, "\n") < 2048 && utf8.ValidString(source)
}

func (a *App) notebookMarkdownButton(c ui.C, p *project, d *document, v *scienceNotebook) {
	label := i18n.Shared(a.language(), "desktop.science.notebook.preview")
	if v.markdown.enabled {
		label = i18n.Shared(a.language(), "desktop.science.notebook.hidePreview")
	}
	keys := shortcuts.Keycaps(keymap.Chord{Modifiers: keymap.Primary, Key: gfx.KeyEnter})
	tip := i18n.SharedFormat(a.language(), "desktop.science.rExecution.actionKeys", map[string]string{"action": label, "keys": keys})
	if _, hit := a.iconButtonWithTooltip(c.Part("preview"), label, tip, icons.Eye, v.markdown.enabled, d.editorComposing()); hit {
		c.After(func() {
			if a.project == p && d.visibleNotebook(p) == v && v.book.Cells[v.index].Kind == "markdown" && a.flushNotebook(p, d, v) {
				p.docs.group = d.group
				v.markdown.toggle()
				v.focus = true
				a.performed("science.notebook.preview", surfaceButton)
			}
		})
	}
}

func (a *App) drawNotebookMarkdown(c ui.C, p *project, d *document, v *scienceNotebook) {
	page := a.notebookMarkdownPage(p, d, v, v.book.Cells[v.index].Source)
	c = c.Key("preview-" + strconv.Itoa(v.index))
	label := i18n.Shared(a.language(), "desktop.science.notebook.preview")
	ui.Row(c).Height(1).FillWidth().Shrink(0).Background(a.colors.Line)
	ui.Column(c).Grow(1).Basis(0).MinHeight(0).MinWidth(0).FillWidth().Clip().Children(func() {
		if page.content == nil {
			message := i18n.Shared(a.language(), "desktop.science.notebook.working")
			if page.cancel == nil {
				message = i18n.Shared(a.language(), "desktop.science.notebook.emptyPreview")
				if page.failed {
					message = i18n.Shared(a.language(), "desktop.science.notebook.previewTimeout")
				} else if !notebookMarkdownFits(page.source) {
					message = i18n.Shared(a.language(), "desktop.science.notebook.previewLimit")
				}
			}
			a.panelMessage(c, message, a.colors.Subtle)
			return
		}
		ui.Scroll(c.Part("rendered")).Scrollbars().Fill().Children(func() {
			ui.Column(c).PadSides(8, 12, 12, 12).FillWidth().MinWidth(0).Children(func() {
				a.drawMarkdownFragment(c, page.content, label, a.theme.Metrics.FontSizeM)
			})
		})
	})
}
