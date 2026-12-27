package workbench

import (
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/ui"
)

func (a *App) gridSliceCodeAction(menu *ui.MenuItems, g *scienceGrid, busy bool, send func(datasession.Request)) {
	if a.project == nil || a.project.science.active() != &integrations.R {
		return
	}
	disabled := busy || send == nil || !a.gridProfileCanRead() || !g.sliceCodeReady()
	if menu.Item(i18n.Shared(g.language, "desktop.science.grid.slice.copyR")).Icon(icons.FileCode).
		Description(i18n.Shared(g.language, "desktop.science.grid.slice.copyRHint")).Disabled(disabled).Clicked() {
		if req, ok := g.sliceCodeRequest(); ok {
			send(req)
		}
	}
}

func (g *scienceGrid) sliceCodeReady() bool {
	return g.slice.on && (gridPreviewRows{g, g.slice.view}).current() && !g.slice.unapplied() &&
		g.page.PreviewID == "" && g.page.Name != "" && !g.scrollPending() &&
		g.queryPreview == nil && g.queryCodeToken == 0 && g.checkLoadedSlice(g.slice.rows, g.slice.cols) == gridSliceNoticeNone
}

// Ask only for the already accepted R query. The user's draft stays local.
// A different slice, even of the same page, invalidates this destination.
func (g *scienceGrid) sliceCodeRequest() (datasession.Request, bool) {
	if !g.sliceCodeReady() {
		return datasession.Request{}, false
	}
	req, ok := g.queryCodeRequest(false)
	if ok {
		g.querySlice = g.slice.view
	}
	return req, ok
}

// Slice the filtered and sorted result by position. Preserve singleton
// dimensions and duplicate field names that [.data.frame would repair.
// data.table treats the second argument as an expression unless with=FALSE.
func gridSliceCode(query string, rows, columns []int) string {
	return `(function(x) {
  rows <- ` + gridSliceIndex(rows) + `
  columns <- ` + gridSliceIndex(columns) + `
  base::stopifnot(base::max(rows) <= base::nrow(x),
                  base::max(columns) <= base::ncol(x))
  out <- if (base::inherits(x, "data.table") && base::isNamespaceLoaded("data.table")) {
    x[rows, columns, with = FALSE]
  } else {
    x[rows, columns, drop = FALSE]
  }
  base::stopifnot(base::nrow(out) == base::length(rows),
                  base::ncol(out) == base::length(columns))
  if (base::is.data.frame(out) && base::anyDuplicated(base::names(x)[columns]) > 0L) {
    base::names(out) <- base::names(x)[columns]
  }
  out
})(` + query + ")"
}

// Compact contiguous positions. Wrap long disjoint lists for pasting
// into an R console. No column label or other user text is interpolated.
func gridSliceIndex(values []int) string {
	spec := formatSliceNumbers(values, ",", ":")
	if !strings.Contains(spec, ",") {
		return spec
	}
	var b strings.Builder
	b.WriteString("base::c(")
	width := 0
	for part := range strings.SplitSeq(spec, ",") {
		if width > 0 {
			if width+len(part) > 56 {
				b.WriteString(",\n    ")
				width = 0
			} else {
				b.WriteString(", ")
				width += 2
			}
		}
		b.WriteString(part)
		width += len(part)
	}
	b.WriteByte(')')
	return b.String()
}
