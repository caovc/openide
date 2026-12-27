package workbench

import (
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/text"
)

func TestDebugRConsoleResult(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d, s := h.app, &p.debug, &p.science
	openDebugRLocalScript(t, h, "score.R", "localA\n")
	debugLocalFixture(d)
	d.section = debugSectionConsole
	s.client = datasession.NewWithArk(p.ctx, p.root, "", nil)
	t.Cleanup(func() { s.client.Close(); s.client, s.debugging, s.busy = nil, nil, false })
	a.ensureScienceLayout(p)
	a.selectScienceTool(p, itemScience)
	dockNarrowScienceConsole(t, h)
	v := &s.panels
	s.busy, s.debugging = true, d.activeSession()
	s.debugging.console = &scienceDebugConsole{client: s.client, generation: s.rGeneration, trust: p.trust.revision}
	scope := d.vars.scopes[0]
	scope.expanded = true
	local := scope.container.nodes[0]
	local.value = "21"
	for _, name := range []string{"token", "user_password", ".hidden", "x + y", "get('secret')", "TRUE", "other$a"} {
		local.name = name
		if d.canPreviewConsoleResult(name) {
			t.Fatalf("exposed %q", name)
		}
	}
	local.name = "localA"
	v.prompt.SetText(local.name)
	h.redraw()
	h.settleChain()
	before := h.topHit(v.fieldID)
	draft, ready := a.consoleDraftTarget(p)
	if !ready {
		t.Fatal("the console is not bound to the paused frame")
	}
	a.evaluateConsoleDraft(p, draft)
	request := k.request(t, h, "evaluate")
	entry := a.consoleFrameResult(p)
	if entry == nil || !entry.console.scalar || !d.pendingRExpression(entry) {
		t.Fatal("missing pending R console evaluation")
	}
	deliverInspection(h, p, request, core.DebugOperationResult{Kind: "evaluate", Variable: &core.DebugVariable{Type: "<double>", Value: "21"}})
	scopes := k.request(t, h, "scopes")
	deliverInspection(h, p, scopes, core.DebugOperationResult{Kind: "scopes"})
	h.settleChain()
	title := i18n.SharedFormat(a.language(), "desktop.science.debug.session.lastResult", map[string]string{"number": "1"})
	button, field := h.hitLabeled(title), h.topHit(v.fieldID)
	if field.Width != before.Width || field.Height != before.Height || field.Y != before.Y || button.Width < 70 || button.Bottom() > field.Y || !h.shows("localA = 21") {
		t.Fatalf("result changed prompt geometry or disappeared: %+v / %+v / %+v", before, field, button)
	}
	progress := 100
	s.jobs.current = &datasession.ScienceJob{ID: 1, Name: "analysis-long-running.R", State: "running", Progress: &progress}
	h.redraw()
	h.settleChain()
	manager := h.hitLabeled(h.shared("desktop.science.job.title"))
	compact := h.hitLabeled(title)
	stop := h.hitLabeled(h.shared("desktop.science.job.cancel"))
	if !h.shows("100%") || manager.Right() > compact.X || compact.Right() > stop.X || stop.Right() > manager.X+shellPanelMin {
		t.Fatalf("background job controls overflow the result strip: %+v / %+v / %+v", manager, compact, stop)
	}
	d.watch.evaluated = nil
	h.redraw()
	h.settleChain()
	manager = h.hitLabeled(h.shared("desktop.science.job.title"))
	stop = h.hitLabeled(h.shared("desktop.science.job.cancel"))
	if h.showsControl(title) || !h.shows("100%") || manager.Right() > stop.X || stop.Right() > manager.X+shellPanelMin {
		t.Fatalf("background job controls overflow without a result: %+v / %+v", manager, stop)
	}
	d.watch.evaluated = entry
	s.jobs.current = nil
	entry.value = "private content"
	h.redraw()
	if h.shows(entry.value) || !h.showsControl(title) {
		t.Fatal("untrusted result exposed outside the debugger")
	}
	entry.failure = "private error"
	h.redraw()
	if h.shows(entry.failure) || !h.showsControl(title) {
		t.Fatal("error contents leaked outside the debugger")
	}
	entry.failure, entry.value = "", "21"
	stale := func() {
		t.Helper()
		if a.consoleFrameResult(p) != nil {
			t.Fatal("stale evaluation remained visible")
		}
		a.showConsoleFrameResult(p, entry)
	}
	s.rGeneration++
	stale()
	s.rGeneration--
	d.resumeID = "resume"
	stale()
	d.resumeID = ""
	d.vars.frame = 1
	stale()
	d.vars.frame = 0
	d.watch.evaluated = &debugWatchEntry{expression: local.name}
	stale()
	d.watch.evaluated = entry
	draft.editor.SetMarkedText("编", text.Range{})
	a.showConsoleFrameResult(p, entry)
	draft.editor.CancelComposition()
	if d.section != debugSectionConsole {
		t.Fatal("late activation or IME switched panels")
	}
	h.redraw()
	h.click(center(h.hitLabeled(title)))
	if d.watch.evaluated != entry || d.section != debugSectionThreads || len(k.inspections) != 0 || len(v.history) != 0 || v.prompt.Text() != local.name {
		t.Fatal("showing the result must open the existing value without replay")
	}
}
