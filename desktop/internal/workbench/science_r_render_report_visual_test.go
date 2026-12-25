//go:build vivahead && lithevisual

package workbench

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The Rmd and qmd fixtures deliberately declare HTML in YAML. A one-off
// Word/PDF render must not change the document's preferred format.
func TestVisualScienceRRenderReports(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" || os.Getenv("OPENIDE_TEST_R_REPORTS") != "1" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR and OPENIDE_TEST_R_REPORTS=1 with Ark, Quarto, rmarkdown and pdflatex")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ ext, theme, lang, yaml, engine string }{
		{".Rmd", "light", "en", "output: html_document", "rmarkdown"},
		{".qmd", "dark", "zh-Hans", "format: html\npdf-engine: pdflatex", "quarto"},
	} {
		t.Run(tc.ext, func(t *testing.T) {
			h, window := scienceHarness(t, tc.theme, tc.lang)
			root := filepath.Join(h.app.project.root, "R 研究")
			if err := os.Mkdir(root, 0700); err != nil {
				t.Fatal(err)
			}
			var diagram bytes.Buffer
			img := image.NewRGBA(image.Rect(0, 0, 64, 32))
			for i := range 64 {
				for j := range 32 {
					img.SetRGBA(i, j, color.RGBA{R: uint8(i * 3), G: uint8(j * 7), B: 128, A: 255})
				}
			}
			if err := png.Encode(&diagram, img); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, "diagram.png"), diagram.Bytes(), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, "score.txt"), []byte("42\n"), 0600); err != nil {
				t.Fatal(err)
			}
			source := "---\ntitle: Cohort summary\n" + tc.yaml + "\n---\n\n" +
				"```{r score}\nvalue <- readLines('score.txt')\ncat('x',file='render-count',append=TRUE)\ncat('Score', as.numeric(value)+7)\n```\n\n![Diagram](diagram.png)\n"
			p, d := openSyncDocumentText(t, h, root, "report"+tc.ext, source)
			d.rSessionMode = rDocumentUseCurrent
			t.Cleanup(func() { h.app.closeScience(p) })
			h.redraw()
			for index, output := range []struct {
				key    string
				format scienceRRenderFormat
			}{
				{"desktop.science.render.document.word", rRenderWord},
				{"desktop.science.render.document.pdf", rRenderPDF},
			} {
				f := output.format
				formats := h.shared("desktop.science.render.document.formats")
				html := h.hitLabeled(h.shared("desktop.science.render.preview"))
				arrow := h.hitLabeled(formats)
				if gap := arrow.X - html.X - html.Width; gap < 0 || gap > 6 || arrow.Height < 24 {
					t.Fatalf("detached report formats, html=%+v formats=%+v", html, arrow)
				}
				h.clickLabeled(formats)
				if index == 0 {
					if err := window.Screenshot(filepath.Join(dir, "science-r-report-menu-"+tc.lang+".png")); err != nil {
						t.Fatal(err)
					}
				}
				h.sendClick(center(h.hitLabeled(h.shared(output.key))))
				h.awaitWithin(120*time.Second, "render "+f.name(), func() bool {
					v := d.rChunks
					return !p.science.busy && p.science.render == nil && v != nil && v.run == nil &&
						(v.preview != nil && v.preview.format == f || v.renderLog && v.logOpen)
				})
				h.settleChain()
				v := d.rChunks
				if v.engine == nil || v.engine.Engine != tc.engine || v.preview == nil || v.preview.format != f ||
					p.science.widgetPreview != nil || len(p.science.widgetPaths) != 0 || d.dirty() || d.view.TextSnapshot().String() != source {
					t.Fatalf("output missing, published in Viewer or changed document: engine=%+v log=%q", v.engine, v.result)
				}
				data, err := os.ReadFile(v.preview.path)
				if err != nil {
					t.Fatal(err)
				}
				if f == rRenderWord {
					checkScienceRenderedWord(t, data)
				} else if !bytes.Contains(data, []byte("/Image")) {
					t.Fatal("PDF lacks the image beside the original source")
				}
				if err := h.driver.Move(32, 82); err != nil {
					t.Fatal(err)
				}
				h.redraw()
				if err := window.Screenshot(filepath.Join(dir, "science-r-report-"+f.extension()+"-"+tc.lang+".png")); err != nil {
					t.Fatal(err)
				}
				out := filepath.Join(t.TempDir(), "result")
				if err := h.driver.QueueSaveFile(out, nil); err != nil {
					t.Fatal(err)
				}
				h.clickLabeled(f.saveLabel(h.app.language()))
				h.settleChain()
				dialog, ok := h.driver.LastSaveFileRequest()
				if !ok || dialog.SuggestedName != "report."+f.extension() || dialog.DefaultExtension != f.extension() || dialog.Filters[0].Pattern != "*."+f.extension() {
					t.Fatalf("wrong dialog: %+v", dialog)
				}
				saved, err := os.ReadFile(out + "." + f.extension())
				if err != nil || !bytes.Equal(saved, data) {
					t.Fatalf("saved report: %v, notices %v", err, noticeTexts(h.app))
				}
				marker, err := os.ReadFile(filepath.Join(root, "render-count"))
				if err != nil || string(marker) != strings.Repeat("x", index+1) {
					t.Fatalf("wrong execution count %q %v", marker, err)
				}
				t.Logf("%s with %s: %d bytes", f.name(), tc.engine, len(data))
			}
		})
	}
}

func checkScienceRenderedWord(t *testing.T, data []byte) {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	imageFound := false
	for _, entry := range z.File {
		if strings.HasPrefix(entry.Name, "word/media/") && strings.HasSuffix(entry.Name, ".png") && entry.UncompressedSize64 > 0 {
			imageFound = true
		}
	}
	if !imageFound {
		t.Fatal("Word lacks the image beside the original source")
	}
	part, err := z.Open("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	defer part.Close()
	xml, err := io.ReadAll(io.LimitReader(part, 1<<20))
	if err != nil || !bytes.Contains(xml, []byte("Score 49")) {
		t.Fatalf("Word output lacks the evaluated result: %v", err)
	}
}
