package workbench

import (
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations/sasflow"
)

func TestSASReportHistoryBoundsAndSource(t *testing.T) {
	var v sasResults
	code := "/*\t " + strings.Repeat("报告", 80) + " */\nproc print data=sashelp.class; run;"
	for range 32 {
		v.record(datasession.Request{Code: code}, datasession.Response{Widget: "/session/ods/index.html"})
	}
	if len(v.items) != 30 || v.tab != sasReport || !strings.HasPrefix(v.items[0].title, "#32 ") || strings.Contains(v.items[0].title, "\t") || !utf8.ValidString(v.items[0].title) || v.items[0].value(sasSource) != code {
		t.Fatalf("history lost the original submitted code or limit: %+v", v.items[0])
	}
	v.clearHTML()
	for _, r := range v.items {
		if r.html != "" {
			t.Fatal("old report survived its session")
		}
	}
	v.record(datasession.Request{}, datasession.Response{Output: strings.Repeat("x", 8<<20)})
	if len(v.items) != 1 || v.tab != sasListing {
		t.Fatal("oversized history was retained")
	}
	v.record(datasession.Request{}, datasession.Response{Error: "Failed"})
	if len(v.items) != 1 || v.tab != sasLog || !strings.Contains(v.items[0].value(sasLog), "Failed") {
		t.Fatal("missing error")
	}
}

func TestSASLogLevelsAndReset(t *testing.T) {
	var d sasDiagnostics
	d.update("  NOTE: 10 observations\nWARNING: truncated.\n错误：无此变量\n ERROR 180-322: Invalid statement\n11    put 'ERROR:';\n")
	if d.counts != [4]int{0, 2, 1, 1} || !strings.Contains(d.matching[1], "180-322") || strings.Contains(d.matching[1], "put") {
		t.Fatalf("counts = %v, error lines = %q", d.counts, d.matching[1])
	}
	d.update("")
	if d.counts != [4]int{} || d.matching[2] != "" {
		t.Fatal("stale lines")
	}
}

func TestSASListingDoesNotRefreshRPackages(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	seedSASLibrary(&p.science)
	a.ensureScienceLayout(p)
	a.openToolWindow(itemSciencePackages)
	a.receiveScience(p, datasession.Request{Op: "execute", Code: "proc print; run;"}, datasession.Response{OK: true, Output: "Report"}, nil)
	if p.science.busy || p.science.client != nil || !a.chrome.isOpen(catalogIndex[itemScienceViewer]) || p.science.sasResults.items[0].listing != "Report" {
		t.Fatal("expected a SAS listing with no other operation")
	}
	a.receiveScience(p, datasession.Request{Op: "execute", Code: "bad;"}, datasession.Response{Error: "syntax", Log: "ERROR 180-322: Invalid statement"}, nil)
	if !a.chrome.isOpen(catalogIndex[itemScienceLog]) || p.science.sasResults.tab != sasLog {
		t.Fatal("failed submission did not select the log")
	}
}

