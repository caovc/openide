package workbench

import (
	"context"
	"net/url"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/desktop/internal/markdownhtml"
	"github.com/vivaui/viva/markdown"
	"github.com/vivaui/viva/ui"
)

// Pull request bodies are fetched on demand. Their renderer is shared
// with notebook cells but only GitHub opts into external HTTP(S) links.
type pullRequestMarkdown struct {
	markdownFragment
	source  string
	ready   bool
	pending bool
	closed  bool
	cancel  context.CancelFunc
}

func newPullRequestMarkdown(source string) *pullRequestMarkdown {
	text := &pullRequestMarkdown{source: source}
	return text
}

// Parsing and code tokenization use the same Core dialect and editor grammars as
// document previews. Only immutable input crosses the background boundary.
func (a *App) preparePullRequestMarkdown(text *pullRequestMarkdown) {
	if text.ready || text.pending || text.closed || text.source == "" {
		return
	}
	text.pending = true
	a.githubMarkdownQueue = append(a.githubMarkdownQueue, text)
}

// A paint with no input event must also render newly visible content. Viva's
// c.After is input-only, so start queued work at the normal end-of-frame hook.
func (a *App) endGitHubMarkdownFrame() {
	queued := a.githubMarkdownQueue
	a.githubMarkdownQueue = nil
	for _, text := range queued {
		a.renderPullRequestMarkdown(text)
	}
}

func (a *App) renderPullRequestMarkdown(text *pullRequestMarkdown) {
	if text.closed {
		return
	}
	p, source := a.project, text.source
	kernel, ok := a.kernel.(interface {
		RenderMarkdown(context.Context, string) (string, error)
	})
	registry := a.syntaxRegistry()
	text.cancel = a.background(p, markdownRenderTimeout, func(ctx context.Context) func(*App) {
		var doc markdown.Document
		if ok {
			html, err := kernel.RenderMarkdown(ctx, source)
			a.githubOperationFailedIn(ctx, "github_markdown_render", err)
			if err == nil {
				markdownhtml.ApplyHTML(&doc, html)
			} else {
				doc.Parse(source)
			}
		} else {
			doc.Parse(source)
		}
		tokens := hoverCodeTokens(ctx, registry, markdownCodeBlocks(&doc, ""))
		return func(a *App) {
			text.pending, text.ready = false, true
			text.cancel = nil
			if text.closed {
				return
			}
			text.doc, text.tokens, text.laid = doc, tokens, false
		}
	})
}

func (text *pullRequestMarkdown) close() {
	if text != nil {
		text.closed = true
		if text.cancel != nil {
			text.cancel()
		}
	}
}

func (a *App) drawPullRequestMarkdown(c ui.C, text *pullRequestMarkdown, label string) {
	if text == nil {
		return
	}
	a.preparePullRequestMarkdown(text)
	if !text.ready && text.source != "" {
		ui.Text(c, i18n.Shared(a.language(), "desktop.github.loading")).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle)
		return
	}

	if text.openLink == nil {
		text.openLink = a.openPullRequestMarkdownLink
	}
	a.drawMarkdownFragment(c, &text.markdownFragment, label, a.theme.Metrics.FontSizeS)
}

func (a *App) openPullRequestMarkdownLink(destination string) {
	if link, err := url.Parse(destination); err == nil && (link.Scheme == "https" || link.Scheme == "http") && link.Host != "" {
		a.openPullRequestInBrowser(link.String())
	}
}

// The field remains the only draft source. Editing is view state owned by the
// same create form or PR tab, so navigation and rendering cannot replace input.
type pullRequestMarkdownDraft struct {
	editing bool
	preview *pullRequestMarkdown
}

func (a *App) pullRequestMarkdownToggle(c ui.C, draft *pullRequestMarkdownDraft, disabled bool) {
	label, icon := i18n.Shared(a.language(), "desktop.github.markdown.edit"), icons.Pencil
	if draft.editing {
		label, icon = i18n.Shared(a.language(), "desktop.github.markdown.preview"), icons.Eye
	}
	if _, hit := a.toolIconButton(c, label, icon, draft.editing, disabled); hit {
		c.After(func() {
			a.performed("github.markdown.mode", surfaceButton)
			draft.editing = !draft.editing
		})
	}
}

func (a *App) drawPullRequestMarkdownDraft(c ui.C, field *ui.Field, draft *pullRequestMarkdownDraft, label string, height float32, disabled bool) {
	if draft.editing {
		ui.TextArea(c.Part("editor"), field, label, label).FillWidth().Height(height).Disabled(disabled)
		return
	}
	source := field.Text()
	if draft.preview == nil || draft.preview.source != source {
		draft.preview.close()
		draft.preview = newPullRequestMarkdown(source)
	}
	ui.Scroll(c.Part("preview")).Scrollbars().FillWidth().Height(height).Children(func() {
		if source == "" {
			ui.Text(c, i18n.Shared(a.language(), "desktop.github.markdown.empty")).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle)
			return
		}
		a.drawPullRequestMarkdown(c, draft.preview, label)
	})
}
