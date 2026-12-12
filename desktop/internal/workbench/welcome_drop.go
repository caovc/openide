package workbench

import (
	"os"

	"github.com/caovc/openide/integrations"

	"github.com/vivaui/viva/gfx"
)

// fileDrop routes files dropped on the window. The start screen opens a dropped folder as a
// project; with a project open, files dropped on a terminal are typed into it.
func (a *App) fileDrop(event gfx.FileDropEvent) gfx.EventResult {
	if a.documentOnly {
		if result, handled := a.terminalFileDrop(event); handled {
			return result
		}
		if event.Phase == gfx.FileDropDrop {
			for _, path := range event.Paths {
				info, err := os.Stat(path)
				if err != nil {
					a.operationFailed("single_file_drop", documentLogError(err))
					continue
				}
				if info.IsDir() {
					a.openProject(path)
				} else if info.Mode().IsRegular() {
					if root, project := integrations.ProjectFolder(path); project {
						a.openProject(root)
					} else if a.project == nil {
						a.openStandaloneFile(path)
					} else {
						a.openFile(a.project, path)
					}
				}
			}
		}
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	if a.project == nil {
		return a.welcomeFileDrop(event)
	}
	result, _ := a.terminalFileDrop(event)
	return result
}

// welcomeFileDrop accepts either a directory or a recognized project descriptor.
func (a *App) welcomeFileDrop(event gfx.FileDropEvent) gfx.EventResult {
	if event.Phase != gfx.FileDropDrop {
		return gfx.EventResult{}
	}
	folder := ""
	for _, path := range event.Paths {
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		if info.Mode().IsRegular() {
			if dir, ok := integrations.ProjectFolder(path); ok {
				folder = dir
				break
			}
		}
		if info.IsDir() {
			folder = path
			break
		}
	}
	if folder == "" {
		a.notifyInfo(a.text.Welcome.DropFolderOnly)
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	a.performed("workspace.drop.open", surfaceDragDrop)
	a.openProject(folder)
	return gfx.EventResult{Handled: true, Repaint: true}
}
