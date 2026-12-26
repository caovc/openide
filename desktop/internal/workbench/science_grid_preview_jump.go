package workbench

import (
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/desktop/internal/shortcuts"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"
	"github.com/vivaui/viva/ui"
)

// Absolute one-based positions in the filtered and sorted result. A
// transposed row can represent a projected pin outside the column window.
func (s gridPreviewRows) position(row, column int) (int, int) {
	g := s.grid
	if g.slice.on {
		return g.slice.rows[row], g.slice.cols[column-1]
	}
	t := &g.transpose
	c := t.colFirst + row
	if t.order != nil {
		c = t.order.position(t.colFirst, row)
	}
	return t.rowFirst + column - 1, c
}

func (s gridPreviewRows) target(row, column int) (int, int, bool) {
	if row < 0 || row >= s.Len() || column < 1 || column >= len(s.view.columns) || s.grid.scrollPending() {
		return 0, 0, false
	}
	g := s.grid
	r, c := s.position(row, column)
	r -= g.page.Offset + 1
	local := c - g.page.ColumnOffset
	if local < 1 || local > len(g.page.Columns) {
		local = 0
		for i, pin := range g.page.PinColumns {
			if pin.Column == c {
				local = len(g.page.Columns) + i + 1
				break
			}
		}
		if local == 0 || !g.columnShown(local) {
			return 0, 0, false
		}
	}
	_, ok := gridFieldValue(g.page, r, local)
	return r, local, ok
}

// Back restores the original selection. Only an explicit jump commits a
// preview cursor to the parent, after Viva finishes painting the old rows.
func (a *App) previewJump(c ui.C, s gridPreviewRows, row, column int, shortcut bool) {
	g := s.grid
	label := i18n.Shared(g.language, "desktop.science.grid.preview.reveal")
	if s.view.jumpTip == "" {
		s.view.jumpTip = label + "  " + shortcuts.Keycaps(keymap.Chord{Modifiers: gfx.ModifierShift, Key: gfx.KeyEnter})
	}
	_, _, ready := s.target(row, column)
	button, click := a.iconButtonWithTooltip(c, label, s.view.jumpTip, icons.Locate, false, !ready)
	if g.previewDetail != nil && button.Shortcut(ui.Shift, "enter") {
		shortcut = true
	}
	if !ready || !click && !shortcut {
		return
	}
	page, detail, canvas := g.page, g.previewDetail, c.Canvas()
	c.After(func() {
		if page != g.page || detail != g.previewDetail || s.view.active != column || s.view.state.Selected() != row {
			return
		}
		r, local, ok := s.target(row, column)
		if !ok {
			return
		}
		g.closePreviewDetail()
		if g.slice.on {
			g.restoreSlice()
		} else {
			g.toggleTranspose()
		}
		if g.inspecting {
			g.closeDetail()
		}
		g.commitLoadedColumn(r, local, nil)
		g.pendingColumn = local
		// A modal still owns focus in this paint. Request focus once
		// the original table and its row identities are mounted again.
		g.previewFocus = true
		canvas.RequestFrame()
	})
}
