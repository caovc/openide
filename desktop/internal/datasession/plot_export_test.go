package datasession

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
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
		data, err := c.ExportPlot(ctx, source, format, 0, 0)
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
	if _, err := c.ExportPlot(ctx, source, "../bad", 0, 0); err == nil {
		t.Fatal("accepted invalid format")
	}
	other := filepath.Join(t.TempDir(), filepath.Base(source))
	if err := os.WriteFile(other, []byte("outside"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ExportPlot(ctx, other, "pdf", 0, 0); err == nil {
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
	if _, err := c.ExportPlot(ctx, last, "pdf", 0, 0); err == nil {
		t.Fatal("replayed a graphics callback")
	}
	if got := do("cat(calls)").Output; got != before {
		t.Fatalf("export executed a graphics callback: %q => %q", before, got)
	}
	if _, err := c.ExportPlot(ctx, source, "pdf", 0, 0); err != nil {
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
	if _, err := c.ExportPlot(ctx, source, "pdf", 0, 0); err == nil {
		t.Fatal("closed session retained plot access")
	}
}

func TestExportPlotRequestCarriesPageSize(t *testing.T) {
	for _, page := range [][2]float64{{4, 0}, {0.001, 6}, {32769, 6}, {math.NaN(), 4}, {4, math.Inf(1)}} {
		_, err := (*Client)(nil).ExportPlot(t.Context(), "plot-a.png", "pdf", page[0], page[1])
		if !errors.Is(err, errInvalidPlot) {
			t.Fatalf("page %v: %v", page, err)
		}
	}
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(dir, "plot-recorded.png")
	if err := os.WriteFile(source, []byte("png"), 0o600); err != nil {
		t.Fatal(err)
	}
	inR, inW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		inR.Close()
		inW.Close()
		outR.Close()
		outW.Close()
	})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	c := &Client{
		ctx: ctx, cancel: cancel, provider: &integrations.R,
		dir: dir, in: inW, out: bufio.NewScanner(outR), done: make(chan struct{}),
		allowPlotRequests: true,
	}
	// Close the pipes if the exchange never completes. The read below has no
	// other deadline: ExportPlot drains the reply even after cancellation.
	timer := time.AfterFunc(3*time.Second, func() {
		inR.Close()
		outW.Close()
	})
	defer timer.Stop()
	capture := func(format string, width, height float64) map[string]any {
		t.Helper()
		done := make(chan map[string]any, 1)
		go func() {
			defer close(done)
			scanner := bufio.NewScanner(inR)
			if !scanner.Scan() {
				return
			}
			var wire map[string]any
			if json.Unmarshal(scanner.Bytes(), &wire) != nil {
				return
			}
			id, _ := wire["id"].(float64)
			fmt.Fprintf(outW, "{\"id\":%d,\"ok\":false,\"error\":\"checked\",\"allowAutoRefresh\":true}\n", int(id))
			done <- wire
		}()
		_, err := c.ExportPlot(ctx, source, format, width, height)
		wire := <-done
		if wire == nil || err == nil || err.Error() != "checked" {
			t.Fatalf("%s export request: %v %+v", format, err, wire)
		}
		return wire
	}
	pdf := capture("pdf", 4, 3)
	if pdf["op"] != "exportPlot" || pdf["format"] != "pdf" || pdf["name"] != "plot-recorded.png" || pdf["width"] != 4.0 || pdf["height"] != 3.0 {
		t.Fatalf("pdf request %+v", pdf)
	}
	svg := capture("svg", 11, 8.5)
	if svg["op"] != "exportPlot" || svg["format"] != "svg" || svg["width"] != 11.0 || svg["height"] != 8.5 {
		t.Fatalf("svg request %+v", svg)
	}
	recorded := capture("pdf", 0, 0)
	if _, ok := recorded["width"]; ok {
		t.Fatalf("recorded page request %+v", recorded)
	}
	if _, ok := recorded["height"]; ok {
		t.Fatalf("recorded page request %+v", recorded)
	}
	if recorded["format"] != "pdf" || recorded["name"] != "plot-recorded.png" {
		t.Fatalf("recorded page request %+v", recorded)
	}
}

// Exercise the optional converter through the same Ark transport as the plot
// panel. Both records stay in one session, including the base page's exact size.
func TestArkSessionGGPlotExport(t *testing.T) {
	adapter := os.Getenv("OPENIDE_TEST_ARK_ADAPTER")
	if adapter == "" {
		t.Skip("set OPENIDE_TEST_ARK_ADAPTER to exercise ggplot2 in the live kernel")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	c := NewWithArk(ctx, t.TempDir(), "", func(ctx context.Context) (string, error) { return adapter, ctx.Err() })
	defer func() {
		shutdown, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		if err := c.Wait(shutdown); err != nil {
			t.Errorf("Ark shutdown: %v", err)
		}
	}()
	execute := func(code string) Response {
		t.Helper()
		r, err := c.Do(ctx, Request{Op: "execute", Code: code})
		if err != nil || !r.OK {
			t.Fatalf("ggplot2 in Ark: %v %s %.600s", err, r.Error, r.Log)
		}
		return r
	}
	deps := execute(`cat(isTRUE(capabilities("cairo")) && all(vapply(c("ggplot2","Cairo","png","rsvg"),
function(x) length(find.package(x, quiet = TRUE)) > 0L, logical(1L))))`)
	if strings.TrimSpace(deps.Output) == "FALSE" {
		t.Skip("ggplot2 PDF needs Cairo, png, rsvg and R's cairo capability")
	}
	r := execute(`library(ggplot2)
print(ggplot(mtcars, aes(wt, mpg)) + geom_point(alpha = 0.25))
pid <- Sys.getpid()
device <- dev.cur()`)
	if len(r.Plots) != 1 {
		t.Fatalf("expected a single ggplot2 page, got %d", len(r.Plots))
	}
	source := r.Plots[0]
	name := filepath.Base(source)
	if !slices.Equal(r.WholePointPDFs, []string{name}) || !slices.Contains(r.VectorPlots[name], "pdf") {
		t.Fatalf("missing ggplot PDF metadata: %v %v %v", r.WholePointPDFs, r.VectorPlots, r.VectorPlotReasons)
	}
	pdf, err := c.ExportPlot(ctx, source, "pdf", 8.27, 11.69)
	if err != nil || !bytes.HasPrefix(pdf, []byte("%PDF-")) || bytes.Contains(pdf, []byte("/Subtype /Image")) {
		t.Fatalf("expected a vector PDF from Ark: %v (%d bytes)", err, len(pdf))
	}
	base := execute(`stopifnot(identical(pid, Sys.getpid()), identical(device, dev.cur()))
plot(1:4)`)
	if len(base.Plots) != 1 || !slices.Equal(base.WholePointPDFs, []string{name}) ||
		!slices.Contains(base.VectorPlots[filepath.Base(base.Plots[0])], "pdf") {
		t.Fatalf("lost or mixed the cached pages: %v %v", base.WholePointPDFs, base.VectorPlots)
	}
	svg, err := c.ExportPlot(ctx, source, "svg", 0, 0)
	if err != nil || !bytes.Contains(svg, []byte("<path")) {
		t.Fatalf("earlier SVG is unavailable after PDF conversion: %v", err)
	}
	if paths, err := filepath.Glob(filepath.Join(c.dir, "vector-*")); err != nil || len(paths) != 0 {
		t.Fatalf("temporary plot leaked: %v %v", paths, err)
	}
}
