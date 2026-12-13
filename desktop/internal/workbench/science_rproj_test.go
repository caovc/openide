package workbench

import (
	"context"
	"testing"

	"github.com/caovc/openide/integrations"
	"github.com/caovc/openide/integrations/rproj"
)

func TestScienceRprojSummaryKind(t *testing.T) {
	ready := scienceRprojState{ready: true, report: rproj.Report{
		File: "study.Rproj", Adopted: 1, Ignored: 2, WorkspaceRestore: rproj.WorkspaceNotRestored,
	}}
	many := ready
	many.report.Others = []string{"other.Rproj"}
	truncated := ready
	truncated.report.OthersTruncated = true
	for _, tc := range []struct {
		name string
		v    scienceRprojState
		want string
	}{
		{name: "loading", v: scienceRprojState{}, want: "loading"},
		{name: "failed", v: scienceRprojState{failed: true, ready: true}, want: "failed"},
		{name: "none", v: scienceRprojState{ready: true}, want: "none"},
		{name: "not file", v: scienceRprojState{ready: true, report: rproj.Report{File: "study.Rproj", Problem: rproj.ProblemNotFile}}, want: "not_file"},
		{name: "too large", v: scienceRprojState{ready: true, report: rproj.Report{File: "study.Rproj", Problem: rproj.ProblemTooLarge}}, want: "too_large"},
		{name: "malformed", v: scienceRprojState{ready: true, report: rproj.Report{File: "study.Rproj", Problem: rproj.ProblemMalformed, Line: 4}}, want: "malformed"},
		{name: "encoding", v: scienceRprojState{ready: true, report: rproj.Report{File: "study.Rproj", Problem: rproj.ProblemEncoding, Line: 2}}, want: "encoding"},
		{name: "ready", v: ready, want: "ready"},
		{name: "many", v: many, want: "many"},
		{name: "truncated", v: truncated, want: "many_truncated"},
	} {
		if got := scienceRprojSummaryKind(tc.v); got != tc.want {
			t.Errorf("%s: got %s, want %s", tc.name, got, tc.want)
		}
	}
	if ready.report.RunsProjectScripts() || ready.report.WorkspaceRestore != rproj.WorkspaceNotRestored {
		t.Fatalf("restore decision %+v", ready.report)
	}
}

func TestScienceRprojVisibleOnlyForLocalR(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	p := &project{ctx: ctx}
	if !scienceRprojVisible(p) {
		t.Fatal("a local project whose active provider is R should show project options")
	}
	p.science.provider = &integrations.SAS
	if scienceRprojVisible(p) {
		t.Fatal("SAS should not show R project options")
	}
	p.science.provider = nil
	p.standalone = true
	if scienceRprojVisible(p) {
		t.Fatal("a standalone document should not show R project options")
	}
	p.standalone = false
	p.remote = &remoteProject{}
	if scienceRprojVisible(p) {
		t.Fatal("a remote project should not read a local project file")
	}
}
