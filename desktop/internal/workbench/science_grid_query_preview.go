package workbench

import (
	"context"
	"time"

	"github.com/caovc/openide/desktop/internal/editor/syntax"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/textview"
)

type gridQueryPreview struct {
	gridTextPage
	open      bool
	code      string
	highlight *ui.EffectState[*scienceCodeIndex, string]
	index     *scienceCodeIndex
}

// A partial string or comment would color the rest of a chunk incorrectly.
// Only highlight complete expressions that fit the same window as the viewer.
func (a *App) gridQueryColors(c ui.C, d *gridQueryPreview) {
	if len(d.code) > gridDetailBytes || d.index != nil {
		return
	}
	if d.highlight == nil {
		registry := a.syntaxRegistry()
		d.highlight = ui.NewEffectKeyed(func(ctx context.Context, code string) (*scienceCodeIndex, error) {
			ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
			defer cancel()
			lines := scienceCodeTokens(ctx, registry, scienceCodeLanguage(&integrations.R), code)
			index := &scienceCodeIndex{lines: make(map[int][]syntax.Token, len(lines))}
			for i, tokens := range lines {
				index.lines[i] = tokens
			}
			return index, nil
		})
	}
	ui.Effect(c, d.highlight, d.code)
	if result, err, ready := d.highlight.Take(); ready {
		if err != nil {
			a.backgroundFailed("grid_query_highlight", err)
		} else {
			d.index = result
		}
	}
}

func (a *App) scienceGridQueryPreview(c ui.C, g *scienceGrid) {
	d := g.queryPreview
	if d == nil {
		return
	}
	lang := a.language()
	title := i18n.Shared(lang, "desktop.science.grid.queryPreview.title")
	spec := ui.ModalSpec{Width: 760, Height: 400}
	ui.Modal(c, &d.open, title, spec, func() {
		ui.Column(c.Part("body")).Fill().Gap(8).Clip().Children(func() {
			ui.Wrap(c, i18n.Shared(lang, "desktop.science.grid.queryPreview.scope")).FillWidth().Shrink(0).Color(a.colors.Subtle)
			ui.Column(c.Part("expression")).FillWidth().MinHeight(0).Grow(1).Clip().Background(a.colors.Editor).Children(func() {
				a.gridQueryColors(c, d)
				var spans func(int, string, []textview.Span) []textview.Span
				if d.index != nil && len(d.index.lines) != 0 {
					spans = func(row int, line string, dst []textview.Span) []textview.Span {
						return a.scienceCodeSpans(d.index, row, line, dst)
					}
				}
				a.gridPagedText(c, &d.gridTextPage, d.code, title, spans)
			})
		})
	}, func() {
		if ui.Button(c.Part("close"), i18n.Shared(lang, "ui.close")).Outline().Clicked() {
			d.open = false
		}
		copyLabel := i18n.Shared(lang, "desktop.science.grid.queryPreview.copy")
		if ui.Button(c.Part("copy"), copyLabel).Icon(icons.Copy).Clicked() {
			a.copyMenuText(d.code)
		}
	})
	if !d.open {
		g.queryPreview = nil
	}
}
