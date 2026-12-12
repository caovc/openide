package fileassociations

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/1lck/Lithe-IDEA/desktop/internal/cli"
	"github.com/1lck/Lithe-IDEA/desktop/internal/core"
	"github.com/1lck/Lithe-IDEA/desktop/internal/editor/syntax"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/tools/manifest"
)

func TestFileAssociationsMatchBundledSyntaxAndNativePackages(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	formats, err := Catalog(ctx, core.NewClient())
	if err != nil {
		t.Fatal(err)
	}
	packaged, err := manifest.Load(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if len(formats) != len(packaged.App.FileTypes) || len(formats) < 2 {
		t.Fatalf("catalog=%d, native package=%d", len(formats), len(packaged.App.FileTypes))
	}
	registry := syntax.NewRegistry()
	documents := integrations.TextExtensions()
	for index, format := range formats {
		kind := packaged.App.FileTypes[index]
		if len(kind.Extensions) != 1 || kind.Extensions[0] != strings.TrimPrefix(format.Extension, ".") {
			t.Fatalf("native package type %+v differs from settings %+v", kind, format)
		}
		if format.Extension == ".rlib" || format.Extension == ".svgz" {
			t.Fatalf("non-text container included: %s", format.Extension)
		}
		if format.Language == "plaintext" && slices.Contains(documents, format.Extension) {
			continue
		}
		language, ok := registry.ForPath("sample" + format.Extension)
		if !ok || language.ID != format.Language || (format.Language != "plaintext" && language.Scope == "") {
			t.Fatalf("catalog entry %+v does not resolve to bundled highlighting: %+v", format, language)
		}
	}
}

func TestIntegrationAssociationsRouteProjectAndSourceFiles(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	kernel := core.NewClient()
	formats, err := Catalog(ctx, kernel)
	if err != nil {
		t.Fatal(err)
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{".R", ".Rscript", ".Rproj", ".sas"} {
		ext := strings.ToLower(suffix)
		// Check the selection with Core without changing a real OS default.
		current := []core.FileAssociationObservation{{Extension: ext}}
		plan, err := kernel.PlanFileAssociations(ctx, formats, []string{ext}, current, current)
		if err != nil || plan.Conflict || !slices.Equal(plan.Extensions, []string{ext}) {
			t.Fatalf("registering %s: %+v, %v", suffix, plan, err)
		}
		path := filepath.Join(root, "分析"+suffix)
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
		want, single := path, true
		if suffix == ".Rproj" {
			want, single = root, false
		}
		// An OS handler may start an executable or deliver an open-file event.
		check := func(got string, file bool, err error) {
			t.Helper()
			if err != nil || got != want || file != single {
				t.Fatalf("opening %s: %q, file=%v, %v; want %q, file=%v", suffix, got, file, err, want, single)
			}
		}
		check(cli.Target(ctx, kernel, path))
		check(cli.DocumentTarget(ctx, kernel, path))
	}
}
