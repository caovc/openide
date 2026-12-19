package datasession

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPlotSourceRequest(t *testing.T) {
	loc := PlotSource{Path: "analysis.R", Line: 2, Version: "saved"}
	raw, err := json.Marshal(Request{Op: "execute", Code: "plot(1)", PlotSource: &loc})
	if err != nil || !strings.Contains(string(raw), `"plotSource":{"path":"analysis.R","line":2,"version":"saved"}`) {
		t.Fatalf("execute must carry exactly three source fields: %s, %v", raw, err)
	}
	raw, err = json.Marshal(Request{Op: "plotSource", Name: "plot-1.png", PlotVersion: loc.Version})
	var fields map[string]any
	if err != nil || json.Unmarshal(raw, &fields) != nil || fields["version"] != "saved" ||
		fields["code"] != nil || fields["plotSource"] != nil || fields["path"] != nil {
		t.Fatalf("lookup should only identify the plot and version: %s, %v", raw, err)
	}
}

func TestPlotSourceArk(t *testing.T) {
	adapter := os.Getenv("OPENIDE_TEST_ARK_ADAPTER")
	if adapter == "" {
		t.Skip("set OPENIDE_TEST_ARK_ADAPTER to the absolute path of openide-ark-lsp")
	}
	root := t.TempDir()
	loc := PlotSource{Path: "analysis.R", Line: 2, Version: "saved"}
	script := filepath.Join(root, loc.Path)
	code := "cat('once', file='draws', append=TRUE); plot(1:3)"
	if err := os.WriteFile(script, []byte("# analysis\n"+code+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	client := NewWithArk(ctx, root, "", func(ctx context.Context) (string, error) { return adapter, ctx.Err() })
	t.Cleanup(func() {
		shutdown, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		if err := client.Wait(shutdown); err != nil {
			t.Error(err)
		}
	})
	if client.MatchPlotSource(ctx, "plot-1.png", loc) || client.ArkDirectory() != "" {
		t.Fatal("a lookup started a new R session")
	}
	reply, err := client.Do(ctx, Request{Op: "execute", Code: code, PlotSource: &loc})
	if err != nil || !reply.OK || len(reply.Plots) != 1 {
		t.Fatalf("draw: %v %s %.240s", err, reply.Error, reply.Log)
	}
	png := reply.Plots[0]
	for _, other := range []PlotSource{
		{Path: "other.R", Line: 2, Version: "saved"},
		{Path: "analysis.R", Line: 1, Version: "saved"},
		{Path: "analysis.R", Line: 2, Version: "changed"},
	} {
		if client.MatchPlotSource(ctx, png, other) {
			t.Fatalf("accepted another script or stale version: %+v", other)
		}
	}
	if !client.MatchPlotSource(ctx, png, loc) || client.MatchPlotSource(ctx, filepath.Join(root, filepath.Base(png)), loc) {
		t.Fatal("failed to bind source to the session's PNG")
	}
	failed, err := client.Do(ctx, Request{Op: "execute", Code: `stop("oops")`})
	if err != nil || failed.OK || !failed.AllowAutoRefresh || !client.MatchPlotSource(ctx, png, loc) {
		t.Fatal("a failed command without task callbacks disabled an earlier plot's source")
	}
	setup, err := client.Do(ctx, Request{Op: "execute", Code: `hits <- 0L
invisible(addTaskCallback(function(...) {hits <<- hits + 1L; TRUE}, name = "plot-check"))`})
	if err != nil || !setup.OK || setup.AllowAutoRefresh {
		t.Fatalf("callback registration: %v %+v", err, setup.Error)
	}
	sequence := client.next
	if client.MatchPlotSource(ctx, png, loc) || client.next != sequence {
		t.Fatal("lookup submitted a command with a user task callback pending")
	}
	if _, err := client.ExportPlot(ctx, png, "pdf", 4, 3); err != ErrUnavailable || client.next != sequence {
		t.Fatal("vector export submitted a command with a user task callback pending")
	}
	if file, err := os.Stat(png); err != nil || file.Size() <= 0 {
		t.Fatal("the PNG must remain available without an R request")
	}
	removed, err := client.Do(ctx, Request{Op: "execute", Code: `invisible(removeTaskCallback("plot-check")); cat(hits)`})
	if err != nil || !removed.OK || strings.TrimSpace(removed.Output) != "1" || !client.MatchPlotSource(ctx, png, loc) {
		t.Fatalf("lookup must resume after callback removal without running the callback: %v %q %s", err, removed.Output, removed.Error)
	}
	if _, err := client.ExportPlot(ctx, png, "pdf", 4, 3); err != nil {
		t.Fatalf("vector export did not resume after callback removal: %v", err)
	}
	if err := os.Remove(script); err != nil {
		t.Fatal(err)
	}
	if client.MatchPlotSource(ctx, png, loc) {
		t.Fatal("located deleted script")
	}
	if draws, err := os.ReadFile(filepath.Join(root, "draws")); err != nil || string(draws) != "once" {
		t.Fatalf("lookup replayed code: %q, %v", draws, err)
	}
}
