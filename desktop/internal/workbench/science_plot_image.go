package workbench

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/documentio"
	"golang.org/x/image/bmp"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/tiff"
)

// Decode and fingerprint one bounded snapshot. Only the active plot retains
// the digest. Ordinary editor images need neither a digest nor a second copy.
func decodeSciencePlot(path string, byteLimit int64, pixelLimit int) (image.Image, []byte, [sha256.Size]byte, error) {
	data, err := documentio.ReadFileLimit(path, byteLimit)
	if err != nil {
		return nil, nil, [sha256.Size]byte{}, err
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, nil, [sha256.Size]byte{}, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > pixelLimit/cfg.Height {
		return nil, nil, [sha256.Size]byte{}, documentio.ErrTooLarge
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, nil, [sha256.Size]byte{}, err
	}
	return img, append([]byte(nil), data...), sha256.Sum256(data), nil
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

const (
	// sciencePlotDefaultDPI is the recording device in the R session: 1080×720 at 120 dpi.
	sciencePlotDefaultDPI = 120
	sciencePlotMaxDPI     = 2400
)

var (
	errPlotExtension      = errors.New("plot file extension does not match the selected format")
	errPlotConversionSize = errors.New("plot is too large to convert")
	errPlotImage          = errors.New("plot image could not be prepared")
)

// sciencePlotSpec is the export size chosen in the dialog. OrigW and OrigH are
// the pinned image; Width and Height are the pixels to write.
type sciencePlotSpec struct {
	OrigW, OrigH       int
	Width, Height, DPI int
	LockAspect         bool
}

func (s *sciencePlotSpec) setWidth(width int) {
	s.Width = width
	if s.LockAspect {
		s.Height = scalePlotEdge(width, s.OrigH, s.OrigW)
	}
}

func (s *sciencePlotSpec) setHeight(height int) {
	s.Height = height
	if s.LockAspect {
		s.Width = scalePlotEdge(height, s.OrigW, s.OrigH)
	}
}

func scalePlotEdge(changed, numer, denom int) int {
	if changed <= 0 || numer <= 0 || denom <= 0 {
		return 0
	}
	value := (int64(changed)*int64(numer) + int64(denom)/2) / int64(denom)
	if value < 1 {
		return 1
	}
	if value > 32768 {
		return 32768
	}
	return int(value)
}

// sciencePlotPreviewBox fits width×height into maxW×maxH without changing the
// aspect ratio. The dialog paints the pinned bitmap into this box; it does not
// resample on the UI thread.
func sciencePlotPreviewBox(width, height, maxW, maxH int) (int, int) {
	if width < 1 || height < 1 || maxW < 1 || maxH < 1 {
		return 0, 0
	}
	w, h := int64(width), int64(height)
	if w > int64(maxW) {
		h = (h*int64(maxW) + w/2) / w
		w = int64(maxW)
	}
	if h > int64(maxH) {
		w = (w*int64(maxH) + h/2) / h
		h = int64(maxH)
	}
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	if w > int64(maxW) {
		w = int64(maxW)
	}
	if h > int64(maxH) {
		h = int64(maxH)
	}
	return int(w), int(h)
}

func plotInches(pixels, dpi int) string {
	if pixels <= 0 || dpi <= 0 {
		return "0.0"
	}
	tenths := (int64(pixels)*10 + int64(dpi)/2) / int64(dpi)
	whole, frac := tenths/10, tenths%10
	if frac < 0 {
		frac = -frac
	}
	return strconv.FormatInt(whole, 10) + "." + strconv.FormatInt(frac, 10)
}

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
	return f.bitmapSized(ctx, data, 0, 0, 0, limit)
}

// bitmapSized writes data at the requested pixel size. A zero edge uses the
// PNG's own size. dpi 0 leaves resolution metadata untouched, so an unchanged
// PNG stays byte-for-byte identical to the displayed file.
func (f sciencePlotFormat) bitmapSized(ctx context.Context, data []byte, width, height, dpi, limit int) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if f == plotPNG && width == 0 && height == 0 && dpi == 0 {
		return data, nil
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if width == 0 {
		width = cfg.Width
	}
	if height == 0 {
		height = cfg.Height
	}
	sameSize := width == cfg.Width && height == cfg.Height
	if f == plotPNG && sameSize {
		if dpi == 0 {
			return data, nil
		}
		return pngWithDPI(data, dpi)
	}
	if !plotConversionFits(width, height) || !plotConversionFits(cfg.Width, cfg.Height) {
		return nil, errPlotConversionSize
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if !sameSize {
		scaled, err := scaleSciencePlot(ctx, img, width, height)
		if err != nil {
			return nil, err
		}
		img = scaled
	}
	return f.encodeImage(ctx, img, dpi, limit)
}

func (f sciencePlotFormat) imageSized(ctx context.Context, img image.Image, width, height, dpi, limit int) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	bounds := img.Bounds()
	if width == 0 {
		width = bounds.Dx()
	}
	if height == 0 {
		height = bounds.Dy()
	}
	if width != bounds.Dx() || height != bounds.Dy() {
		if !plotConversionFits(width, height) || !plotConversionFits(bounds.Dx(), bounds.Dy()) {
			return nil, errPlotConversionSize
		}
		scaled, err := scaleSciencePlot(ctx, img, width, height)
		if err != nil {
			return nil, err
		}
		img = scaled
	} else if f != plotPNG && !plotConversionFits(width, height) {
		return nil, errPlotConversionSize
	}
	return f.encodeImage(ctx, img, dpi, limit)
}

func scaleSciencePlot(ctx context.Context, src image.Image, width, height int) (*image.NRGBA, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	dst := image.NewNRGBA(image.Rect(0, 0, width, height))
	xdraw.BiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), xdraw.Over, nil)
	return dst, ctx.Err()
}

