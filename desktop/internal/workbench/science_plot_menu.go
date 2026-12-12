package workbench

import (
	"path/filepath"
	"slices"

	"github.com/1lck/Lithe-IDEA/desktop/internal/i18n"
	"github.com/1lck/Lithe-IDEA/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/ui"
)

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
		item := func(format sciencePlotFormat, label, detail string) {
			problem := a.sciencePlotFormatProblem(p, source, format)
			if problem != "" {
				detail = problem
			}
			if menu.Item(label).Description(detail).Disabled(problem != "").Clicked() {
				c.After(func() { a.exportSciencePlot(p, source, format, label) })
			}
		}
		item(plotPNG, i18n.Shared(lang, "desktop.science.viewer.png"), i18n.Shared(lang, "desktop.science.viewer.pngHint"))
		item(plotJPEG, i18n.Shared(lang, "desktop.science.viewer.jpeg"), i18n.Shared(lang, "desktop.science.viewer.jpegHint"))
		item(plotTIFF, i18n.Shared(lang, "desktop.science.viewer.tiff"), i18n.Shared(lang, "desktop.science.viewer.tiffHint"))
		item(plotBMP, i18n.Shared(lang, "desktop.science.viewer.bmp"), i18n.Shared(lang, "desktop.science.viewer.bmpHint"))
		if s.active() == &integrations.R && s.client != nil {
			menu.Separator()
			hint := i18n.Shared(lang, "desktop.science.viewer.vectorHint")
			item(plotSVG, i18n.Shared(lang, "desktop.science.viewer.svg"), hint)
			item(plotPDF, i18n.Shared(lang, "desktop.science.viewer.pdf"), hint)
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
