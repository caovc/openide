//go:build vivahead && lithevisual

package workbench

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
)

// The shared debugger bypasses ordinary execute replies. Recover pages
// from the same Ark device on detach without selecting a different tool.
func TestVisualScienceDebugRPlots(t *testing.T) {
	h, window, wait := scienceDebugConsoleHarness(t)
	a, p := h.app, h.app.project
	s, d := &p.science, &p.debug
	client, server := s.client, a.lspStatusServer()
	a.sendScience(p, datasession.Request{Op: "packages"})
	wait("the installed package list", func() bool { return !s.busy })
	attached := func() bool {
		t.Helper()
		for _, pkg := range s.packages {
			if pkg.Name == "splines" {
				return pkg.Loaded
			}
		}
		t.Fatal("missing the standard R package splines")
		return false
	}
	run := func(code string) {
		t.Helper()
		a.sendScience(p, datasession.Request{Op: "execute", Code: code})
		wait("the ordinary console command", func() bool { return !s.busy })
	}
	run("owner <- Sys.getpid(); plot(c(2, 1, 4))")
	if len(s.plotPaths) != 1 || attached() {
		t.Fatal("expected just the initial console plot and an unattached package")
	}
	first := s.plotPaths[0]
	a.selectScienceTool(p, itemScienceHelp)
	doc := openAgentContextFile(t, h, "plots.R", "library(splines)\nplot(1:5)\nplot(5:2)\nbrowser()\nstopifnot(Sys.getpid() == owner)\n")
	wait("the shared script and Help", func() bool {
		return doc.sync.opened && a.canDebugCurrentRSession(p, doc) && a.chrome.isOpen(catalogIndex[itemScienceHelp])
	})
	a.debugCurrentRSession(p, doc)
	wait("the pause after both plots", func() bool { return d.currentRFrame() && s.debugging == d.activeSession() && !d.busyRLocals() })
	a.continueDebug(p)
	wait("the refreshed console catalog", func() bool {
		return d.activeSession() == nil && s.debugging == nil && !s.busy
	})
	if s.client != client || a.lspStatusServer() != server || !attached() || !a.chrome.isOpen(catalogIndex[itemScienceHelp]) ||
		a.chrome.isOpen(catalogIndex[itemSciencePlots]) || len(s.plotPaths) != 3 || s.plotIndex != 2 ||
		s.plotPaths[0] != first || s.plotPaths[1] == s.plotPaths[2] {
		t.Fatalf("wrong session, package state, selected panel or history: plots=%v loaded=%t panels=%v", s.plotPaths, attached(), a.chrome.open)
	}
	pages := slices.Clone(s.plotPaths)
	a.selectScienceTool(p, itemSciencePlots)
	a.invalidator.Invalidate()
	wait("the final debug page", func() bool { return s.plotCanvas != nil && s.plotCanvas.state == canvasReady })
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-debug-plots.png")); err != nil {
			t.Fatal(err)
		}
	}
	for _, format := range []sciencePlotFormat{plotPNG, plotPDF} {
		if reason := a.sciencePlotFormatProblem(p, pages[2], format); reason != "" {
			t.Fatalf("%s unavailable: %s", format, reason)
		}
		dst := filepath.Join(t.TempDir(), "debug."+string(format))
		if err := h.driver.QueueSaveFile(dst, nil); err != nil {
			t.Fatal(err)
		}
		// The editor's Ark language service outlives the debugger. Wait for
		// the chosen format and its export, never for all background jobs.
		h.sendClick(center(h.hitLabeled(h.shared("desktop.science.viewer.savePlot"))))
		label := format.label(a.language())
		wait("the plot export menu", func() bool { return s.plotExportOpen && h.showsControl(label) })
		h.sendNamed(label)
		wait("the saved plot", func() bool {
			if s.plotExport != nil {
				return false
			}
			options, ok := h.driver.LastSaveFileRequest()
			return ok && options.DefaultExtension == string(format)
		})
		data, err := os.ReadFile(dst)
		if err != nil || s.plotExport != nil {
			t.Fatalf("%s export: %v, notices %v", format, err, noticeTexts(a))
		}
		if format == plotPNG {
			if _, err := png.Decode(bytes.NewReader(data)); err != nil || !bytes.Equal(data, s.plotPNG) {
				t.Fatalf("wrong PNG page: %v", err)
			}
		} else if !bytes.HasPrefix(data, []byte("%PDF-")) || bytes.Contains(data, []byte("/Subtype /Image")) {
			t.Fatal("the debug page was not exported as a vector PDF")
		}
	}
	run("detach('package:splines')")
	if attached() || !slices.Equal(pages, s.plotPaths) {
		t.Fatal("detach left a package marked as loaded or duplicated a plot")
	}
	run("plot(6:9); cat('owner=', owner == Sys.getpid(), ';', sep='')")
	if len(s.plotPaths) != 4 || !slices.Equal(s.plotPaths[:3], pages) || s.plotIndex != 3 || s.client != client || !strings.Contains(s.console, "owner=TRUE;") {
		t.Fatalf("the next console plot lost history or changed kernels: %v", s.plotPaths)
	}
}
