package workbench

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/caovc/openide/desktop/internal/documentio"
	"github.com/caovc/openide/desktop/internal/i18n"
)

func renderWordFixture(t *testing.T, names ...string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, name := range names {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = w.Write([]byte("<xml/>")); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestScienceRRenderOutputLimit(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "report.pdf")
	data := make([]byte, htmlPreviewMaxBytes)
	copy(data, "%PDF-1.7\n")
	copy(data[len(data)-6:], "%%EOF\n")
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := rRenderPDF.read(dir, filepath.Base(file)); err != nil || !bytes.Equal(got, data) {
		t.Fatalf("exactly 8 MiB: %v", err)
	}
	if err := os.WriteFile(file, append(data, ' '), 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := rRenderPDF.read(dir, filepath.Base(file)); !errors.Is(err, documentio.ErrTooLarge) || got != nil {
		t.Fatalf("oversized PDF: %v", err)
	}
}

func TestScienceRRenderOutputGuard(t *testing.T) {
	root := t.TempDir()
	correctWord := renderWordFixture(t, "[Content_Types].xml", "word/document.xml")
	for _, tc := range []struct {
		name   string
		format scienceRRenderFormat
		data   []byte
		valid  bool
	}{
		{"preview.pdf", rRenderPDF, []byte("%PDF-1.7\n\x00\xff\n%%EOF\n"), true},
		{"preview.docx", rRenderWord, correctWord, true},
		{"preview.htm", rRenderHTML, []byte("<HTML>sample</HTML>"), true},
		{"truncated.pdf", rRenderPDF, []byte("%PDF-1.6\npartial"), false},
		{"unrelated.docx", rRenderWord, renderWordFixture(t, "example.txt"), false},
		{"duplicate.docx", rRenderWord, renderWordFixture(t, "[Content_Types].xml", "word/document.xml", "word/document.xml"), false},
		{"wrong.docx", rRenderPDF, []byte("%PDF-1.7\n%%EOF"), false},
		{"wrong.pdf", rRenderPDF, []byte("<html>an error page</html>"), false},
		{"binary.html", rRenderHTML, []byte("<html>\x00"), false},
		{"unknown.docx", scienceRRenderFormat(99), correctWord, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := filepath.Join(root, tc.name)
			if err := os.WriteFile(source, tc.data, 0600); err != nil {
				t.Fatal(err)
			}
			got, err := tc.format.read(root, tc.name)
			if !tc.valid {
				if !errors.Is(err, errRRenderOutput) || got != nil {
					t.Fatalf("invalid artifact accepted: %v", err)
				}
				return
			}
			if err != nil || !bytes.Equal(got, tc.data) {
				t.Fatalf("changed artifact: %v", err)
			}
			preview := scienceRRenderResult{format: tc.format, path: source, digest: sha256.Sum256(tc.data)}
			opts := tc.format.saveOptions(i18n.Chinese, "研究.v1.qmd")
			if opts.SuggestedName != "研究.v1."+tc.format.extension() || opts.DefaultExtension != tc.format.extension() || len(opts.Filters) != 1 {
				t.Fatalf("wrong destination filter: %+v", opts)
			}
			dir := t.TempDir()
			dst := filepath.Join(dir, "研究")
			if _, err := preview.save(t.Context(), dst+".qmd"); !errors.Is(err, os.ErrInvalid) {
				t.Fatal("accepted wrong extension")
			}
			if _, err := preview.save(t.Context(), source); !errors.Is(err, os.ErrInvalid) {
				t.Fatal("replaced private artifact")
			}
			canceled, stop := context.WithCancel(t.Context())
			stop()
			if _, err := preview.save(canceled, dst); !errors.Is(err, context.Canceled) {
				t.Fatal("canceled save")
			}
			path, err := preview.save(t.Context(), dst)
			if err != nil || path != dst+"."+tc.format.extension() {
				t.Fatalf("save: %v %s", err, path)
			}
			if _, err := preview.save(t.Context(), dst); err == nil {
				t.Fatal("implicit extension overwrote existing report")
			}
			if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := preview.save(t.Context(), path); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(source, []byte("unexpected change"), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := preview.save(t.Context(), path); !errors.Is(err, documentio.ErrConflict) {
				t.Fatalf("changed report: %v", err)
			}
			saved, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(saved, tc.data) {
				t.Fatalf("changed destination: %v", err)
			}
		})
	}
}
