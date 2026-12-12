package workbench

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"

	"github.com/1lck/Lithe-IDEA/desktop/internal/documentio"
	"golang.org/x/image/bmp"
	"golang.org/x/image/tiff"
)

// Decode and fingerprint one bounded snapshot. Only the active plot retains
// the digest. Ordinary editor images need neither a digest nor a second copy.
func decodeSciencePlot(path string, byteLimit int64, pixelLimit int) (image.Image, [sha256.Size]byte, error) {
	data, err := documentio.ReadFileLimit(path, byteLimit)
	if err != nil {
		return nil, [sha256.Size]byte{}, err
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, [sha256.Size]byte{}, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > pixelLimit/cfg.Height {
		return nil, [sha256.Size]byte{}, documentio.ErrTooLarge
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, [sha256.Size]byte{}, err
	}
	return img, sha256.Sum256(data), nil
}

// Keep these verified bytes until the save dialog closes, even if another
// chart replaces the file at the same path while the dialog is open.
func readSciencePlotSnapshot(path string, digest [sha256.Size]byte, limit int64) ([]byte, error) {
	data, err := documentio.ReadFileLimit(path, limit)
	if err != nil {
		return nil, err
	}
	if sha256.Sum256(data) != digest {
		return nil, documentio.ErrConflict
	}
	return data, nil
}

// The canonical extension is also the native save panel's default.
type sciencePlotFormat string

const (
	plotPNG  sciencePlotFormat = "png"
	plotJPEG sciencePlotFormat = "jpg"
	plotTIFF sciencePlotFormat = "tiff"
	plotBMP  sciencePlotFormat = "bmp"
	plotSVG  sciencePlotFormat = "svg"
	plotPDF  sciencePlotFormat = "pdf"
)

var (
	errPlotExtension      = errors.New("plot file extension does not match the selected format")
	errPlotConversionSize = errors.New("plot is too large to convert")
)

func (f sciencePlotFormat) pattern() string {
	switch f {
	case plotJPEG:
		return "*.jpg;*.jpeg"
	case plotTIFF:
		return "*.tiff;*.tif"
	default:
		return "*." + string(f)
	}
}

func (f sciencePlotFormat) vector() bool {
	return f == plotSVG || f == plotPDF
}

// Capture the approved destination before conversion. A suffix added here was
// never confirmed in the dialog, so it may only create a new file.
func (f sciencePlotFormat) write(ctx context.Context, selected string, limit int, render func() ([]byte, error)) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	path := selected
	ext := strings.ToLower(filepath.Ext(path))
	var original []byte
	missing := ext == ""
	if missing {
		path += "." + string(f)
	} else {
		if ext != "."+string(f) && !(f == plotJPEG && ext == ".jpeg") && !(f == plotTIFF && ext == ".tif") {
			return "", errPlotExtension
		}
		var err error
		original, err = documentio.ReadFileLimit(path, int64(limit))
		missing = errors.Is(err, os.ErrNotExist)
		if err != nil && !missing {
			return "", err
		}
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	data, err := render()
	if err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if missing {
		return path, documentio.WriteMissingText(path, documentio.Bytes(data), int64(limit))
	}
	return path, documentio.WriteGuardedLimit(path, data, original, int64(limit))
}

// A converted plot can need both decoded pixels and a white compositing
// surface. Bound those allocations independently of the compressed PNG.
// The original PNG can be saved at any resolution the viewer accepts.
func plotConversionFits(width, height int) bool {
	return width > 0 && height > 0 && width <= 32768 && height <= 32768 && width <= 16_000_000/height
}

func (f sciencePlotFormat) bitmap(ctx context.Context, data []byte, limit int) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if f == plotPNG {
		return data, nil
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if !plotConversionFits(cfg.Width, cfg.Height) {
		return nil, errPlotConversionSize
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	out := &plotImageBuffer{ctx: ctx, limit: limit}
	switch f {
	case plotJPEG, plotBMP:
		opaque := image.NewRGBA(img.Bounds())
		draw.Draw(opaque, opaque.Bounds(), image.White, image.Point{}, draw.Src)
		draw.Draw(opaque, opaque.Bounds(), img, img.Bounds().Min, draw.Over)
		if f == plotJPEG {
			err = jpeg.Encode(out, opaque, &jpeg.Options{Quality: 95})
		} else {
			err = bmp.Encode(out, opaque)
		}
	case plotTIFF:
		// TIFF's palette has no alpha channel. Expand an indexed PNG first.
		if _, indexed := img.(*image.Paletted); indexed {
			rgba := image.NewNRGBA(img.Bounds())
			draw.Draw(rgba, rgba.Bounds(), img, img.Bounds().Min, draw.Src)
			img = rgba
		}
		// Uncompressed TIFF streams into the bounded writer directly.
		err = tiff.Encode(out, img, nil)
	default:
		return nil, errPlotExtension
	}
	if err != nil {
		return nil, err
	}
	return out.buf.Bytes(), ctx.Err()
}

// Keep the writer private so encoders cannot bypass its checks via ReadFrom.
type plotImageBuffer struct {
	ctx   context.Context
	limit int
	buf   bytes.Buffer
}

func (b *plotImageBuffer) Write(data []byte) (int, error) {
	if err := b.ctx.Err(); err != nil {
		return 0, err
	}
	if len(data) > b.limit-b.buf.Len() {
		return 0, errPlotConversionSize
	}
	return b.buf.Write(data)
}
