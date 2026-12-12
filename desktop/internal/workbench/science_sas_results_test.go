package workbench

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/1lck/Lithe-IDEA/desktop/internal/core"
	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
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
