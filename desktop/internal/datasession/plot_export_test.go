package datasession

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/integrations"
)

func TestSessionPlotExportPaths(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	write := func(path string) string {
		t.Helper()
		if err := os.WriteFile(path, []byte("test"), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	good := write(filepath.Join(root, "vector-good.pdf"))
	if err := validate(root, &Response{PlotExport: good}); err != nil {
		t.Fatal(err)
	}
	outside := write(filepath.Join(t.TempDir(), "vector-wrong.svg"))
	for _, path := range []string{outside, write(filepath.Join(root, "other.pdf")), write(filepath.Join(root, "vector-test.png")), "vector-good.pdf"} {
		if err := validate(root, &Response{PlotExport: path}); err == nil {
			t.Errorf("accepted %q", path)
		}
	}
	for i, target := range []string{good, outside} {
		link := filepath.Join(root, []string{"vector-local.pdf", "vector-external.svg"}[i])
		if err := os.Symlink(target, link); err == nil && validate(root, &Response{PlotExport: link}) == nil {
			t.Errorf("followed symbolic link %q", link)
		}
	}
}

func TestSessionVectorPlot(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 runs the bundled service with a local R installation")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	c := New(ctx, &integrations.R, t.TempDir())
	defer c.Close()
	do := func(code string) Response {
		t.Helper()
		reply, err := c.Do(ctx, Request{Op: "execute", Code: code})
		if err != nil || !reply.OK {
			t.Fatalf("R command failed: %v %+v", err, reply)
		}
		return reply
	}
	initial := do(`draws <- 0L
draw <- function() { draws <<- draws + 1L; plot(1:4, type="l", col="red", main="recorded") }
draw()
plot(1:8, type="b")
before <- dev.cur()`)
	if len(initial.Plots) != 2 {
		t.Fatalf("expected two plots, got %v", initial.Plots)
	}
	source := initial.Plots[0]
	formats := initial.VectorPlots[filepath.Base(source)]
	if !slices.Contains(formats, "pdf") {
		t.Fatalf("missing PDF capability: %v, %v", initial.VectorPlots, initial.VectorPlotReasons)
	}
	for _, format := range formats {
		data, err := c.ExportPlot(ctx, source, format)
		if err != nil {
			t.Fatal(err)
		}
		switch format {
		case "svg":
			if !bytes.Contains(data, []byte("<path")) || bytes.Contains(data, []byte("<image")) {
				t.Fatal("SVG did not contain native paths")
			}
		case "pdf":
			if !bytes.HasPrefix(data, []byte("%PDF-")) || bytes.Contains(data, []byte("/Subtype /Image")) {
				t.Fatal("expected a vector PDF")
			}
		default:
			t.Fatalf("unexpected format %q", format)
		}
	}
	if paths, err := filepath.Glob(filepath.Join(c.dir, "vector-*")); err != nil || len(paths) != 0 {
		t.Fatalf("temporary plot leaked: %v %v", paths, err)
	}
	if _, err := c.ExportPlot(ctx, source, "../bad"); err == nil {
		t.Fatal("accepted invalid format")
	}
	other := filepath.Join(t.TempDir(), filepath.Base(source))
	if err := os.WriteFile(other, []byte("outside"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ExportPlot(ctx, other, "pdf"); err == nil {
		t.Fatal("accepted another session's file")
	}
	updated := do(`stopifnot(draws == 1L, identical(dev.cur(),before),length(dev.list()) == 1L); lines(1:8,col="blue")`)
	if len(updated.Plots) != 1 {
		t.Fatalf("export disturbed incremental plotting: %v", updated.Plots)
	}
	callback := do(`calls <- 0L; plot(1:3); recordGraphics({calls <<- calls + 1L; points(1,1)},list(),.GlobalEnv)`)
	if len(callback.Plots) == 0 {
		t.Fatal("no callback plot")
	}
	last := callback.Plots[len(callback.Plots)-1]
	if callback.VectorPlotReasons[filepath.Base(last)] != "unsupported" {
		t.Fatalf("callback plot allowed: %+v", callback)
	}
	before := do("cat(calls)").Output
	if _, err := c.ExportPlot(ctx, last, "pdf"); err == nil {
		t.Fatal("replayed a graphics callback")
	}
	if got := do("cat(calls)").Output; got != before {
		t.Fatalf("export executed a graphics callback: %q => %q", before, got)
	}
	if _, err := c.ExportPlot(ctx, source, "pdf"); err != nil {
		t.Fatal("older recorded plot unavailable", err)
	}
	if got := do("cat(calls)").Output; got != before {
		t.Fatal("export replayed the current plot")
	}
	if got := do("cat(draws)").Output; strings.TrimSpace(got) != "1" {
		t.Fatal("export reran plotting script")
	}
	if err := c.Wait(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ExportPlot(ctx, source, "pdf"); err == nil {
		t.Fatal("closed session retained plot access")
	}
}
