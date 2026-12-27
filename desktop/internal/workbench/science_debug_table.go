package workbench

import (
	"errors"
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/rdebugtable"
)

// The preview belongs to one stop and exact locals row. It has no route to
// the console, its table tabs, or a similarly named binding in another frame.
type debugRTable struct {
	open        bool
	title       string
	binding     *debugVarNode
	current     func() bool
	pending     string
	window      rdebugtable.Window
	grid        scienceGrid
	failure     error
	detail      gridTextPage
	detailValue string
}

func (d *debugState) canViewRTable(node *debugVarNode) bool {
	if node == nil || !d.hasLocalFrame() || node.scope || node.resultOf != nil || node.depth != 1 || !debugLocalName(node.name) {
		return false
	}
	switch strings.Trim(node.typeName, "<> ") {
	case "data.frame", "tbl_df", "data.table", "matrix":
	case "raw":
		// Ark shows <raw> for both a raw matrix and an ordinary raw
		// vector. Only the requested inspection can tell them apart.
	case "integer", "double", "numeric", "logical", "character", "complex":
		// Ark advertises ordinary matrices as atomic vectors without
		// dimensions. The reply, not an inferred shape, controls rendering.
		if !strings.Contains(node.value, ", ") {
			return false
		}
	default:
		return false
	}
	found := false
	for scope, n := range d.localBindings {
		if n.name == "::" {
			return false
		}
		if n.name != node.name {
			continue
		}
		if found || n != node || scope.container.omittedDuplicate {
			return false
		}
		found = true
	}
	return found
}

func (a *App) openDebugRTable(p *project, node *debugVarNode) func() {
	d := &p.debug
	ready := a.debugVariableActionGuard(p, true)
	current := a.debugRStackGuard(p)
	index := d.vars.frame
	return func() {
		if !ready() || !current() || d.vars.frame != index || !d.canViewRTable(node) {
			return
		}
		frame := d.frames[index]
		table := &debugRTable{
			open: true, binding: node,
			current: func() bool {
				return current() && d.vars.frame == index && d.frames[index].ID == frame.ID && d.canViewRTable(node)
			},
			title: i18n.SharedFormat(a.language(), "desktop.science.debug.table.title", map[string]string{
				"name": gridText(node.name), "number": strconv.Itoa(index + 1), "frame": debugRStackName(frame.Name),
			}),
		}
		a.performed("debug.variable.viewRTable", surfaceContextMenu)
		d.vars.closeRTable()
		d.vars.table = table
		a.readDebugRTable(p, table, rdebugtable.Window{Name: node.name})
	}
}

func (v *debugVariables) closeRTable() {
	if table := v.table; table != nil {
		v.table = nil
		table.open = false
		if table.pending != "" {
			v.takePending(table.pending)
		}
	}
}

// Keep navigation single-flight. Even if an adapter completes after close,
// neither a replacement view nor an earlier page can adopt that answer.
func (a *App) readDebugRTable(p *project, table *debugRTable, w rdebugtable.Window) {
	v := &p.debug.vars
	if table == nil || v.table != table || !table.open || table.pending != "" || !table.current() ||
		w.Name != table.binding.name {
		return
	}
	expression := w.Expression()
	if expression == "" {
		return
	}
	previous := table.grid.page
	if previous != nil && (w.Row >= previous.Total || w.Column >= previous.TotalColumns) {
		return
	}
	table.window, table.failure = w, nil
	entry := &debugWatchEntry{expression: expression, label: w.Name}
	table.pending = a.evaluateDebugExpression(p, entry, "watch", func(value core.DebugVariable, failure string) {
		if v.table != table || !table.open || table.window != w {
			return
		}
		table.pending = ""
		if !table.current() {
			v.closeRTable()
			return
		}
		// Never show a generated expression, console output or the raw
		// adapter reply in place of an error message.
		if failure != "" {
			table.failure = rdebugtable.ErrResponse
			return
		}
		page, err := w.Decode(value.Value)
		if err == nil && previous != nil && (previous.Total != page.Total || previous.TotalColumns != page.TotalColumns) {
			err = rdebugtable.ErrChanged
		}
		if err != nil {
			table.failure = err
			return
		}
		table.grid.inspecting = false
		table.detail, table.detailValue = gridTextPage{}, ""
		table.grid.accept(page, datasession.Request{Op: "table", Name: w.Name, Offset: w.Row, ColumnOffset: w.Column, Limit: rdebugtable.Rows, ColumnLimit: rdebugtable.Columns}, a.language())
	})
}

func (table *debugRTable) status(lang i18n.Language) string {
	switch {
	case table.pending != "":
		return i18n.Shared(lang, "native.loading")
	case errors.Is(table.failure, rdebugtable.ErrBinding):
		return i18n.Shared(lang, "desktop.science.debug.table.binding")
	case errors.Is(table.failure, rdebugtable.ErrEmpty):
		return i18n.Shared(lang, "desktop.science.debug.table.empty")
	case errors.Is(table.failure, rdebugtable.ErrSize):
		return i18n.Shared(lang, "desktop.science.debug.table.large")
	case errors.Is(table.failure, rdebugtable.ErrChanged):
		return i18n.Shared(lang, "desktop.science.debug.table.changed")
	case errors.Is(table.failure, rdebugtable.ErrType):
		return i18n.Shared(lang, "desktop.science.debug.table.type")
	default:
		return i18n.Shared(lang, "desktop.science.debug.table.failed")
	}
}
