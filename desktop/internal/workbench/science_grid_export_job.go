package workbench

import (
	"context"
	"errors"
	"strconv"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/documentio"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

type gridResultJob struct {
	done, total int
	cancelling  bool
}

func gridResultScope(lang i18n.Language, page *datasession.Table) string {
	return i18n.SharedFormat(lang, "desktop.science.result.size", map[string]string{
		"rows": strconv.Itoa(page.Total), "columns": strconv.Itoa(page.TotalColumns),
	})
}

// A full export requires the same live session and accepted query. A local
// selection can still be exported separately from its immutable snapshot.
func (a *App) gridResultTab(g *scienceGrid) *scienceTableTab {
	p := a.project
	if !a.canSwitchScienceProfile(p) || !p.trust.allowed() || p.science.client == nil ||
		g == nil || g.page == nil || g.stale || g.page.TotalColumns < 1 || g.page.QueryVersion != 1 ||
		g.export.pending != nil || g.export.result != nil || g.scrollPending() {
		return nil
	}
	if p.science.active() != &integrations.R && !gridResultSinglePage(g.page) {
		return nil
	}
	for _, tab := range p.science.tables.open {
		if &tab.grid == g && tab.page == g.page {
			return tab
		}
	}
	return nil
}

func (a *App) gridResultMenu(c ui.C, menu *ui.MenuItems, g *scienceGrid, pending bool) {
	lang := a.language()
	if g.page == nil {
		return
	}
	if a.project != nil && a.project.science.active() != &integrations.R && !gridResultSinglePage(g.page) {
		menu.Label(i18n.Shared(lang, "desktop.science.result.sasLimit"))
		return
	}
	disabled := pending || a.gridResultTab(g) == nil
	menu.Sub(i18n.Shared(lang, "desktop.science.result.export"), func(m *ui.MenuItems) {
		m.WidthRange(206, 340)
		m.Label(gridResultScope(lang, g.page))
		if m.Item(i18n.Shared(lang, "desktop.scienceGrid.exportCSV")).Icon(icons.Download).Clicked() {
			c.After(func() { a.exportGridResult(g, ',', false, app.SaveFile) })
		}
		if m.Item(i18n.Shared(lang, "desktop.scienceGrid.exportTSV")).Icon(icons.Download).Clicked() {
			c.After(func() { a.exportGridResult(g, '\t', false, app.SaveFile) })
		}
	}).Icon(icons.Sheet).Disabled(disabled)
}

func (a *App) gridResultProgress(c ui.C, g *scienceGrid) {
	job := g.export.result
	if job == nil {
		return
	}
	lang := a.language()
	label := i18n.SharedFormat(lang, "desktop.science.result.progress", map[string]string{
		"rows": strconv.Itoa(job.done), "total": strconv.Itoa(job.total),
	})
	if job.cancelling {
		label = i18n.Shared(lang, "desktop.science.result.cancelling")
	}
	ui.Row(c.Part("export-progress")).FillWidth().MinWidth(0).Height(logToolbarHeight).Shrink(0).Items(ui.Center).Gap(6).PadX(8).Children(func() {
		ui.Icon(c, icons.Download).Size(15, 15).Color(a.colors.Subtle).Shrink(0)
		scienceCatalogText(c, label).Grow(1).Basis(0).MinWidth(0)
		if _, clicked := a.toolIconButton(c.Part("cancel-export"), i18n.Shared(lang, "desktop.science.result.cancel"), icons.X, false, job.cancelling); clicked {
			job.cancelling = true
			g.export.cancel()
		}
	})
}

func (a *App) exportGridResult(g *scienceGrid, delimiter rune, labels bool, save func(app.SaveFileOptions) (string, error)) {
	tab := a.gridResultTab(g)
	if tab == nil {
		return
	}
	p, lang := a.project, a.language()
	s, client := &p.science, p.science.client
	source, req := g.page, g.request
	req.StableOnly = s.active() == &integrations.R
	if req.PreviewID == "" {
		guards, rejected := g.refreshColumns()
		if len(rejected) > 0 {
			a.notifyError(i18n.Shared(lang, "desktop.science.result.changed"))
			return
		}
		req.ColumnGuards = guards
	}
	extension, title := "csv", i18n.Shared(lang, "desktop.scienceGrid.exportCSV")
	if delimiter == '\t' {
		extension, title = "tsv", i18n.Shared(lang, "desktop.scienceGrid.exportTSV")
	}
	options := app.SaveFileOptions{
		Title: title + " · " + gridResultScope(lang, source), DefaultExtension: extension,
		SuggestedName: i18n.SharedFormat(lang, "desktop.scienceGrid.filename", map[string]string{"extension": extension}),
		Filters:       []app.FileFilter{{Name: title, Pattern: "*." + extension}},
	}
	opts := gridFileOptions{
		headers: !g.export.omitHeaders, safe: !g.export.raw, includeRowNames: g.includeRowNames(), labels: labels,
		distinguishEmpty: g.export.distinguishEmpty, markMissing: g.export.markMissing,
	}
	job := &gridResultJob{total: source.Total}
	writeCtx, cancel := context.WithCancel(p.ctx)
	g.export.result, g.export.cancel = job, cancel
	s.busy = true
	a.background(p, 0, func(sessionCtx context.Context) func(*App) {
		defer cancel()
		var transport error
		exportRead := false
		// Interrupting an RPC destroys R. Cancel between replies instead,
		// keeping the process usable after the export is cancelled.
		fetch := func(next datasession.Request) (*datasession.Table, error) {
			if err := writeCtx.Err(); err != nil {
				return nil, err
			}
			exportRead = exportRead || next.ExportWindow
			r, err := client.Do(sessionCtx, next)
			if err != nil {
				transport = err
				return nil, err
			}
			if next.StableOnly && !r.OK && gridResultPageTooLarge(r.Error) {
				return nil, documentio.ErrTooLarge
			}
			if !r.OK || r.Table == nil {
				return nil, errGridResultRead
			}
			return r.Table, nil
		}
		last := -1
		progress := func(done, total int) {
			percent := int(int64(done) * 100 / int64(max(1, total)))
			if percent == last {
				return
			}
			last = percent
			a.post(func(a *App) {
				if a.project == p && g.export.result == job {
					job.done = done
				}
			})
		}
		path, err := save(options)
		if err == nil && path != "" {
			err = exportScienceResultWithOptions(writeCtx, path, source, req, delimiter, opts, fetch, progress)
		}
		// Cancellation applies to the write, not the session. Release a
		// retained R snapshot even after a failed or cancelled export.
		readFailed := transport != nil
		if exportRead && transport == nil && sessionCtx.Err() == nil {
			_, transport = client.Do(sessionCtx, datasession.Request{Op: "releaseTableExport", Silent: true})
		}
		return func(a *App) {
			finished := datasession.Request{Op: "table", Silent: true}
			if s.client != client {
				// A native dialog can outlive the last table tab. Only the
				// original console owns the outstanding request and its exit.
				a.deliverScienceResult(p, client, finished, datasession.Response{OK: transport == nil}, transport, tab)
				return
			}
			s.busy = false
			current := g.export.result == job
			if current {
				g.export.result, g.export.cancel = nil, nil
			}
			if transport == nil && req.StableOnly && client.ArtifactContext().Err() != nil {
				// The idle watcher defers an exit while we own the console,
				// including when the user cancels without sending any RPC.
				defer a.rSessionExited(p, client)
			}
			if transport != nil {
				// The file may have been committed before cleanup lost the
				// connection. Keep the write outcome separate from that error.
				defer a.deliverScienceResult(p, client, finished, datasession.Response{}, transport, tab)
			}
			if readFailed {
				return
			}
			if !current || errors.Is(err, app.ErrCanceled) || errors.Is(err, context.Canceled) || err == nil && path == "" {
				return
			}
			lang := a.language()
			switch {
			case err == nil:
				a.notifySuccess(i18n.SharedFormat(lang, "desktop.scienceGrid.exported", map[string]string{"count": strconv.Itoa(source.Total)}))
			case errors.Is(err, errGridMarkerCollision):
				a.notifyError(i18n.Shared(lang, "desktop.science.grid.missing.conflict"))
			case errors.Is(err, errScienceResultChanged):
				tab.markStale()
				a.notifyError(i18n.Shared(lang, "desktop.science.result.changed"))
			case errors.Is(err, documentio.ErrTooLarge):
				a.notifyError(i18n.Shared(lang, "desktop.science.result.limit"))
			case errors.Is(err, errGridResultRead):
				a.notifyError(i18n.Shared(lang, "desktop.science.result.unavailable"))
			default:
				a.operationFailed("table_export", documentLogError(err))
				a.notifyError(i18n.SharedFormat(lang, "desktop.scienceGrid.exportFailed", map[string]string{"reason": treeErrorReason(err)}))
			}
		}
	})
}

var errGridResultRead = errors.New("table export could not read a complete result")
