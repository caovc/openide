package workbench

import (
	"slices"
	"strings"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

type debugRVariableFilter struct {
	input   ui.Field
	focus   bool
	term    string
	version uint64
}

func (d *debugState) canFilterRVariables() bool {
	v := &d.vars
	return d.currentRFrame() && (v.filter != nil || len(v.scopes) > 0 || len(v.watchRoots) > 0 || v.evaluation != nil)
}

func (a *App) toggleDebugRVariableFilter(p *project) func() {
	d, v := &p.debug, &p.debug.vars
	current := a.debugRStackGuard(p)
	return func() {
		if !current() || !d.canFilterRVariables() {
			return
		}
		a.performed("debug.variables.filter", surfaceMenu)
		if v.filter != nil {
			v.filter = nil
			return
		}
		d.section = debugSectionThreads
		v.json, v.registersView = false, false
		v.filter = &debugRVariableFilter{focus: true}
	}
}

func (a *App) debugRVariableSearch(c ui.C, v *debugVariables, f *debugRVariableFilter) {
	lang := a.language()
	label := i18n.Shared(lang, "desktop.science.debug.filterNameOrType")
	id := ui.ID(c.Part("query"))
	ui.Row(c).FillWidth().Height(panelHeaderHeight).Shrink(0).Items(ui.Center).PadX(8).Children(func() {
		field := ui.TextField(c, &f.input, label, label, ui.WithID(id)).Icon(icons.Search).Tooltip(label).Grow(1).MinWidth(0)
		if f.focus {
			c.Canvas().RequestFocusOnce(id)
			f.focus = false
		}
		field.OnKey(func(event gfx.KeyEvent) gfx.EventResult {
			if !event.Release && event.Modifiers == 0 && event.Key == gfx.KeyEscape && !f.input.GetEditor().CompositionActive() && v.filter == f {
				if f.input.Text() != "" {
					f.input.SetText("")
				} else {
					v.filter = nil
				}
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			return gfx.EventResult{}
		})
		if field.Action(icons.X, i18n.Shared(lang, "ui.close")).ActionClicked() {
			v.filter = nil
		}
	})
}

// Only visit rows already displayed by the tree. Keep their parents for
// context, and never inspect a value, expand a branch or request a page.
func (v *debugVariables) filteredRVariables() []*debugVarNode {
	f := v.filter
	if f == nil {
		return v.flatten()
	}
	if v.registersView {
		// The registers reuse the same row buffer.
		f.term = ""
		return v.flatten()
	}
	term := strings.TrimSpace(f.input.Text())
	if term != f.term {
		f.term = term
		v.tree.ScrollTo(0, ui.ListStart)
	} else if term != "" && f.version == v.version {
		// Every change of the tree's nodes, type names or expansion state
		// increments version. Repaints need not rescan long variable names.
		return v.rows
	}
	if term == "" {
		return v.flatten()
	}
	f.version = v.version
	rows := v.flatten()
	query := strings.ToLower(term)
	// Walk backwards so the nearest retained descendant determines
	// whether to retain this parent. Compact into the same row buffer.
	start, depth := len(rows), -1
	for i := len(rows) - 1; i >= 0; i-- {
		row := rows[i]
		if row.moreFor != nil || depth <= row.depth && (row.scope ||
			!strings.Contains(strings.ToLower(row.name), query) && !strings.Contains(strings.ToLower(row.typeName), query)) {
			continue
		}
		start--
		rows[start], depth = row, row.depth
	}
	n := copy(rows, rows[start:])
	clear(rows[n:])
	v.rows = rows[:n]
	if v.selected != nil && !slices.Contains(v.rows, v.selected) {
		v.selected = nil
	}
	return v.rows
}
