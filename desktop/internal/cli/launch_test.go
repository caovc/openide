package cli

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/1lck/Lithe-IDEA/desktop/internal/buildinfo"
	"github.com/1lck/Lithe-IDEA/desktop/internal/core"
)

func TestTargetClassifiesActualFileAndFolder(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "-中文 file.txt")
	if err := os.WriteFile(path, []byte("text"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	client := core.NewClient()
	for _, test := range []struct {
		path string
		file bool
	}{{root, false}, {path, true}} {
		actual, file, err := Target(ctx, client, test.path)
		expected, resolveErr := filepath.EvalSymlinks(test.path)
		if err != nil || resolveErr != nil || actual != expected || file != test.file {
			t.Fatalf("classify %q: %q %v %v", test.path, actual, file, err)
		}
	}
	if _, _, err := Target(ctx, client, filepath.Join(root, "missing")); err == nil {
		t.Fatal("missing target accepted")
	}
	if actual, file, err := Target(ctx, client, ""); actual != "" || file || err != nil {
		t.Fatalf("the start screen observed %q %v %v", actual, file, err)
	}
}

// Copies meet only on the same user data; a development build never meets the installed app,
// and two development binaries meet only when they are the same build.
func TestInstanceIDSeparatesUserDataAndDevelopmentBuilds(t *testing.T) {
	data := filepath.Join(t.TempDir(), "Lithe")
	installed := InstanceID(data, "")
	if installed != buildinfo.UpdateApp+"\x00"+filepath.Clean(data) {
		t.Fatalf("installed instance ID %q does not identify OpenIDE", installed)
	}
	if InstanceID(data+string(filepath.Separator), "") != installed {
		t.Fatal("the same folder written with a trailing separator is another instance")
	}
	if InstanceID(filepath.Join(t.TempDir(), "Lithe"), "") == installed {
		t.Fatal("other user data shares the instance")
	}
	build := DevelopmentBuild()
	if build == "" || InstanceID(data, build) == installed {
		t.Fatal("a development build shares the installed app's instance")
	}
	if DevelopmentBuild() != build || InstanceID(data, build+"0") == InstanceID(data, build) {
		t.Fatal("a development binary is not named by its own build")
	}
}

func TestHandOffArgsKeepADashedPathAPath(t *testing.T) {
	if args := HandOffArgs("", nil); args == nil || len(args) != 0 {
		t.Fatalf("the start screen hands %q", args)
	}
	path := filepath.Join(t.TempDir(), "-dashed")
	if args := HandOffArgs(path, nil); !slices.Equal(args, []string{"--", path}) {
		t.Fatalf("handed %q", args)
	}
}

func TestHandOffArgsGiveALinkAsItsCanonicalHref(t *testing.T) {
	link := &core.CLILink{Kind: "plugin", PluginID: "dev.lithe.test.sample", Href: "lithe://plugins/dev.lithe.test.sample"}
	if args := HandOffArgs("", link); !slices.Equal(args, []string{link.Href}) {
		t.Fatalf("handed %q", args)
	}
}

func TestTargetOpensProjectDescriptorAsWorkspace(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"分析.Rproj", "analysis.rproj", "backup.Rproj.bak"} {
		path := filepath.Join(root, name)
		if err := os.WriteFile(path, []byte("Version: 1.0\n"), 0600); err != nil {
			t.Fatal(err)
		}
		got, file, err := Target(ctx, core.NewClient(), path)
		if name == "backup.Rproj.bak" {
			if err != nil || !file || got != path {
				t.Fatalf("regular file: %q %v %v", got, file, err)
			}
		} else if err != nil || file || got != root {
			t.Fatalf("descriptor: %q %v %v", got, file, err)
		}
	}
}

func TestDocumentTargetClassifiesResolvedFileAndKeepsOrdinaryAlias(t *testing.T) {
	project, desktop := t.TempDir(), t.TempDir()
	root, err := filepath.EvalSymlinks(project)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	for _, tc := range []struct {
		target, alias string
		file          bool
	}{
		{"data.Rproj", "shortcut", false},
		{"notes.txt", "shortcut.Rproj", true},
	} {
		path := filepath.Join(project, tc.target)
		link := filepath.Join(desktop, tc.alias)
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(path, link); err != nil {
			t.Skipf("file symlinks unavailable: %v", err)
		}
		want := root
		if tc.file {
			want = link
		}
		got, file, err := DocumentTarget(ctx, core.NewClient(), link)
		if err != nil || got != want || file != tc.file {
			t.Fatalf("%q resolved to %q, file=%v, err=%v; want %q, file=%v", tc.alias, got, file, err, want, tc.file)
		}
	}
}
