package workbench

import (
	"context"
	"crypto/sha256"
	"errors"
	"os"
	"path/filepath"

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
	if !filepath.IsAbs(selected) || preview.format.extension() == "" || filepath.Clean(selected) == filepath.Clean(preview.path) {
		return "", os.ErrInvalid
	}
	var previous documentio.Baseline
	if ext := filepath.Ext(selected); ext == "" {
		// The native dialog did not confirm replacement of this extra name.
		selected += "." + preview.format.extension()
	} else if !preview.format.accepts(ext) {
		return "", os.ErrInvalid
	} else if info, err := os.Lstat(selected); !errors.Is(err, os.ErrNotExist) {
		if err != nil || !info.Mode().IsRegular() {
			return "", os.ErrInvalid
		}
		if src, e := os.Lstat(preview.path); e != nil || os.SameFile(src, info) {
			return "", os.ErrInvalid
		}
		old, err := documentio.ReadFileLimit(selected, htmlPreviewMaxBytes)
		if err != nil {
			return "", err
		}
		previous = documentio.Bytes(old)
	}
	data, err := readScienceProjectFile(filepath.Dir(preview.path), filepath.Base(preview.path), htmlPreviewMaxBytes)
	if err != nil {
		return "", err
	}
	if sha256.Sum256(data) != preview.digest {
		return "", documentio.ErrConflict
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return selected, documentio.WriteAtomicText(ctx, selected, documentio.Bytes(data), previous, htmlPreviewMaxBytes)
}

func (a *App) saveScienceRPreview(p *project, d *document, v *scienceRChunks) {
	if a.project != p || a.closingProject || d.rChunks != v || !v.current(p, d) || !v.ownsActive(p, d) ||
		v.preview == nil || v.savingPreview || !p.trust.allowed() || p.science.client == nil {
		return
	}
	ctx := p.science.client.ArtifactContext()
	preview := *v.preview
	options := preview.format.saveOptions(a.language(), d.path)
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
				if preview.format == rRenderHTML {
					a.notifyError(i18n.Shared(a.language(), "desktop.science.render.saveFailed"))
				} else {
					a.notifyError(i18n.Shared(a.language(), "desktop.science.render.document.saveFailed"))
				}
				return
			}
			a.notifySuccess(i18n.SharedFormat(a.language(), "desktop.science.render.saved", map[string]string{"name": filepath.Base(path)}))
		}
	})
}