func TestSASReportHistoryAcrossRuns(t *testing.T) {
	s := &scienceState{}
	const flow = "monthly.json"
	s.sasFlowView.name = flow
	s.sasFlowView.steps = []sasflow.Step{{Title: "Means", Code: "proc means; run;"}}
	s.sasResults.bind(s)
	submit := func(token, code, log string) {
		t.Helper()
		if s.sasFlowView.run.Token != token {
			t.Fatalf("token = %q, want %s", s.sasFlowView.run.Token, token)
		}
		s.sasResults.record(datasession.Request{FlowStep: token, Code: code}, datasession.Response{Log: log})
	}
	if !s.sasFlowView.run.Begin(1, 0, 1, "token-1") {
		t.Fatal("begin")
	}
	submit("token-1", "proc means; run;", "NOTE: first")
	s.sasFlowView.run.Finish("token-1", true, "")
	if !s.sasFlowView.run.Begin(1, 0, 1, "token-2") {
		t.Fatal("second begin")
	}
	submit("token-2", "proc means data=sashelp.class; run;", "NOTE: second")
	s.sasFlowView.run.Finish("token-2", true, "")
	s.sasFlowView.name = "yearly.json"
	if !s.sasFlowView.run.Begin(1, 0, 1, "token-3") {
		t.Fatal("other flow")
	}
	submit("token-3", "proc means; run;", "NOTE: yearly")

	step := sasStepKey(flow, 0)
	first, ok1 := s.sasResults.findRun(flow, step, 1)
	second, ok2 := s.sasResults.findRun(flow, step, 2)
	_, wrong := s.sasResults.findRun("yearly.json", step, 1)
	yearly, ok3 := s.sasResults.findRun("yearly.json", sasStepKey("yearly.json", 0), 3)
	if !ok1 || !ok2 || !ok3 || wrong || !strings.Contains(first.Log, "first") || !strings.Contains(second.Log, "second") || !strings.Contains(yearly.Log, "yearly") {
		t.Fatalf("lookup first=%q second=%q yearly=%q ok=%v %v %v wrong=%v", first.Log, second.Log, yearly.Log, ok1, ok2, ok3, wrong)
	}
	if _, ok := s.sasResults.findRun("yearly.json", sasStepKey("yearly.json", 0), 1); ok {
		t.Fatal("run 1 of another flow was reused")
	}
	hits := s.sasResults.query(flow, "Means", "")
	if len(hits) != 2 || hits[0].Log == hits[1].Log {
		t.Fatalf("runs = %+v", hits)
	}
	numbered := s.sasResults.query(flow, "1", "2")
	if len(numbered) != 1 || !strings.Contains(numbered[0].Log, "second") {
		t.Fatalf("step and run = %+v", numbered)
	}
}

func TestSASReportHistoryStaleSource(t *testing.T) {
	const stored = "data one; run;\n"
	line, kind := sasJumpLine(stored, stored, "1    data one; run;")
	if kind != sasJumpReady || line != 1 {
		t.Fatalf("matching source line=%d kind=%d", line, kind)
	}
	line, kind = sasJumpLine(stored, "data changed; run;\n", "1    data one; run;")
	if kind != sasJumpStale || line != 0 {
		t.Fatalf("stale source jumped to line %d", line)
	}
	if line, kind = sasJumpLine(stored, stored, "2    run;"); kind != sasJumpNone || line != 0 {
		t.Fatal("opened a line the submission does not have")
	}
	s := &scienceState{}
	s.sasFlowView.name = "monthly.json"
	s.sasFlowView.steps = []sasflow.Step{{Title: "Prepare", Code: "data changed; run;\n"}}
	s.sasResults.recordAt(sasLogPlace{Flow: "monthly.json", StepID: sasStepKey("monthly.json", 0), StepTitle: "Prepare", Run: 4}, datasession.Request{Code: stored}, datasession.Response{Log: "1    data one; run;\n"})
	hit, ok := s.sasResults.findRun("monthly.json", sasStepKey("monthly.json", 0), 4)
	if !ok {
		t.Fatal("missing run")
	}
	s.sasResults.tab = sasLog
	s.sasResults.revealLine = 4
	got, kind := s.openSASLogLine(hit, "1    data one; run;")
	if kind != sasJumpStale || got != 0 || s.sasResults.revealLine != 0 || s.sasResults.tab != sasLog {
		t.Fatalf("opened line %d tab %d after the step changed", got, s.sasResults.tab)
	}
	s.sasFlowView.steps[0].Code = stored
	got, kind = s.openSASLogLine(hit, "1    data one; run;")
	if kind != sasJumpReady || got != 1 || s.sasResults.revealLine != 1 || s.sasResults.tab != sasSource {
		t.Fatalf("matching step line=%d tab=%d kind=%d", got, s.sasResults.tab, kind)
	}
}

