package workbench

import (
	"context"
	"crypto/sha256"
	"errors"
	"image"
	"os"
	"path/filepath"
	"strconv"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/documentio"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
)

var errPlotVector = errors.New("could not replay the plot in R")

// sciencePlotRender is one export of the plot that was current when export
// started. Pinned bytes win over the file so a later chart, or a missing
// file, cannot change what is written. Replay is the recorded R display list
// for PDF and SVG; it is not the user's plotting code and is not called when
// the source file is missing or no longer matches.
type sciencePlotRender struct {
	Source             string
	Digest             [sha256.Size]byte
	Format             sciencePlotFormat
	Width, Height, DPI int
	Pinned             []byte
	Kept               image.Image
	Replay             func(context.Context, string) ([]byte, error)
}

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
	pinned := append([]byte(nil), v.plotPNG...)
	options := sciencePlotSaveOptions(lang, v.plotIndex, format, label)
	req := sciencePlotRender{
		Source: source, Digest: digest, Format: format, Pinned: pinned,
		Replay: sciencePlotReplay(client, source),
	}
	a.startSciencePlotExport(p, req, options, false)
}

func (a *App) commitSciencePlotExport(p *project) {
	if p == nil || p != a.project {
		return
	}
	v := &p.science.scienceViewers
	d := v.plotDialog
	if d == nil || v.plotExport != nil || !d.applyEdits(true, true, true) {
		return
	}
	if a.sciencePlotDialogProblem(p, d) != "" {
		return
	}
	a.performed("science.exportPlot", surfaceButton)
	dialog := d
	req := sciencePlotRender{
		Source: dialog.source, Digest: dialog.digest, Format: dialog.format,
		Width: dialog.spec.Width, Height: dialog.spec.Height, DPI: dialog.spec.DPI,
		Pinned: append([]byte(nil), dialog.pinned...),
		Replay: sciencePlotReplay(p.science.client, dialog.source),
	}
	label := dialog.format.label(a.language())
	options := sciencePlotSaveOptions(a.language(), dialog.index, dialog.format, label)
	a.startSciencePlotExport(p, req, options, true)
}

func sciencePlotReplay(client *datasession.Client, source string) func(context.Context, string) ([]byte, error) {
	return func(ctx context.Context, format string) ([]byte, error) {
		if client == nil {
			return nil, errPlotVector
		}
		vector, err := client.ExportPlot(ctx, source, format)
		if err != nil {
			return nil, errors.Join(errPlotVector, err)
		}
		return vector, nil
	}
}

func sciencePlotSaveOptions(lang i18n.Language, index int, format sciencePlotFormat, label string) app.SaveFileOptions {
	name := i18n.SharedFormat(lang, "desktop.science.viewer.filename", map[string]string{"number": strconv.Itoa(index + 1)})
	return app.SaveFileOptions{
		Title: i18n.Shared(lang, "desktop.science.viewer.savePlot"), DefaultExtension: string(format),
		SuggestedName: name + "." + string(format),
		Filters:       []app.FileFilter{{Name: label, Pattern: format.pattern()}},
	}
}

func (a *App) startSciencePlotExport(p *project, req sciencePlotRender, options app.SaveFileOptions, closeDialog bool) {
	v := &p.science.scienceViewers
	ctx, cancel := context.WithCancel(p.ctx)
	pending := &sciencePlotExport{cancel: cancel}
	dialog := v.plotDialog
	v.plotExport = pending
	a.background(p, 0, func(context.Context) func(*App) {
		defer cancel()
		path, err := saveSciencePlotFile(ctx, req, options)
		return func(a *App) {
			a.finishSciencePlotExport(v, pending, dialog, closeDialog, path, err)
		}
	})
}

func (a *App) finishSciencePlotExport(v *scienceViewers, pending *sciencePlotExport, dialog *sciencePlotDialog, closeDialog bool, path string, err error) {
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
		reason := sciencePlotSaveReason(a.language(), err)
		a.notifyError(i18n.SharedFormat(a.language(), "desktop.science.viewer.saveFailed", map[string]string{"reason": reason}))
		return
	}
	if closeDialog && v.plotDialog == dialog {
		v.plotDialog = nil
	}
	a.notifySuccess(i18n.SharedFormat(a.language(), "desktop.science.viewer.saved", map[string]string{"name": filepath.Base(path)}))
}

func sciencePlotSaveReason(lang i18n.Language, err error) string {
	switch {
	case errors.Is(err, errPlotVector):
		return i18n.Shared(lang, "desktop.science.viewer.vectorFailed")
	case errors.Is(err, os.ErrNotExist):
		return i18n.Shared(lang, "desktop.science.viewer.sourceKept")
	case errors.Is(err, errPlotExtension):
		return i18n.Shared(lang, "desktop.science.viewer.invalidExtension")
	case errors.Is(err, errPlotConversionSize):
		return i18n.Shared(lang, "desktop.science.viewer.conversionLimit")
	default:
		return treeErrorReason(err)
	}
}

func saveSciencePlot(ctx context.Context, source string, digest [sha256.Size]byte, pinned []byte, options app.SaveFileOptions, client *datasession.Client) (string, error) {
	format := sciencePlotFormat(options.DefaultExtension)
	return saveSciencePlotFile(ctx, sciencePlotRender{
		Source: source, Digest: digest, Format: format, Pinned: pinned,
		Replay: sciencePlotReplay(client, source),
	}, options)
}

func saveSciencePlotFile(ctx context.Context, req sciencePlotRender, options app.SaveFileOptions) (string, error) {
	if err := prepareSciencePlot(ctx, req); err != nil {
		return "", err
	}
	path, err := app.SaveFile(options)
	if err != nil || path == "" {
		return "", err
	}
	return req.Format.write(ctx, path, viewerImageBytes, func() ([]byte, error) {
		return renderSciencePlot(ctx, req)
	})
}

// prepareSciencePlot rejects a changed or missing file before the save picker
// opens. Bitmap export that already holds the displayed bytes does not need
// the file. Vector export never continues on to R from here.
func prepareSciencePlot(ctx context.Context, req sciencePlotRender) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if req.Format.vector() || len(req.Pinned) == 0 {
		_, err := readSciencePlotSnapshot(req.Source, req.Digest, viewerImageBytes)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) && !req.Format.vector() && req.Kept != nil {
				return nil
			}
			return err
		}
		return nil
	}
	if sha256.Sum256(req.Pinned) != req.Digest {
		return documentio.ErrConflict
	}
	return nil
}

func renderSciencePlot(ctx context.Context, req sciencePlotRender) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if req.Format.vector() {
		// The file is the document version of this plot. When it is gone or
		// has been replaced, keep the displayed image and do not replay.
		if _, err := readSciencePlotSnapshot(req.Source, req.Digest, viewerImageBytes); err != nil {
			return nil, err
		}
		if req.Replay == nil {
			return nil, errPlotVector
		}
		return req.Replay(ctx, string(req.Format))
	}
	if len(req.Pinned) > 0 {
		if sha256.Sum256(req.Pinned) != req.Digest {
			return nil, documentio.ErrConflict
		}
		return req.Format.bitmapSized(ctx, req.Pinned, req.Width, req.Height, req.DPI, viewerImageBytes)
	}
	data, err := readSciencePlotSnapshot(req.Source, req.Digest, viewerImageBytes)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) && req.Kept != nil {
			return req.Format.imageSized(ctx, req.Kept, req.Width, req.Height, req.DPI, viewerImageBytes)
		}
		return nil, err
	}
	return req.Format.bitmapSized(ctx, data, req.Width, req.Height, req.DPI, viewerImageBytes)
}
