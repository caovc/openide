package workbench

import (
	"strconv"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/ui"
)

func (v *scienceNotebook) setCellOutputs(lang i18n.Language) {
	items := v.book.Cells[v.index].Outputs
	if _, live := v.widgets[v.index]; live && len(items) > 0 {
		// The last output is our plain-text fallback for other readers.
		// The live toolbar replaces it only in this instance of the cell.
		items = items[:len(items)-1]
	}
	v.output.setNotebookOutputs(lang, items)
}

func (a *App) commitNotebookWidget(p *project, v *scienceNotebook, run *notebookExecution, r datasession.Response) {
	delete(v.widgets, run.index)
	v.widgetRevision = v.revision
	if run.widgetNotice == "" || r.Widget == "" {
		return
	}

	show := run.index == v.index && run.generation == p.science.rGeneration
	w := a.recordCellWidget(p, run.document, run.client, r.Widget, show)
	if w.owner == nil {
		return
	}
	if v.widgets == nil {
		v.widgets = make(map[int]scienceCellWidget)
	}
	v.widgets[run.index] = w
}

func (v *scienceNotebook) widgetReady(p *project, d *document, index int, w scienceCellWidget) bool {
	return v.current(p, d) && v.run == nil && v.selected() && v.index == index && v.widgets[index] == w &&
		v.editor.Text() == v.book.Cells[index].Source
}

func (a *App) notebookWidgetBar(c ui.C, p *project, d *document, v *scienceNotebook, w scienceCellWidget) {
	index := v.index
	label := i18n.SharedFormat(a.language(), "desktop.science.notebookWidget.label", map[string]string{"count": strconv.Itoa(v.book.Cells[index].Count)})
	a.cellWidgetBar(c, p, d, w, label, a.notebookButtons(c, p, d, v), func() bool { return v.widgetReady(p, d, index, w) })
}
