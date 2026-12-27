package workbench

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"math"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/caovc/openide/desktop/internal/bgra"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	xdraw "golang.org/x/image/draw"
)

// A 2x preview for each of 25 history entries costs at most 7.8 MiB.
// Decode just one at a time and never ask the R session to redraw a plot.
const (
	plotThumbWidth         = 360
	plotThumbHeight        = 224
	plotThumbBytes         = 16 << 20
	plotThumbPixels        = 8 << 20
	plotThumbID     uint64 = 0x506c476100000000 // "PlGa" plus the history slot
)

type sciencePlotGallery struct {
	open    bool
	thumbs  map[string]gfx.Bitmap
	pending *string
}

func (g *sciencePlotGallery) retain(paths []string) {
	g.open = false
	for path := range g.thumbs {
		if !slices.Contains(paths, path) {
			delete(g.thumbs, path)
		}
	}
}

func plotAspectFit(w, h, maxW, maxH int) (int, int) {
	if w <= 0 || h <= 0 {
		return 0, 0
	}
	scale := min(1.0, float64(maxW)/float64(w), float64(maxH)/float64(h))
	return max(1, int(math.Round(float64(w)*scale))), max(1, int(math.Round(float64(h)*scale)))
}

func sciencePlotThumbnail(path string, pinned []byte) gfx.Bitmap {
	var src image.Image
	var err error
	if len(pinned) != 0 {
		// Already decoded and validated for the selected plot. Use those
		// bytes even if the path has changed or the file disappeared.
		cfg, failure := png.DecodeConfig(bytes.NewReader(pinned))
		if failure != nil || len(pinned) > plotThumbBytes || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > plotThumbPixels/cfg.Height {
			return gfx.Bitmap{}
		}
		src, err = png.Decode(bytes.NewReader(pinned))
	} else {
		src, _, _, err = decodeSciencePlot(path, plotThumbBytes, plotThumbPixels)
	}
	if err != nil {
		return gfx.Bitmap{}
	}
	bounds := src.Bounds()
	w, h := plotAspectFit(bounds.Dx(), bounds.Dy(), plotThumbWidth, plotThumbHeight)
	thumb := image.NewRGBA(image.Rect(0, 0, w, h))
	xdraw.ApproxBiLinear.Scale(thumb, thumb.Bounds(), src, bounds, xdraw.Src, nil)
	b := bgra.Bitmap(thumb, plotThumbID)
	b.Version = sciencePlotVersion.Add(1)
	return b
}

// Request a thumbnail only while the gallery is actually being painted.
// A stale callback must neither populate another session nor start more work.
func (a *App) loadPlotThumbnail(p *project) {
	v := &p.science.scienceViewers
	g := &v.gallery
	if !g.open || g.pending != nil {
		return
	}
	for i := len(v.plotPaths) - 1; i >= 0; i-- {
		path := v.plotPaths[i]
		if _, ok := g.thumbs[path]; ok {
			continue
		}
		var pinned []byte
		if i == v.plotIndex {
			// Wait for the canvas to establish the bytes the user saw.
			// A second read can race a file replacement and win the cache.
			if v.plotLoading != nil || v.plotCanvas != nil && v.plotCanvas.state == canvasDecoding {
				continue
			}
			pinned = v.plotPNG
		}
		g.pending = &path
		selection := v.plotSelection
		a.background(p, 0, func(ctx context.Context) func(*App) {
			if ctx.Err() != nil {
				return nil
			}
			thumb := sciencePlotThumbnail(path, pinned)
			return func(a *App) {
				if g.pending != &path {
					return
				}
				g.pending = nil
				if v.plotSelection != selection || !g.open {
					return
				}
				if g.thumbs == nil {
					g.thumbs = make(map[string]gfx.Bitmap)
				}
				g.thumbs[path] = thumb
			}
		})
		return
	}
}

