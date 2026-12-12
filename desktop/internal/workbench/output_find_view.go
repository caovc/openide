package workbench

import (
	"strconv"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/textview"
)

// outputFindBar declares the find bar above an output console: query input,
// match count, previous/next navigation, match options popover, and close button.
func (a *App) outputFindBar(c ui.C, p *project, f *outputFind, output outputFindSource, view *textview.View) {
	if f == nil || !f.open {
		return
	}
	a.refreshOutputFind(p, f, output, view)
	f.controls = f.controls[:0]
	lang := a.language()
	n := len(f.matches)

	ui.Container(c).FillWidth().MinWidth(0).Shrink(0).Background(a.colors.Panel).Children(func() {
		line := func(part string) ui.Box {
			return ui.Row(c.Part(part)).FillWidth().Height(logToolbarHeight).Shrink(0).Items(ui.Center).Gap(4).PadX(6)
		}
		query := func() {
			queryID := ui.ID(c.Part("query"))
			f.queryID = queryID
			if f.focus {
				c.Canvas().RequestFocus(queryID)
				f.focus = false
			}
			placeholder := i18n.Shared(lang, "desktop.runFind.field")
			ui.TextField(c, &f.query, placeholder, placeholder, ui.WithID(queryID)).
				Icon(icons.Search).Grow(1).Basis(0).MinWidth(0).
				OnKey(func(event gfx.KeyEvent) gfx.EventResult {
					if editor := f.query.GetEditor(); event.Release || editor != nil && editor.CompositionActive() {
						return gfx.EventResult{}
					}
					if event.Key == gfx.KeyEscape {
						a.closeOutputFind(f, surfaceShortcut)
						return gfx.EventResult{Handled: true, Repaint: true}
					}
					if event.Key == gfx.KeyEnter {
						by := 1
						if event.Modifiers&gfx.ModifierShift != 0 {
							by = -1
						}
						a.stepOutputFind(f, view, by)
						return gfx.EventResult{Handled: true, Repaint: true}
					}
					return gfx.EventResult{}
				})
		}
		controls := func() {
			count := outputFindCountText(lang, f)
			ui.Text(c, count).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).
				MinWidth(0).Shrink(1).Ellipsis().EllipsisTooltip(true)

			prevBtn, prevClicked := a.gitToolButton(c.Part("prev"), i18n.Shared(lang, "desktop.editorFind.previous"), icons.ArrowUp, false, f.pending || n == 0)
			f.controls = append(f.controls, prevBtn.N().ID)
			if prevClicked {
				c.After(func() { a.stepOutputFind(f, view, -1) })
			}

			nextBtn, nextClicked := a.gitToolButton(c.Part("next"), i18n.Shared(lang, "desktop.editorFind.next"), icons.ArrowDown, false, f.pending || n == 0)
			f.controls = append(f.controls, nextBtn.N().ID)
			if nextClicked {
				c.After(func() { a.stepOutputFind(f, view, 1) })
			}

			optionsActive := f.matchCase || f.word || f.regex
			optBtn, optClicked := a.gitToolButton(c.Part("options"), i18n.Shared(lang, "native.searchOptions"), icons.Settings, optionsActive, false)
			f.controls = append(f.controls, optBtn.N().ID)
			if optClicked {
				f.optionsOpen = !f.optionsOpen
			}
			ui.Popover(c.Part("options-popover"), optBtn, &f.optionsOpen, ui.PopoverSpec{Align: ui.End, Width: 200}, func() {
				for _, opt := range []struct {
					key   string
					label string
					value *bool
				}{
					{"case", i18n.Shared(lang, "desktop.editorFind.case"), &f.matchCase},
					{"word", i18n.Shared(lang, "desktop.editorFind.word"), &f.word},
					{"regex", i18n.Shared(lang, "desktop.editorFind.regex"), &f.regex},
				} {
					ui.Checkbox(c.Part(opt.key), opt.value, opt.label)
				}
			})
		}
		closeButton := func() {
			closeBtn, closeClicked := a.gitToolButton(c.Part("close"), i18n.Shared(lang, "desktop.editorFind.close"), icons.X, false, false)
			f.controls = append(f.controls, closeBtn.N().ID)
			if closeClicked {
				c.After(func() { a.closeOutputFind(f, surfaceButton) })
			}
		}
		if c.AtLeast(ui.Width(300)) {
			line("row").Children(func() {
				query()
				controls()
				closeButton()
			})
		} else {
			line("row").Children(func() {
				query()
				closeButton()
			})
			line("navigation").Height(shellHideSize + 3).Justify(ui.End).Children(controls)
		}

		if f.failure != "" {
			ui.Row(c.Part("error")).FillWidth().PadSides(0, 8, 4, 8).Children(func() {
				ui.Wrap(c, outputFindFailure(lang, f.failure)).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Deleted)
			})
		} else if f.truncated {
			ui.Row(c.Part("truncated")).FillWidth().PadSides(0, 8, 4, 8).Children(func() {
				ui.Wrap(c, i18n.Shared(lang, "desktop.runFind.tooMany")).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle)
			})
		}
		ui.Divider(c)
	})
}

func outputFindCountText(lang i18n.Language, f *outputFind) string {
	if f.pending {
		return i18n.Shared(lang, "desktop.editorFind.loading")
	}
	n := len(f.matches)
	current := 0
	if n > 0 {
		current = f.current + 1
	}
	if f.truncated {
		return i18n.SharedFormat(lang, "desktop.runFind.countTruncated", map[string]string{
			"current": strconv.Itoa(current),
			"total":   strconv.Itoa(n),
		})
	}
	return i18n.SharedFormat(lang, "desktop.editorFind.count", map[string]string{
		"current": strconv.Itoa(current),
		"total":   strconv.Itoa(n),
	})
}

func outputFindFailure(language i18n.Language, failure string) string {
	if failure == "invalid_pattern" {
		return i18n.Shared(language, "desktop.editorFind.invalidPattern")
	}
	return i18n.Shared(language, "desktop.runFind.failed")
}
