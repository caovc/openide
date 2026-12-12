package cli

import (
	"context"
	"os"
	"path/filepath"
	"strconv"

	"github.com/1lck/Lithe-IDEA/desktop/internal/buildinfo"
	"github.com/1lck/Lithe-IDEA/desktop/internal/core"
	"github.com/1lck/Lithe-IDEA/desktop/internal/installedpackage"
	"github.com/caovc/openide/integrations"
)

// TargetKernel is the Core rule that gives an observed path its session policy.
type TargetKernel interface {
	CLIOpenTarget(context.Context, string) (core.CLITarget, error)
}

// Target makes a command-line path absolute and free of symbolic links, then observes it.
// An empty path is the start screen and observes nothing.
func Target(ctx context.Context, kernel TargetKernel, path string) (string, bool, error) {
	if path == "" {
		return "", false, nil
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", false, err
	}
	abs, err = filepath.EvalSymlinks(abs)
	if err != nil {
		return "", false, err
	}
	file, err := Observe(ctx, kernel, abs)
	if err == nil && file {
		if dir, project := integrations.ProjectFolder(abs); project {
			return dir, false, nil
		}
	}
	return abs, file, err
}

// DocumentTarget uses the same resolved project root as a launch, including
// for links to project descriptors. Keep the chosen name of an ordinary file
// so opening it again still finds its existing editor tab.
func DocumentTarget(ctx context.Context, kernel TargetKernel, path string) (string, bool, error) {
	if path == "" {
		return "", false, os.ErrInvalid
	}
	target, file, err := Target(ctx, kernel, path)
	if err != nil || !file {
		return target, file, err
	}
	name, err := filepath.Abs(path)
	return name, true, err
}

// Observe reads the native type of path and lets Core choose its session: file reports an
// isolated document session, otherwise a project. Core refuses anything but a regular file
// or a folder.
func Observe(ctx context.Context, kernel TargetKernel, path string) (bool, error) {
	info, err := os.Stat(path)
	if err != nil {
		return false, err
	}
	kind := "other"
	if info.IsDir() {
		kind = "directory"
	} else if info.Mode().IsRegular() {
		kind = "file"
	}
	target, err := kernel.CLIOpenTarget(ctx, kind)
	return target.Mode == "file", err
}

// InstanceID names the running copy that a later start hands its launch to. Copies meet only
// when they keep the same user data, so a test or a portable profile on other data runs on its
// own. build is empty for a packaged build and names the binary of a development build
// (DevelopmentBuild): such a build never meets the installed app, and a binary rebuilt while
// the earlier one still runs opens its own window instead of handing the launch to old code.
func InstanceID(dataDir, build string) string {
	id := buildinfo.UpdateApp + "\x00" + filepath.Clean(dataDir)
	if build != "" {
		id += "\x00dev\x00" + build
	}
	return id
}

// DevelopmentBuild names this development binary by its path and modification time, which a
// rebuild changes. A binary that cannot be read is still a development build.
func DevelopmentBuild() string {
	executable, err := installedpackage.Executable()
	if err != nil {
		return "dev"
	}
	info, err := os.Stat(executable)
	if err != nil {
		return executable
	}
	return executable + "\x00" + strconv.FormatInt(info.ModTime().UnixNano(), 10)
}

// HandOffArgs are the arguments a start gives the running copy. A link travels as the
// canonical lithe:// link Core returned, which that copy plans again. A path is the absolute one
// Target resolved, since that copy runs in another working directory; "--" keeps a path that
// starts with a dash a path.
func HandOffArgs(path string, link *core.CLILink) []string {
	if link != nil {
		return []string{link.Href}
	}
	if path == "" {
		return []string{}
	}
	return []string{"--", path}
}