// Width breakpoints use the surrounding plot pane. The page bounds
// include the editor and would put the last previews behind the splitter.
func plotGalleryLayout(c ui.C) (int, int) {
	// Leave space for two insets, a scrollbar and the gaps between tiles.
	fits := func(columns, width int) bool {
		return c.AtLeast(ui.Width(float32(20 + columns*(width+8))))
	}
	cols := 1
	for cols < 6 && fits(cols+1, 132) {
		cols++
	}
	lo, hi := 80, 192
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if fits(cols, mid) {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return cols, lo
}

func (a *App) drawSciencePlotGallery(c ui.C, p *project) {
	v, lang := &p.science.scienceViewers, a.language()
	a.loadPlotThumbnail(p)
	ui.Row(c.Part("heading")).Height(34).FillWidth().PadX(6).Gap(6).Shrink(0).Items(ui.Center).Background(a.colors.Panel).Children(func() {
		if a.viewerIconButton(c.Part("back"), i18n.Shared(lang, "desktop.science.viewer.backToPlot"), icons.ChevronLeft) {
			c.After(func() { v.gallery.open = false })
		}
		ui.Text(c, i18n.Shared(lang, "desktop.science.viewer.plotHistory")).Color(a.colors.Text).Shrink(1).Ellipsis()
	})
	ui.Divider(c)
	cols, width := plotGalleryLayout(c)
	count := len(v.plotPaths)
	ui.Scroll(c.Part("previews")).Scrollbars().Fill().Pad(8).Gap(8).Children(func() {
		for start := 0; start < count; start += cols {
			row := c.Part("row").KeyInt(start)
			ui.Row(row).FillWidth().Gap(8).Shrink(0).Children(func() {
				for index := start; index < min(start+cols, count); index++ {
					i := count - index - 1
					a.plotThumbButton(row.Part("thumb").KeyInt(i), v, i, width)
				}
			})
		}
	})
}

func (a *App) plotThumbButton(c ui.C, v *scienceViewers, i, width int) {
	lang := a.language()
	label := i18n.SharedFormat(lang, "desktop.science.plotPosition", map[string]string{"current": strconv.Itoa(i + 1), "total": strconv.Itoa(len(v.plotPaths))})
	hint := label
	if i < len(v.plotSources) && v.plotSources[i] != nil {
		source := v.plotSources[i]
		hint += "\n" + filepath.Base(source.Path) + ":" + strconv.Itoa(source.Line)
	}
	b, done := v.gallery.thumbs[v.plotPaths[i]]
	if done && len(b.Pix) == 0 {
		hint += "\n" + i18n.Shared(lang, "desktop.science.viewer.noThumbnail")
	}
	border, ink := a.colors.Line, a.colors.Subtle
	if i == v.plotIndex {
		border, ink = a.colors.Accent, a.colors.Accent
	}
	height := max(48, (width-12)*plotThumbHeight/plotThumbWidth)
	open := ui.ButtonBase(c, label).Size(float32(width), float32(height+34)).Shrink(0).Tooltip(hint).
		Radius(a.theme.Metrics.RadiusItem()).Border(1, border).Clip().
		Hover(ui.Look{}.Background(a.colors.Hover)).Pressed(ui.Look{}.Background(a.colors.Active))
	open.Children(func() {
		ui.Column(c).Fill().Pad(5).Gap(3).Children(func() {
			ui.Row(c).Height(float32(height)).FillWidth().Center().Shrink(0).Children(func() {
				if len(b.Pix) > 0 {
					b.ID = plotThumbID | uint64(i)
					w, h := plotAspectFit(b.Width, b.Height, width-12, height)
					ui.Image(c, b).Size(float32(w), float32(h))
				} else if done {
					ui.Icon(c, icons.ImageOff).Size(18, 18).Color(a.colors.Subtle)
				} else {
					ui.Icon(c, icons.ChartLine).Size(18, 18).Color(a.colors.Subtle)
				}
			})
			ui.Row(c).FillWidth().Items(ui.Center).Gap(4).Children(func() {
				if v.plotIndex == i {
					ui.Icon(c, icons.Check).Size(13, 13).Color(ink)
				}
				ui.Text(c, label).FontSize(a.theme.Metrics.FontSizeS).Color(ink).Shrink(1).Ellipsis()
			})
		})
	})
	if open.Clicked() {
		selection := v.plotSelection
		c.After(func() {
			if v.plotSelection != selection || !v.gallery.open {
				return
			}
			if i != v.plotIndex {
				v.selectPlot(i)
			}
			a.performed("science.selectPlot", surfaceButton)
			v.gallery.open = false
		})
	}
}