func TestSASReportHistoryDoesNotScrollPreviousLine(t *testing.T) {
	const source = "line1\nline2\nline3\nline4\nline5\nline6\n"
	var s scienceState
	s.sasResults.record(datasession.Request{Code: source}, datasession.Response{Log: "5    line5;"})
	hit := s.sasResults.items[0].hit(0)
	got, kind := s.openSASLogLine(hit, "5    line5;")
	if kind != sasJumpReady || got != 5 || s.sasResults.revealLine != 5 || s.sasResults.tab != sasSource {
		t.Fatalf("open line=%d kind=%d reveal=%d tab=%d", got, kind, s.sasResults.revealLine, s.sasResults.tab)
	}
	s.sasResults.record(datasession.Request{Code: "proc print; run;"}, datasession.Response{Output: "The MEANS Procedure"})
	if s.sasResults.revealLine != 0 {
		t.Fatalf("new submission left the previous line %d", s.sasResults.revealLine)
	}
	if s.sasResults.selected != 0 || s.sasResults.tab == sasSource || s.sasResults.items[0].source == source {
		t.Fatal("the new submission did not take the selection")
	}
	s.sasResults.tab = sasSource
	if line := s.sasResults.sourceScrollLine(); line != 0 {
		t.Fatalf("scrolled to line %d of the previous submission", line)
	}
}

func TestSASLogLevelsTruncationNotice(t *testing.T) {
	en := i18n.Shared(i18n.English, "desktop.science.truncated")
	zh := i18n.Shared(i18n.Chinese, "desktop.science.truncated")
	if en == "" || zh == "" || en == zh {
		t.Fatalf("truncation sentences en=%q zh=%q", en, zh)
	}
	var clean sasResults
	clean.record(datasession.Request{Code: "proc print; run;"}, datasession.Response{Log: "NOTE: ready"})
	if clean.truncationNotice(i18n.English, "") != "" {
		t.Fatal("complete log claimed it was truncated")
	}
	ready := clean.exportText(i18n.English, []sasLogHit{clean.items[0].hit(0)})
	if strings.Contains(ready, en) || !strings.Contains(ready, "NOTE: ready") {
		t.Fatalf("export = %q", ready)
	}
	session := en + "\nERROR: late\nNOTE: kept\n"
	var d sasDiagnostics
	d.update(session)
	if d.counts != [4]int{0, 1, 0, 1} || strings.Contains(d.matching[1], en) {
		t.Fatalf("the level filter became the only truncation signal: %q counts=%v", d.matching[1], d.counts)
	}
	var shown sasResults
	if got := shown.truncationNotice(i18n.Chinese, session); got != zh {
		t.Fatalf("notice = %q", got)
	}
	var dropped sasResults
	dropped.record(datasession.Request{Code: "proc print; run;"}, datasession.Response{Log: "NOTE: old"})
	dropped.record(datasession.Request{}, datasession.Response{Output: strings.Repeat("x", 8<<20)})
	if len(dropped.items) != 1 || dropped.truncationNotice(i18n.English, "") != en {
		t.Fatal("dropped runs did not say the log was truncated")
	}
	exported := dropped.exportText(i18n.English, []sasLogHit{dropped.items[0].hit(0)})
	if !strings.Contains(exported, en) {
		t.Fatal("export hid the truncation")
	}
}

