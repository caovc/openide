package workbench

import (
	"crypto/sha256"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// Use the PNG captured when the displayed bitmap was decoded. The session
// may have replaced its file, and zooming must not reduce the resolution.
func (a *App) sciencePlotCopyButton(c ui.C, p *project, canvas *imageCanvas) {
	v, lang := &p.science.scienceViewers, a.language()
	ready := canvas != nil && canvas == v.plotCanvas && canvas.state == canvasReady && len(v.plotPNG) != 0
	if !a.viewerIconButtonDisabled(c, i18n.Shared(lang, "desktop.science.viewer.copyPlot"), icons.Copy, !ready) || !ready {
		return
	}
	a.performed("science.copyPlot", surfaceButton)
	if err := app.SetClipboardImage(v.plotPNG); err != nil {
		a.operationFailed("clipboard_copy", err)
		if errors.Is(err, app.ErrTooLarge) {
			a.notifyError(i18n.Shared(lang, "desktop.science.viewer.plotTooLarge"))
		} else {
			a.notifyError(i18n.Shared(lang, "desktop.science.viewer.copyPlotFailed"))
		}
		return
	}
	a.notifySuccess(i18n.Shared(lang, "desktop.science.viewer.plotCopied"))
}

func (a *App) sciencePlotExportMenu(c ui.C, p *project, source string, ready bool) {
	s, lang := &p.science, a.language()
	disabled := !ready || s.plotExport != nil
	if disabled {
		s.plotExportOpen = false
	}
	anchor, clicked := a.toolIconButton(c, i18n.Shared(lang, "desktop.science.viewer.savePlot"), icons.Download, s.plotExportOpen, disabled)
	if clicked {
		s.plotExportOpen = !s.plotExportOpen
	}
	if !s.plotExportOpen {
		return
	}
	ui.Menu(c.Part("formats"), anchor, &s.plotExportOpen, func(menu *ui.MenuItems) {
		if menu.Item(i18n.Shared(lang, "desktop.science.viewer.exportSize")).Clicked() {
			c.After(func() { a.openSciencePlotExportDialog(p) })
		}
		menu.Separator()
		item := func(format sciencePlotFormat) {
			label, detail := format.label(lang), format.hint(lang)
			problem := a.sciencePlotFormatProblem(p, source, format)
			if problem != "" {
				detail = problem
			}
			if menu.Item(label).Description(detail).Disabled(problem != "").Clicked() {
				c.After(func() { a.exportSciencePlot(p, source, format, label) })
			}
		}
		item(plotPNG)
		item(plotJPEG)
		item(plotTIFF)
		item(plotBMP)
		if s.active() == &integrations.R && s.client != nil {
			menu.Separator()
			item(plotSVG)
			item(plotPDF)
		}
	})
}

// Recheck on selection. An R operation can finish or evict an older display
// list while the picker is open.
func (a *App) sciencePlotFormatProblem(p *project, source string, format sciencePlotFormat) string {
	s, lang := &p.science, a.language()
	if !format.vector() {
		size := s.plotCanvas.zoom()
		if format != plotPNG && !plotConversionFits(size.width, size.height) {
			return i18n.Shared(lang, "desktop.science.viewer.conversionLimit")
		}
		return ""
	}
	if s.active() != &integrations.R || s.client == nil || p.remote != nil || p.standalone || !p.trust.allowed() {
		return i18n.Shared(lang, "desktop.science.viewer.vectorUnavailable")
	}
	if s.busy {
		return i18n.Shared(lang, "desktop.science.viewer.vectorBusy")
	}
	name := filepath.Base(source)
	formats := s.vectorPlots[name]
	if slices.Contains(formats, string(format)) {
		return ""
	}
	if format == plotSVG && slices.Contains(formats, string(plotPDF)) {
		return i18n.Shared(lang, "desktop.science.viewer.vectorNoCairo")
	}
	if format == plotPDF && slices.Contains(formats, string(plotSVG)) {
		return i18n.Shared(lang, "desktop.science.viewer.vectorSVGOnly")
	}
	switch s.vectorPlotReasons[name] {
	case "raster":
		return i18n.Shared(lang, "desktop.science.viewer.vectorRaster")
	case "size":
		return i18n.Shared(lang, "desktop.science.viewer.vectorSize")
	case "":
		return i18n.Shared(lang, "desktop.science.viewer.vectorExpired")
	default:
		return i18n.Shared(lang, "desktop.science.viewer.vectorUnavailable")
	}
}

func (f sciencePlotFormat) label(lang i18n.Language) string {
	switch f {
	case plotPNG:
		return i18n.Shared(lang, "desktop.science.viewer.png")
	case plotJPEG:
		return i18n.Shared(lang, "desktop.science.viewer.jpeg")
	case plotTIFF:
		return i18n.Shared(lang, "desktop.science.viewer.tiff")
	case plotBMP:
		return i18n.Shared(lang, "desktop.science.viewer.bmp")
	case plotSVG:
		return i18n.Shared(lang, "desktop.science.viewer.svg")
	case plotPDF:
		return i18n.Shared(lang, "desktop.science.viewer.pdf")
	default:
		return ""
	}
}

func (f sciencePlotFormat) hint(lang i18n.Language) string {
	switch f {
	case plotPNG:
		return i18n.Shared(lang, "desktop.science.viewer.pngHint")
	case plotJPEG:
		return i18n.Shared(lang, "desktop.science.viewer.jpegHint")
	case plotTIFF:
		return i18n.Shared(lang, "desktop.science.viewer.tiffHint")
	case plotBMP:
		return i18n.Shared(lang, "desktop.science.viewer.bmpHint")
	default:
		return i18n.Shared(lang, "desktop.science.viewer.vectorHint")
	}
}

// sciencePlotDialog freezes the plot that was current when it opened.
type sciencePlotDialog struct {
	source      string
	digest      [sha256.Size]byte
	index       int
	pinned      []byte
	preview     gfx.Bitmap
	spec        sciencePlotSpec
	format      sciencePlotFormat
	widthField  ui.Field
	heightField ui.Field
	dpiField    ui.Field
	lastEdge    string
	keptMessage bool
}

func (a *App) openSciencePlotExportDialog(p *project) {
	if p == nil || p != a.project {
		return
	}
	v := &p.science.scienceViewers
	if v.plotDialog != nil || v.plotExport != nil || v.plotCanvas == nil || v.plotCanvas.state != canvasReady ||
		v.plotIndex < 0 || v.plotIndex >= len(v.plotPaths) || len(v.plotPNG) == 0 || sha256.Sum256(v.plotPNG) != v.plotDigest ||
		v.plotCanvas.bitmap.Width <= 0 || v.plotCanvas.bitmap.Height <= 0 {
		return
	}
	source := v.plotPaths[v.plotIndex]
	d := &sciencePlotDialog{
		source: source, digest: v.plotDigest, index: v.plotIndex,
		pinned:  append([]byte(nil), v.plotPNG...),
		preview: cloneSciencePlotBitmap(v.plotCanvas.bitmap),
		format:  plotPNG,
		spec: sciencePlotSpec{
			OrigW: v.plotCanvas.bitmap.Width, OrigH: v.plotCanvas.bitmap.Height,
			Width: v.plotCanvas.bitmap.Width, Height: v.plotCanvas.bitmap.Height,
			DPI: sciencePlotDefaultDPI, LockAspect: true,
		},
	}
	d.widthField.SetText(strconv.Itoa(d.spec.Width))
	d.heightField.SetText(strconv.Itoa(d.spec.Height))
	d.dpiField.SetText(strconv.Itoa(d.spec.DPI))
	if _, err := os.Lstat(source); errors.Is(err, os.ErrNotExist) {
		d.keptMessage = true
		a.backgroundFailed("science_plot_export", err)
	}
	v.plotDialog = d
}

func (a *App) sciencePlotDialogProblem(p *project, d *sciencePlotDialog) string {
	if d == nil || !d.fieldsValid() {
		return i18n.Shared(a.language(), "desktop.science.viewer.exportSizeInvalid")
	}
	return a.sciencePlotSizeProblem(p, d.source, d.format, d.spec)
}

func (a *App) sciencePlotSizeProblem(p *project, source string, format sciencePlotFormat, spec sciencePlotSpec) string {
	lang := a.language()
	if spec.Width <= 0 || spec.Height <= 0 || spec.DPI <= 0 || spec.DPI > sciencePlotMaxDPI {
		return i18n.Shared(lang, "desktop.science.viewer.exportSizeInvalid")
	}
	if format.vector() {
		if reason := a.sciencePlotFormatProblem(p, source, format); reason != "" {
			return reason
		}
		if _, _, ok := sciencePlotPageInches(spec.Width, spec.Height, spec.DPI); !ok {
			return i18n.Shared(lang, "desktop.science.viewer.vectorPage")
		}
		return ""
	}
	resampled := spec.Width != spec.OrigW || spec.Height != spec.OrigH
	if (format != plotPNG || resampled) && !plotConversionFits(spec.Width, spec.Height) {
		return i18n.Shared(lang, "desktop.science.viewer.conversionLimit")
	}
	return ""
}

func (v *scienceViewers) plotExportCaption(lang i18n.Language, d *sciencePlotDialog) string {
	spec := d.spec
	if w, h, ok := v.plotPDFPoints(d); ok {
		return i18n.SharedFormat(lang, "desktop.science.viewer.wholePointPDF", map[string]string{
			"width": strconv.Itoa(w), "height": strconv.Itoa(h),
		})
	}
	return i18n.SharedFormat(lang, "desktop.science.viewer.exportPreview", map[string]string{
		"width": strconv.Itoa(spec.Width), "height": strconv.Itoa(spec.Height), "dpi": strconv.Itoa(spec.DPI),
		"widthIn": plotInches(spec.Width, spec.DPI), "heightIn": plotInches(spec.Height, spec.DPI),
	})
}

// The SVG converter accepts whole PDF points. Round halves as in write_grid_pdf.
func (v *scienceViewers) plotPDFPoints(d *sciencePlotDialog) (int, int, bool) {
	if d.format != plotPDF || !slices.Contains(v.wholePointPDFs, filepath.Base(d.source)) {
		return 0, 0, false
	}
	w, h, ok := sciencePlotPageInches(d.spec.Width, d.spec.Height, d.spec.DPI)
	return int(72*w + 0.5), int(72*h + 0.5), ok
}

// A cached SVG retains its viewBox. The browser and librsvg center it
// without distortion if a new paper size has a different aspect ratio.
// A base display list, on the other hand, is drawn onto the new device.
func (v *scienceViewers) plotPreviewFrame(d *sciencePlotDialog) (pw, ph, iw, ih int) {
	s := d.spec
	w, h := s.Width, s.Height
	name := filepath.Base(d.source)
	fit := false
	if x, y, rounded := v.plotPDFPoints(d); rounded {
		w, h, fit = x, y, true
	} else if d.format == plotSVG {
		formats := v.vectorPlots[name]
		fit = slices.Contains(v.wholePointPDFs, name) ||
			slices.Contains(formats, "svg") && !slices.Contains(formats, "pdf")
	}
	pw, ph = sciencePlotPreviewBox(w, h, 360, 200)
	iw, ih = pw, ph
	if fit && s.OrigW > 0 && s.OrigH > 0 {
		iw, ih = sciencePlotPreviewBox(s.OrigW, s.OrigH, pw, ph)
	}
	return
}

func (d *sciencePlotDialog) fieldsValid() bool {
	_, wok := parsePlotMeasure(d.widthField.Text(), 32768)
	_, hok := parsePlotMeasure(d.heightField.Text(), 32768)
	_, dok := parsePlotMeasure(d.dpiField.Text(), sciencePlotMaxDPI)
	return wok && hok && dok
}

func parsePlotMeasure(text string, max int) (int, bool) {
	text = strings.TrimSpace(text)
	if text == "" || len(text) > 6 || text[0] == '+' || text[0] == '-' {
		return 0, false
	}
	n, err := strconv.Atoi(text)
	if err != nil || n <= 0 || n > max {
		return 0, false
	}
	return n, true
}

func (d *sciencePlotDialog) applyEdits(widthChanged, heightChanged, dpiChanged bool) bool {
	if dpiChanged {
		if dpi, ok := parsePlotMeasure(d.dpiField.Text(), sciencePlotMaxDPI); ok && strconv.Itoa(dpi) != strconv.Itoa(d.spec.DPI) {
			d.spec.DPI = dpi
		}
	}
	if widthChanged && strings.TrimSpace(d.widthField.Text()) != strconv.Itoa(d.spec.Width) {
		d.lastEdge = "width"
	} else {
		widthChanged = false
	}
	if heightChanged && strings.TrimSpace(d.heightField.Text()) != strconv.Itoa(d.spec.Height) {
		d.lastEdge = "height"
	} else {
		heightChanged = false
	}
	if !widthChanged && !heightChanged {
		return d.fieldsValid()
	}
	if !d.fieldsValid() {
		return false
	}
	w, _ := parsePlotMeasure(d.widthField.Text(), 32768)
	h, _ := parsePlotMeasure(d.heightField.Text(), 32768)
	dpi, _ := parsePlotMeasure(d.dpiField.Text(), sciencePlotMaxDPI)
	d.spec.DPI = dpi
	if !d.spec.LockAspect {
		d.spec.Width, d.spec.Height = w, h
		return true
	}
	if d.lastEdge == "height" {
		d.spec.setHeight(h)
		d.setField(&d.widthField, d.spec.Width)
		return true
	}
	d.spec.setWidth(w)
	d.setField(&d.heightField, d.spec.Height)
	return true
}

func (d *sciencePlotDialog) setField(field *ui.Field, value int) {
	text := strconv.Itoa(value)
	if strings.TrimSpace(field.Text()) != text {
		field.SetText(text)
	}
}

func (a *App) drawSciencePlotExportDialog(c ui.C, p *project) {
	d := p.science.plotDialog
	if d == nil {
		return
	}
	lang := a.language()
	busy := p.science.plotExport != nil
	open := true
	closed := ui.Modal(c.Part("plot-export-dialog"), &open, i18n.Shared(lang, "desktop.science.viewer.savePlot"), ui.ModalSpec{Width: 480}, func() {
		a.drawSciencePlotExportBody(c, p, d, busy)
	}, func() {
		if ui.Button(c.Part("cancel"), i18n.Shared(lang, "ui.cancel")).Outline().Clicked() {
			c.After(func() {
				if p.science.plotDialog == d {
					p.science.plotDialog = nil
				}
			})
		}
		ui.Spacer(c)
		if ui.Button(c.Part("save"), i18n.Shared(lang, "ui.save")).Disabled(busy || a.sciencePlotDialogProblem(p, d) != "").Clicked() {
			c.After(func() { a.commitSciencePlotExport(p) })
		}
	})
	if closed {
		c.After(func() {
			if p.science.plotDialog == d && p.science.plotExport == nil {
				p.science.plotDialog = nil
			}
		})
	}
}

func (a *App) drawSciencePlotExportBody(c ui.C, p *project, d *sciencePlotDialog, busy bool) string {
	lang := a.language()
	var problem string
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		widthLabel := i18n.Shared(lang, "desktop.science.viewer.exportWidth")
		heightLabel := i18n.Shared(lang, "desktop.science.viewer.exportHeight")
		dpiLabel := i18n.Shared(lang, "desktop.science.viewer.exportDPI")
		var widthChanged, heightChanged, dpiChanged bool
		ui.Row(c.Part("size")).FillWidth().Gap(8).Children(func() {
			widthChanged = ui.TextField(c.Part("width"), &d.widthField, widthLabel, widthLabel).Grow(1).MinWidth(0).Disabled(busy).Changed()
			heightChanged = ui.TextField(c.Part("height"), &d.heightField, heightLabel, heightLabel).Grow(1).MinWidth(0).Disabled(busy).Changed()
		})
		ui.Row(c.Part("ratio")).FillWidth().Items(ui.Center).Gap(4).Children(func() {
			if ui.Checkbox(c.Part("aspect"), &d.spec.LockAspect, i18n.Shared(lang, "desktop.science.viewer.exportAspect")).Disabled(busy).Changed() && d.spec.LockAspect {
				d.lastEdge = "width"
				d.spec.setWidth(d.spec.Width)
				d.setField(&d.heightField, d.spec.Height)
			}
			ui.Button(c.Part("aspect-help"), i18n.Shared(lang, "native.moreInformation")).Icon(icons.Info).IconOnly().Ghost().Size(18, 18).
				Tooltip(i18n.Shared(lang, "desktop.science.viewer.exportAspectHelp"))
			ui.Spacer(c)
		})
		ui.Row(c.Part("resolution")).FillWidth().Items(ui.Center).Gap(4).Children(func() {
			dpiChanged = ui.TextField(c.Part("dpi"), &d.dpiField, dpiLabel, dpiLabel).MinWidth(72).Disabled(busy).Changed()
			ui.Button(c.Part("dpi-help"), i18n.Shared(lang, "native.moreInformation")).Icon(icons.Info).IconOnly().Ghost().Size(18, 18).
				Tooltip(i18n.Shared(lang, "desktop.science.viewer.exportDPIHelp"))
			ui.Spacer(c)
		})
		d.applyEdits(widthChanged, heightChanged, dpiChanged)
		formats := []sciencePlotFormat{plotPNG, plotJPEG, plotTIFF, plotBMP}
		if p.science.active() == &integrations.R && p.science.client != nil {
			formats = append(formats, plotSVG, plotPDF)
		}
		ui.Row(c.Part("formats")).FillWidth().Gap(4).Children(func() {
			for _, format := range formats {
				choice := a.sciencePlotSizeProblem(p, d.source, format, d.spec)
				detail := format.hint(lang)
				if choice != "" {
					detail = choice
				}
				button := ui.Button(c.Part("format-"+string(format)), format.label(lang)).Small().Tooltip(detail).Disabled(choice != "" && format != d.format)
				if format == d.format {
					button = button.Color(a.colors.Accent)
				} else {
					button = button.Ghost()
				}
				if button.Clicked() && choice == "" {
					d.format = format
				}
			}
		})
		pw, ph, iw, ih := p.science.plotPreviewFrame(d)
		if len(d.preview.Pix) > 0 && pw > 0 && ph > 0 {
			ui.Row(c.Part("preview")).FillWidth().Center().Children(func() {
				if pw == iw && ph == ih {
					ui.Image(c, d.preview).Size(float32(iw), float32(ih))
					return
				}
				// Use the same white paper as the captured R preview in both themes.
				ui.Row(c.Part("page")).Size(float32(pw), float32(ph)).Center().Background(gfx.RGB24(0xffffff)).Children(func() {
					ui.Image(c, d.preview).Size(float32(iw), float32(ih))
				})
			})
		}
		if d.spec.Width > 0 && d.spec.Height > 0 && d.spec.DPI > 0 {
			ui.Text(c, p.science.plotExportCaption(lang, d)).FillWidth().Ellipsis().EllipsisTooltip(true).Color(a.colors.Subtle)
		}
		problem = a.sciencePlotDialogProblem(p, d)
		if problem == "" && d.keptMessage {
			problem = ""
			ui.Paragraph(c, i18n.Shared(lang, "desktop.science.viewer.sourceKept"), 4).FillWidth().Color(a.colors.Warning)
		} else if problem != "" {
			ui.Paragraph(c, problem, 4).FillWidth().Color(a.colors.Warning)
		}
	})
	return problem
}
