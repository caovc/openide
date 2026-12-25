package workbench

import (
	"archive/zip"
	"bytes"
	"errors"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/documentio"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
)

// The operation, never the source YAML or a filename chosen after rendering,
// selects one of the supported single-file outputs.
type scienceRRenderFormat uint8

const (
	rRenderHTML scienceRRenderFormat = iota
	rRenderWord
	rRenderPDF
)

func (f scienceRRenderFormat) extension() string {
	switch f {
	case rRenderHTML:
		return "html"
	case rRenderWord:
		return "docx"
	case rRenderPDF:
		return "pdf"
	default:
		return ""
	}
}

func (f scienceRRenderFormat) name() string {
	if f == rRenderWord {
		return "Word"
	}
	return strings.ToUpper(f.extension())
}

func (f scienceRRenderFormat) accepts(ext string) bool {
	return f.extension() != "" && (strings.EqualFold(ext, "."+f.extension()) || f == rRenderHTML && strings.EqualFold(ext, ".htm"))
}

func (f scienceRRenderFormat) saveOptions(lang i18n.Language, path string) app.SaveFileOptions {
	name := filepath.Base(path)
	pattern := "*." + f.extension()
	if f == rRenderHTML {
		pattern += ";*.htm"
	}
	return app.SaveFileOptions{
		Title: f.saveLabel(lang), DefaultExtension: f.extension(),
		SuggestedName: strings.TrimSuffix(name, filepath.Ext(name)) + "." + f.extension(),
		Filters:       []app.FileFilter{{Name: f.name(), Pattern: pattern}},
	}
}

func (f scienceRRenderFormat) saveLabel(lang i18n.Language) string {
	if f == rRenderHTML {
		return i18n.Shared(lang, "desktop.science.render.save")
	}
	return i18n.SharedFormat(lang, "desktop.science.render.document.save", map[string]string{"format": f.name()})
}

func (f scienceRRenderFormat) status(lang i18n.Language, running bool) string {
	if f == rRenderHTML {
		if running {
			return i18n.Shared(lang, "desktop.science.render.running")
		}
		return i18n.Shared(lang, "desktop.science.render.success")
	}
	if running {
		return i18n.SharedFormat(lang, "desktop.science.render.document.running", map[string]string{"format": f.name()})
	}
	return i18n.SharedFormat(lang, "desktop.science.render.document.ready", map[string]string{"format": f.name()})
}

func (f scienceRRenderFormat) failed(lang i18n.Language) string {
	switch f {
	case rRenderPDF:
		return i18n.Shared(lang, "desktop.science.render.document.failedPDF")
	case rRenderWord:
		return i18n.Shared(lang, "desktop.science.render.document.failedWord")
	default:
		return i18n.Shared(lang, "desktop.science.render.failed")
	}
}

// Check the container before offering a save. Do not extract Word entries,
// run document content or expose binary artifacts via the HTML Viewer.
func (f scienceRRenderFormat) read(dir, file string) ([]byte, error) {
	if !f.accepts(filepath.Ext(file)) {
		return nil, errRRenderOutput
	}
	data, err := readScienceProjectFile(dir, file, htmlPreviewMaxBytes)
	if errors.Is(err, documentio.ErrTooLarge) {
		return nil, err
	}
	if err != nil {
		return nil, errRRenderOutput
	}
	ok := false
	switch f {
	case rRenderHTML:
		ok = utf8.Valid(data) && bytes.IndexByte(data, 0) < 0 && bytes.Contains(bytes.ToLower(data[:min(len(data), 4096)]), []byte("<html"))
	case rRenderPDF:
		ok = bytes.HasPrefix(data, []byte("%PDF-")) && bytes.HasSuffix(bytes.TrimSpace(data), []byte("%%EOF"))
	case rRenderWord:
		if !bytes.HasPrefix(data, []byte("PK\x03\x04")) {
			break
		}
		z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			break
		}
		types, body := 0, 0
		for _, file := range z.File {
			if file.UncompressedSize64 == 0 || !file.Mode().IsRegular() {
				continue
			}
			switch file.Name {
			case "[Content_Types].xml":
				types++
			case "word/document.xml":
				body++
			}
		}
		ok = types == 1 && body == 1
	}
	if !ok {
		return nil, errRRenderOutput
	}
	return data, nil
}
