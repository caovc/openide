package workbench

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/caovc/openide/desktop/internal/documentio"
)

func TestSciencePlotBitmapFormats(t *testing.T) {
	const limit = 1 << 20
	// A transparent indexed background catches palette alpha loss in TIFF
	// and dark compositing in formats without an alpha channel.
	src := image.NewPaletted(image.Rect(0, 0, 96, 32), color.Palette{
		color.Transparent, color.NRGBA{R: 255, A: 128}, color.NRGBA{B: 255, A: 255},
	})
	for y := 0; y < 32; y++ {
		for x := 0; x < 96; x++ {
			src.SetColorIndex(x, y, uint8(x/32))
		}
	}
	var original bytes.Buffer
	if err := png.Encode(&original, src); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		format          sciencePlotFormat
		codec, filename string
		alpha           bool
	}{
		{plotPNG, "png", "plot.png", true},
		{plotJPEG, "jpeg", "plot.JPEG", false},
		{plotTIFF, "tiff", "plot.TIF", true},
		{plotBMP, "bmp", "plot.bmp", false},
	} {
		t.Run(tc.codec, func(t *testing.T) {
			name := filepath.Join(t.TempDir(), tc.filename)
			path, err := tc.format.write(t.Context(), name, limit, func() ([]byte, error) {
				return tc.format.bitmap(t.Context(), original.Bytes(), limit)
			})
			if err != nil || path != name {
				t.Fatalf("saved %q, error %v", path, err)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if tc.format == plotPNG && !bytes.Equal(data, original.Bytes()) {
				t.Fatal("PNG bytes changed")
			}
			decoded, codec, err := image.Decode(bytes.NewReader(data))
			if err != nil || codec != tc.codec || decoded.Bounds() != src.Bounds() {
				t.Fatalf("unexpected format %q or dimensions: %v", codec, err)
			}
			pixel := func(x int) color.NRGBA { return color.NRGBAModel.Convert(decoded.At(x, 16)).(color.NRGBA) }
			bg, half, blue := pixel(16), pixel(48), pixel(80)
			if tc.alpha {
				if bg.A != 0 || half.A != 128 || half.R != 255 {
					t.Fatalf("transparency changed: %v %v", bg, half)
				}
			} else {
				if bg.A != 255 || bg.R < 250 || bg.G < 250 || bg.B < 250 || half.R < 250 || half.G < 122 || half.G > 132 || half.B < 122 || half.B > 132 {
					t.Fatalf("wanted white composite: %v %v", bg, half)
				}
			}
			if blue.B < 250 || blue.R > 5 || blue.G > 5 {
				t.Fatalf("blue pixel: %v", blue)
			}
		})
	}
	for _, format := range []sciencePlotFormat{plotJPEG, plotTIFF, plotBMP} {
		if _, err := format.bitmap(t.Context(), original.Bytes(), 12); !errors.Is(err, errPlotConversionSize) {
			t.Errorf("%s output limit: %v", format, err)
		}
	}
	if plotConversionFits(5000, 5000) || plotConversionFits(0, 1) || plotConversionFits(1, 65536) || !plotConversionFits(4000, 4000) {
		t.Fatal("conversion pixel budget changed")
	}
}

func TestSciencePlotExportPathAndConflict(t *testing.T) {
	const limit = 1024
	base := filepath.Join(t.TempDir(), "plot")
	render := func() ([]byte, error) { return []byte("original"), nil }
	path, err := plotJPEG.write(t.Context(), base, limit, render)
	if err != nil || path != base+".jpg" {
		t.Fatalf("inferred extension %q, %v", path, err)
	}
	if _, err := plotJPEG.write(t.Context(), base, limit, render); !errors.Is(err, documentio.ErrConflict) {
		t.Fatalf("unconfirmed overwrite: %v", err)
	}
	if _, err := plotTIFF.write(t.Context(), path, limit, func() ([]byte, error) {
		t.Fatal("rendered an image under a mismatched extension")
		return nil, nil
	}); !errors.Is(err, errPlotExtension) {
		t.Fatalf("mismatched extension: %v", err)
	}
	if _, err := plotJPEG.write(t.Context(), path, limit, func() ([]byte, error) {
		if err := os.WriteFile(path, []byte("newer"), 0600); err != nil {
			t.Fatal(err)
		}
		return []byte("stale"), nil
	}); !errors.Is(err, documentio.ErrConflict) {
		t.Fatalf("changed destination: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	if _, err := plotJPEG.write(ctx, path, limit, func() ([]byte, error) {
		cancel()
		return []byte("cancelled"), nil
	}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled write: %v", err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "newer" {
		t.Fatalf("file changed on failure: %s, %v", data, err)
	}
}

func TestSciencePlotSnapshotMatchesDisplayedPNG(t *testing.T) {
	const limit = 1 << 20
	source := filepath.Join(t.TempDir(), "plot.png")
	img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	save := func(col color.NRGBA) {
		t.Helper()
		img.SetNRGBA(0, 0, col)
		var data bytes.Buffer
		if err := png.Encode(&data, img); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(source, data.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
	}
	red := color.NRGBA{R: 255, A: 255}
	save(red)
	display, _, digest, err := decodeSciencePlot(source, limit, 64)
	if err != nil || color.NRGBAModel.Convert(display.At(0, 0)) != red {
		t.Fatalf("preview: %v", err)
	}
	first, err := readSciencePlotSnapshot(source, digest, limit)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := decodeSciencePlot(source, limit, 63); !errors.Is(err, documentio.ErrTooLarge) {
		t.Fatalf("pixel limit: %v", err)
	}
	save(color.NRGBA{B: 255, A: 255})
	if _, err := readSciencePlotSnapshot(source, digest, limit); !errors.Is(err, documentio.ErrConflict) {
		t.Fatalf("same-sized replacement: %v", err)
	}
	kept, err := png.Decode(bytes.NewReader(first))
	if err != nil || color.NRGBAModel.Convert(kept.At(0, 0)) != red {
		t.Fatalf("snapshot changed: %v", err)
	}
}
