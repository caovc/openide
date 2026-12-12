package workbench

import (
	"context"
	"slices"

	"github.com/1lck/Lithe-IDEA/desktop/internal/cli"
	"github.com/vivaui/viva/gfx"
)

// The terminal takes precedence over the single-file editor. Project windows
// accept files on a terminal only.
func (a *App) fileDrop(event gfx.FileDropEvent) gfx.EventResult {
	if a.documentOnly {
		if result, handled := a.terminalFileDrop(event); handled {
			return result
		}
		if event.Phase == gfx.FileDropDrop {
			a.openExternalPaths(event.Paths)
		}
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	if a.project != nil {
		result, _ := a.terminalFileDrop(event)
		return result
	}
	if event.Phase != gfx.FileDropDrop {
		return gfx.EventResult{}
	}
	a.openExternalPaths(event.Paths)
	return gfx.EventResult{Handled: true, Repaint: true}
}

// Resolve drops and single-file picker results off the UI thread. The start
// screen opens only the first project. The single-file editor opens each
// target in order, sending projects to their own windows.
func (a *App) openExternalPaths(paths []string) {
	paths = slices.Clone(paths)
	welcome := !a.documentOnly
	a.background(nil, kernelCallTimeout, func(ctx context.Context) func(*App) {
		type target struct {
			path string
			file bool
		}
		var targets []target
		for _, path := range paths {
			name, file, err := cli.DocumentTarget(ctx, a.kernel, path)
			if ctx.Err() != nil {
				a.backgroundFailedIn(ctx, "system_document_open", ctx.Err())
				return nil
			}
			if err != nil {
				a.backgroundFailedIn(ctx, "system_document_open", documentLogError(err))
				continue
			}
			if welcome && file {
				continue
			}
			targets = append(targets, target{name, file})
			if welcome {
				break
			}
		}
		return func(a *App) {
			if welcome {
				if a.project != nil || a.openingRoot != "" {
					return
				}
				if len(targets) == 0 {
					a.notifyInfo(a.text.Welcome.DropFolderOnly)
					return
				}
				a.performed("workspace.drop.open", surfaceDragDrop)
			}
			for _, item := range targets {
				if !item.file {
					a.openProject(item.path)
				} else if a.project == nil {
					a.openStandaloneFile(item.path)
				} else {
					a.openFile(a.project, item.path)
				}
			}
		}
	})
}