func (f sciencePlotFormat) encodeImage(ctx context.Context, img image.Image, dpi, limit int) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if f == plotPNG {
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			return nil, err
		}
		data := buf.Bytes()
		if dpi != 0 {
			var err error
			data, err = pngWithDPI(data, dpi)
			if err != nil {
				return nil, err
			}
		}
		if len(data) > limit {
			return nil, errPlotConversionSize
		}
		return data, ctx.Err()
	}
	out := &plotImageBuffer{ctx: ctx, limit: limit}
	var err error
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
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	data := out.buf.Bytes()
	if dpi == 0 {
		return data, nil
	}
	switch f {
	case plotJPEG:
		return jpegWithDPI(data, dpi)
	case plotBMP:
		return bmpWithDPI(data, dpi)
	case plotTIFF:
		return tiffWithDPI(data, dpi)
	default:
		return nil, errPlotExtension
	}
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

func dpiToPPM(dpi int) uint32 {
	if dpi <= 0 {
		return 0
	}
	return uint32((int64(dpi)*10000 + 127) / 254)
}

func pngWithDPI(data []byte, dpi int) ([]byte, error) {
	if dpi <= 0 || dpi > sciencePlotMaxDPI || !bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) {
		return nil, errPlotImage
	}
	phys := make([]byte, 9)
	ppm := dpiToPPM(dpi)
	binary.BigEndian.PutUint32(phys[0:4], ppm)
	binary.BigEndian.PutUint32(phys[4:8], ppm)
	phys[8] = 1
	chunk := pngChunk("pHYs", phys)
	out := make([]byte, 0, len(data)+len(chunk))
	out = append(out, data[:8]...)
	rest := data[8:]
	inserted := false
	for len(rest) >= 12 {
		n := int(binary.BigEndian.Uint32(rest[:4]))
		if n < 0 || n > len(rest)-12 {
			return nil, errPlotImage
		}
		end := 12 + n
		typ := string(rest[4:8])
		if typ == "pHYs" {
			rest = rest[end:]
			continue
		}
		if !inserted && (typ == "IDAT" || typ == "IEND") {
			out = append(out, chunk...)
			inserted = true
		}
		out = append(out, rest[:end]...)
		rest = rest[end:]
		if typ == "IEND" {
			break
		}
	}
	if !inserted {
		return nil, errPlotImage
	}
	return out, nil
}

