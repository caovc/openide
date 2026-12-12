package workbench

import (
	"context"
	"crypto/sha256"
	"errors"
	"path/filepath"
	"strconv"

	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
	"github.com/1lck/Lithe-IDEA/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
)

var errPlotVector = errors.New("could not replay the plot in R")

// Pin the plot and client selected in the menu. Browsing history during
// conversion or the save dialog must never export a different plot.
func (a *App) exportSciencePlot(p *project, source string, format sciencePlotFormat, label string) {
	v, lang := &p.science.scienceViewers, a.language()
	if p != a.project || v.plotExport != nil || v.plotCanvas == nil || v.plotCanvas.state != canvasReady ||
		v.plotIndex >= len(v.plotPaths) || v.plotPaths[v.plotIndex] != source || a.sciencePlotFormatProblem(p, source, format) != "" {
		return
	}
	a.performed("science.exportPlot", surfaceMenu)
	digest, client := v.plotDigest, p.science.client
	options := app.SaveFileOptions{
		Title: i18n.Shared(lang, "desktop.science.viewer.savePlot"), DefaultExtension: string(format),
		SuggestedName: i18n.SharedFormat(lang, "desktop.science.viewer.filename", map[string]string{"number": strconv.Itoa(v.plotIndex + 1)}) + "." + string(format),
		Filters:       []app.FileFilter{{Name: label, Pattern: format.pattern()}},
	}
	ctx, cancel := context.WithCancel(p.ctx)
	pending := &sciencePlotExport{cancel: cancel}
	v.plotExport = pending
	a.background(p, 0, func(context.Context) func(*App) {
		defer cancel()
		path, err := saveSciencePlot(ctx, source, digest, options, client)
		return func(a *App) {
			if v.plotExport != pending {
				return
			}
			v.plotExport = nil
			// log-exempt: 用户取消：取消保存或关闭会话时不显示通知。
			if errors.Is(err, app.ErrCanceled) || errors.Is(err, context.Canceled) || err == nil && path == "" {
				return
			}
			if err != nil {
				a.operationFailed("science_plot_export", documentLogError(err))
				reason := treeErrorReason(err)
				switch {
				case errors.Is(err, errPlotExtension):
					reason = i18n.Shared(a.language(), "desktop.science.viewer.invalidExtension")
				case errors.Is(err, errPlotConversionSize):
					reason = i18n.Shared(a.language(), "desktop.science.viewer.conversionLimit")
				case errors.Is(err, errPlotVector):
					reason = i18n.Shared(a.language(), "desktop.science.viewer.vectorFailed")
				}
				a.notifyError(i18n.SharedFormat(a.language(), "desktop.science.viewer.saveFailed", map[string]string{"reason": reason}))
				return
			}
			a.notifySuccess(i18n.SharedFormat(a.language(), "desktop.science.viewer.saved", map[string]string{"name": filepath.Base(path)}))
		}
	})
}

func saveSciencePlot(ctx context.Context, source string, digest [sha256.Size]byte, options app.SaveFileOptions, client *datasession.Client) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	format := sciencePlotFormat(options.DefaultExtension)
	data, err := readSciencePlotSnapshot(source, digest, viewerImageBytes)
	if err != nil {
		return "", err
	}
	if format.vector() {
		data = nil // R replays its own display list.
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	path, err := app.SaveFile(options)
	if err != nil || path == "" {
		return "", err
	}
	return format.write(ctx, path, viewerImageBytes, func() ([]byte, error) {
		if !format.vector() {
			return format.bitmap(ctx, data, viewerImageBytes)
		}
		if client == nil {
			return nil, errPlotVector
		}
		vector, err := client.ExportPlot(ctx, source, string(format))
		if err != nil {
			return nil, errors.Join(errPlotVector, err)
		}
		return vector, nil
	})
}
