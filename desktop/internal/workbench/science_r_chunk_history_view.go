package workbench

import (
	"strconv"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

func (a *App) scienceRChunkHistoryMenu(c ui.C, p *project, d *document, v *scienceRChunks, focus func(func())) {
	if v == nil || len(v.history.items) == 0 {
		return
	}
	lang, h := a.language(), &v.history
	ready := func() bool {
		return d.rChunks == v && v.belongs(p, d) && v.run == nil && v.render == nil &&
			!a.closingProject && !p.trust.asking && p.trust.allowed() && !d.view.IsComposing()
	}
	enabled := ready()
	title := i18n.Shared(lang, "desktop.science.chunkHistory.open")
	anchor := ui.Button(c.Part("history"), title).Small().Ghost().Icon(icons.History).IconOnly().
		Size(24, 24).Shrink(0).Disabled(!enabled).Tooltip(title)
	if !enabled {
		h.open = false
	} else if anchor.Clicked() {
		h.open = !h.open
	}
	if !h.open {
		return
	}
	choose := func(action string, apply func()) {
		focus(func() {
			if !ready() {
				return
			}
			a.performed("science.chunk."+action, surfaceMenu)
			apply()
		})
	}
	omitted := i18n.Shared(lang, "desktop.science.truncated")
	ui.Menu(c.Part("entries"), anchor, &h.open, func(menu *ui.MenuItems) {
		menu.WidthRange(215, 390)
		if h.batchSize() > 1 {
			if menu.Item(i18n.Shared(lang, "desktop.science.chunkHistory.batch")).Chosen(h.selected == 0 && !v.renderLog).Clicked() {
				choose("showBatch", func() { v.showChunkOutput(0, omitted) })
			}
		}
		current, single := v.selectedRecord()
		for i := len(h.items) - 1; i >= 0; i-- {
			entry := h.items[i]
			label := scienceRChunkTitle(lang, entry.line, entry.label)
			item := menu.Item(label).Chosen(single && entry.line == current.line)
			if entry.errorLine > 0 {
				item = item.Icon(icons.CircleAlert)
			} else if len(entry.plots) > 0 {
				item = item.Icon(icons.Image)
			}
			if item.Clicked() {
				choose("selectOutput", func() {
					// A stale result can still be read, but never move the
					// caret by line number in a different source revision.
					if !v.showChunkOutput(entry.line, omitted) || !v.current(p, d) {
						return
					}
					snapshot := d.view.TextSnapshot()
					if entry.source > entry.line && entry.source < entry.end && entry.end <= snapshot.LineCount() {
						at := snapshot.LineStart(entry.source - 1)
						d.view.SetSelection(at, at)
						h.cursor = entry.source
					}
				})
			}
		}
		if h.trimmed {
			menu.Item(omitted).Disabled(true)
		}
		if h.log != "" && v.current(p, d) {
			if menu.Item(i18n.Shared(lang, "desktop.science.render.log")).Chosen(v.renderLog).Clicked() {
				choose("showRenderLog", func() { v.showRenderLog() })
			}
		}
		menu.Separator()
		if single {
			label := i18n.SharedFormat(lang, "desktop.science.chunkHistory.clearOne", map[string]string{"line": strconv.Itoa(current.line)})
			if menu.Item(label).Icon(icons.Eraser).Clicked() {
				choose("clearOne", func() { v.clearChunkOutput(current.line, omitted) })
			}
		}
		if menu.Item(i18n.Shared(lang, "desktop.science.chunkHistory.clearAll")).Icon(icons.Trash2).Clicked() {
			choose("clearAll", v.clear)
		}
	})
}
