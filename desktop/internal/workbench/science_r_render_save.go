package workbench

import (
	"context"
	"crypto/sha256"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/caovc/openide/desktop/internal/documentio"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
)

// Pin the verified output. A save never invokes the renderer again, even
// when a different document or Viewer entry becomes active in the meantime.
func (preview scienceRRenderResult) save(ctx context.Context, selected string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if !filepath.IsAbs(selected) {
		return "", os.ErrInvalid
	}
	var previous []byte
	missing := false
	switch strings.ToLower(filepath.Ext(selected)) {
	case "":
		// The native dialog did not confirm replacement of this extra name.
		selected += ".html"
		missing = true
	case ".html", ".htm":
		if info, err := os.Lstat(selected); errors.Is(err, os.ErrNotExist) {
			missing = true
		} else if err != nil || !info.Mode().IsRegular() {
			return "", os.ErrInvalid
		} else {
			previous, err = documentio.ReadFileLimit(selected, htmlPreviewMaxBytes)
			if err != nil {
				return "", err
			}
		}
	default:
		return "", os.ErrInvalid
	}
	data, err := readScienceRRenderFile(filepath.Dir(preview.path), filepath.Base(preview.path), htmlPreviewMaxBytes)
	if err != nil {
		return "", err
	}
	if sha256.Sum256(data) != preview.digest {
		return "", documentio.ErrConflict
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if missing {
		return selected, documentio.WriteMissingText(selected, documentio.Bytes(data), htmlPreviewMaxBytes)
	}
	return selected, documentio.WriteGuardedLimit(selected, data, previous, htmlPreviewMaxBytes)
}

func (a *App) saveScienceRPreview(p *project, d *document, v *scienceRChunks) {
	if a.project != p || d.rChunks != v || !v.current(p, d) || !v.ownsActive(p, d) ||
		v.preview == nil || v.savingPreview || !p.trust.allowed() || p.science.client == nil {
		return
	}
	ctx := p.science.client.ArtifactContext()
	preview := *v.preview
	name := filepath.Base(d.path)
	options := app.SaveFileOptions{
		Title:            i18n.Shared(a.language(), "desktop.science.render.save"),
		DefaultExtension: "html", SuggestedName: strings.TrimSuffix(name, filepath.Ext(name)) + ".html",
		Filters: []app.FileFilter{{Name: "HTML", Pattern: "*.html;*.htm"}},
	}
	v.savingPreview = true
	a.background(p, 0, func(context.Context) func(*App) {
		path, err := app.SaveFile(options)
		if err == nil && path != "" && ctx.Err() == nil && p.trust.allowed() {
			path, err = preview.save(ctx, path)
		}
		return func(a *App) {
			v.savingPreview = false
			if errors.Is(err, app.ErrCanceled) || errors.Is(err, context.Canceled) ||
				err == nil && path == "" || ctx.Err() != nil || !p.trust.allowed() {
				return
			}
			if err != nil {
				a.operationFailed("science_render_save", documentLogError(err))
				a.notifyError(i18n.Shared(a.language(), "desktop.science.render.saveFailed"))
				return
			}
			a.notifySuccess(i18n.SharedFormat(a.language(), "desktop.science.render.saved", map[string]string{"name": filepath.Base(path)}))
		}
	})
}
