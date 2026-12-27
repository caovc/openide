//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/i18n"
)

func TestVisualScienceDebugRErrorAfterExit(t *testing.T) {
	h, window, wait := scienceDebugConsoleHarness(t)
	a, p := h.app, h.app.project
	d, s := &p.debug, &p.science
	client := s.client
	doc := openAgentContextFile(t, h, "probe.R", `probe <- function() {
  marker <- 7
  stop("temporary error")
}
probe()
`)
	wait("a synchronized R script", func() bool { return doc.sync.opened && a.canDebugCurrentRSession(p, doc) })
	complete := func(previous uint64) {
		t.Helper()
		wait("the original R error and console", func() bool {
			return d.generation != previous && d.activeSession() == nil && !s.busy && s.debugging == nil && strings.Contains(strings.Join(d.output, ""), "temporary error")
		})
		status := i18n.SharedFormat(a.language(), "desktop.science.debug.exitCode", map[string]string{"code": "1"})
		wait("the failed script's output and next action", func() bool {
			resume, ok := h.findPageHit(a.text.Debug.Continue)
			retry, visible := h.findPageHit(h.shared("native.rerun"))
			return d.section == debugSectionConsole && d.rExitCode == 1 && h.shows(status) && ok && resume.Disabled &&
				visible && !retry.Disabled && retry.Hint == h.shared("desktop.science.debug.rerunAfterError")
		})
		if !d.arkFiltersForNextRun() || client != s.client {
			t.Fatal("lost the negotiated settings or shared console")
		}
	}
	first := d.generation
	a.debugCurrentRSession(p, doc)
	complete(first)
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-script-exit.png")); err != nil {
			t.Fatal(err)
		}
	}
	errors := h.shared("desktop.problems.severity.error")
	configure := func(enabled bool) {
		t.Helper()
		clickPausedDebugControl(t, h, h.shared("native.viewBreakpoints"))
		note := i18n.SharedFormat(a.language(), "desktop.science.debug.filtersNext", map[string]string{"version": d.exceptions.owner.version})
		wait("translated exception choices after the script exits", func() bool {
			hit, ok := h.findPageHit(errors)
			return p.panels.breakpointsOpen && ok && !hit.Disabled && hit.Checked != enabled && hit.Hint == h.shared("desktop.science.debug.errorHint") && h.shows(note)
		})
		if !h.shows(h.shared("desktop.science.debug.functionLine")) || h.showsControl(a.text.Debug.Breakpoint.FunctionName) {
			t.Fatal("the selected Ark adapter offered an unsupported function breakpoint")
		}
		clickPausedDebugControl(t, h, errors)
		wait("the explicit next-run choice", func() bool {
			return h.pageHit(errors).Checked == enabled && d.savedExceptions[d.exceptions.owner].enabled["error"] == enabled
		})
		if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); enabled && dir != "" {
			if err := os.MkdirAll(dir, 0755); err != nil {
				t.Fatal(err)
			}
			if err := window.Screenshot(filepath.Join(dir, "openide-r-error-next-run.png")); err != nil {
				t.Fatal(err)
			}
		}
		clickPausedDebugControl(t, h, h.shared("ui.done"))
		wait("the settings dialog to close", func() bool { return !p.panels.breakpointsOpen })
	}
	configure(true)
	// A saved function name from another adapter must not send Ark an
	// unsupported command or prevent the rerun pausing at the error.
	d.functionBreakpoints = []core.DebugFunctionBreakpoint{{Name: "calculateTotal", Enabled: true}}
	second := d.generation
	clickPausedDebugControl(t, h, h.shared("native.rerun"))
	wait("the error on rerun", func() bool {
		return d.showingException() && d.exceptionStop.Description == "temporary error" && debugExecutionLine(d, doc.path) == 2 && h.showsControl("marker = 7")
	})
	program := d.activeSession()
	if d.rExitCode != 0 || d.section != debugSectionThreads {
		t.Fatal("a fresh stop inherited the previous script failure")
	}
	a.continueDebug(p)
	complete(second)
	if code := program.exitCode.Load(); code == nil || *code != 1 {
		t.Fatal("continued error did not propagate")
	}
	configure(false)
	if len(d.functionBreakpoints) != 1 || d.functionBreakpoints[0].Name != "calculateTotal" {
		t.Fatal("R debugging discarded a stored function breakpoint")
	}
	last := d.generation
	a.rerunDebug(p)
	complete(last)
}