func pngChunk(typ string, data []byte) []byte {
	buf := make([]byte, 12+len(data))
	binary.BigEndian.PutUint32(buf[0:4], uint32(len(data)))
	copy(buf[4:8], typ)
	copy(buf[8:], data)
	sum := crc32.ChecksumIEEE(buf[4 : 8+len(data)])
	binary.BigEndian.PutUint32(buf[8+len(data):], sum)
	return buf
}

func jpegWithDPI(data []byte, dpi int) ([]byte, error) {
	if dpi <= 0 || dpi > 65535 || len(data) < 4 || data[0] != 0xff || data[1] != 0xd8 {
		return nil, errPlotImage
	}
	hi, lo := byte(dpi>>8), byte(dpi)
	if len(data) >= 20 && data[2] == 0xff && data[3] == 0xe0 && bytes.Equal(data[6:11], []byte("JFIF\x00")) {
		out := append([]byte(nil), data...)
		out[13] = 1
		out[14], out[15] = hi, lo
		out[16], out[17] = hi, lo
		return out, nil
	}
	jfif := []byte{
		0xff, 0xe0, 0x00, 0x10,
		'J', 'F', 'I', 'F', 0x00,
		0x01, 0x01, 0x01,
		hi, lo, hi, lo,
		0x00, 0x00,
	}
	out := make([]byte, 0, len(data)+len(jfif))
	out = append(out, data[:2]...)
	out = append(out, jfif...)
	out = append(out, data[2:]...)
	return out, nil
}

func bmpWithDPI(data []byte, dpi int) ([]byte, error) {
	if dpi <= 0 || len(data) < 46 || data[0] != 'B' || data[1] != 'M' {
		return nil, errPlotImage
	}
	out := append([]byte(nil), data...)
	ppm := dpiToPPM(dpi)
	binary.LittleEndian.PutUint32(out[38:42], ppm)
	binary.LittleEndian.PutUint32(out[42:46], ppm)
	return out, nil
}

func tiffWithDPI(data []byte, dpi int) ([]byte, error) {
	if dpi <= 0 || dpi > 65535 || len(data) < 8 || string(data[:2]) != "II" || binary.LittleEndian.Uint16(data[2:4]) != 42 {
		return nil, errPlotImage
	}
	out := append([]byte(nil), data...)
	ifd := int(binary.LittleEndian.Uint32(out[4:8]))
	if ifd < 0 || ifd+2 > len(out) {
		return nil, errPlotImage
	}
	count := int(binary.LittleEndian.Uint16(out[ifd : ifd+2]))
	updated := 0
	for i := 0; i < count; i++ {
		off := ifd + 2 + i*12
		if off+12 > len(out) {
			return nil, errPlotImage
		}
		tag := binary.LittleEndian.Uint16(out[off : off+2])
		typ := binary.LittleEndian.Uint16(out[off+2 : off+4])
		n := binary.LittleEndian.Uint32(out[off+4 : off+8])
		pos := int(binary.LittleEndian.Uint32(out[off+8 : off+12]))
		if (tag == 282 || tag == 283) && typ == 5 && n == 1 {
			if pos < 0 || pos+8 > len(out) {
				return nil, errPlotImage
			}
			binary.LittleEndian.PutUint32(out[pos:pos+4], uint32(dpi))
			binary.LittleEndian.PutUint32(out[pos+4:pos+8], 1)
			updated++
		}
	}
	if updated != 2 {
		return nil, errPlotImage
	}
	return out, nil
}