func TestSASLogLevelsClearScope(t *testing.T) {
	var v sasResults
	v.recordAt(sasLogPlace{Flow: "monthly.json", StepID: sasStepKey("monthly.json", 0), StepTitle: "Prepare"}, datasession.Request{Code: "data one; run;"}, datasession.Response{Log: "NOTE: one"})
	v.recordAt(sasLogPlace{Flow: "monthly.json", StepID: sasStepKey("monthly.json", 1), StepTitle: "Prepare"}, datasession.Request{Code: "data two; run;"}, datasession.Response{Log: "NOTE: two"})
	v.logOmitted = true
	if session, ok := v.confirmClear(sasClearSession); ok || session || len(v.items) != 2 {
		t.Fatal("cleared without a scope")
	}
	ref := sasLogRef{Flow: "monthly.json", StepID: sasStepKey("monthly.json", 0), Run: 1}
	v.askClear([]sasLogRef{ref})
	if !v.clearPrompt.open || !v.clearPrompt.armed || len(v.items) != 2 {
		t.Fatal("clear did not ask which scope")
	}
	v.dismissClear()
	if session, ok := v.confirmClear(sasClearSelected); ok || session || len(v.items) != 2 {
		t.Fatal("dismissed clear still removed records")
	}
	v.askClear([]sasLogRef{ref})
	kept := "ERROR: session"
	session, ok := v.confirmClear(sasClearSession)
	if !ok || !session {
		t.Fatal("session scope was not confirmed")
	}
	if session {
		kept = ""
	}
	if kept != "" || len(v.items) != 2 || !v.logOmitted {
		t.Fatal("session scope removed retained runs")
	}
	v.askClear([]sasLogRef{ref})
	if _, ok := v.confirmClear(sasClearSelected); !ok || len(v.items) != 1 || strings.Contains(v.items[0].log, "one") || !strings.Contains(v.items[0].log, "two") || v.items[0].stepID == ref.StepID {
		t.Fatalf("selected clear mixed same-named steps: %+v", v.items)
	}
	if !v.logOmitted {
		t.Fatal("clearing one record forgot the omitted runs")
	}
	v.askClear(nil)
	if _, ok := v.confirmClear(sasClearRuns); !ok || len(v.items) != 0 || v.logOmitted {
		t.Fatal("clearing all retained runs left records or the truncation flag")
	}
}

func TestSASLogExportKeepsRecords(t *testing.T) {
	var v sasResults
	v.recordAt(sasLogPlace{Flow: "monthly.json", StepID: sasStepKey("monthly.json", 0), StepTitle: "Prepare"}, datasession.Request{Code: "data one; run;"}, datasession.Response{Log: "NOTE: one"})
	v.recordAt(sasLogPlace{Flow: "monthly.json", StepID: sasStepKey("monthly.json", 1), StepTitle: "Prepare"}, datasession.Request{Code: "data two; run;"}, datasession.Response{Log: "NOTE: two"})
	before := []string{v.items[0].log, v.items[1].log, v.items[0].stepID, v.items[1].stepID}
	hits := []sasLogHit{v.items[0].hit(0), v.items[1].hit(1)}
	var got string
	err := v.exportHits(i18n.English, hits, func(text string) error {
		got = text
		return errors.New("disk full")
	})
	if err == nil || err.Error() != "disk full" {
		t.Fatalf("export error = %v", err)
	}
	if !strings.Contains(got, "NOTE: one") || !strings.Contains(got, "NOTE: two") {
		t.Fatalf("export dropped a record before failing: %q", got)
	}
	if len(v.items) != 2 || v.items[0].log != before[0] || v.items[1].log != before[1] || v.items[0].stepID != before[2] || v.items[1].stepID != before[3] {
		t.Fatal("failed export changed the original records")
	}
}

func TestSASLogExportSelectedRecords(t *testing.T) {
	var v sasResults
	record := func(index int, note string) {
		v.recordAt(sasLogPlace{
			Flow: "monthly.json", StepID: sasStepKey("monthly.json", index), StepTitle: "Prepare",
		}, datasession.Request{Code: "data " + note + "; run;"}, datasession.Response{Log: "NOTE: " + note})
	}
	record(0, "one")
	record(1, "two")
	record(2, "left")
	left := v.items[0].hit(0)
	two := v.items[1].hit(1)
	one := v.items[2].hit(2)
	if one.StepID == two.StepID || one.StepID == left.StepID || one.StepTitle != two.StepTitle || two.StepTitle != left.StepTitle {
		t.Fatalf("same-named steps were not distinct: %+v %+v %+v", one, two, left)
	}
	// The newest run starts selected. Checking the other two, then clearing the newest, exports those two.
	v.toggleRef(one.ref())
	v.toggleRef(two.ref())
	v.toggleRef(left.ref())
	beforeLog := []string{v.items[0].log, v.items[1].log, v.items[2].log}
	beforeStep := []string{v.items[0].stepID, v.items[1].stepID, v.items[2].stepID}
	hits := v.selectedHits()
	if len(hits) != 2 || hits[0].StepID == hits[1].StepID || hits[0].Log == hits[1].Log {
		t.Fatalf("selection = %+v", hits)
	}
	var got string
	err := v.exportSelected(i18n.English, func(text string) error {
		got = text
		return errors.New("disk full")
	})
	if err == nil || err.Error() != "disk full" {
		t.Fatalf("export error = %v", err)
	}
	if !strings.Contains(got, "NOTE: one") || !strings.Contains(got, "NOTE: two") || strings.Contains(got, "NOTE: left") ||
		strings.Count(got, "NOTE: one") != 1 || strings.Count(got, "NOTE: two") != 1 {
		t.Fatalf("export = %q", got)
	}
	if len(v.items) != 3 {
		t.Fatalf("len = %d", len(v.items))
	}
	for i := range beforeLog {
		if v.items[i].log != beforeLog[i] || v.items[i].stepID != beforeStep[i] {
			t.Fatalf("failed export changed record %d: %+v", i, v.items[i])
		}
	}
	kept := v.selectedHits()
	if len(kept) != 2 || kept[0].Log == kept[1].Log {
		t.Fatalf("failed export dropped the selection: %+v", kept)
	}
}

func TestSASLogExportSameStepName(t *testing.T) {
	s := &scienceState{}
	const flow = "monthly.json"
	s.sasFlowView.name = flow
	s.sasFlowView.steps = []sasflow.Step{
		{Title: "Prepare", Code: "data one; run;"},
		{Title: "Prepare", Code: "data two; run;"},
	}
	s.sasResults.bind(s)
	if !s.sasFlowView.run.Begin(2, 0, 2, "a") {
		t.Fatal("begin")
	}
	s.sasResults.record(datasession.Request{FlowStep: "a", Code: "data one; run;"}, datasession.Response{Log: "NOTE: one"})
	if !s.sasFlowView.run.Finish("a", true, "b") {
		t.Fatal("did not advance to the second step")
	}
	s.sasResults.record(datasession.Request{FlowStep: "b", Code: "data two; run;"}, datasession.Response{Log: "NOTE: two"})
	one, ok1 := s.sasResults.findRun(flow, sasStepKey(flow, 0), 1)
	two, ok2 := s.sasResults.findRun(flow, sasStepKey(flow, 1), 2)
	if !ok1 || !ok2 || one.StepID == two.StepID || one.StepTitle != "Prepare" || two.StepTitle != "Prepare" {
		t.Fatalf("identity one=%+v two=%+v", one, two)
	}
	if strings.Contains(one.Log, "two") || strings.Contains(two.Log, "one") {
		t.Fatal("steps with the same name reused a log")
	}
	named := s.sasResults.query(flow, "Prepare", "")
	if len(named) != 2 || named[0].StepID == named[1].StepID || named[0].Log == named[1].Log {
		t.Fatal("title search merged the two steps")
	}
	var got string
	if err := s.sasResults.exportHits(i18n.English, []sasLogHit{one}, func(text string) error {
		got = text
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got, "NOTE: two") || !strings.Contains(got, "NOTE: one") || len(s.sasResults.items) != 2 {
		t.Fatalf("export = %q items=%d", got, len(s.sasResults.items))
	}
}
