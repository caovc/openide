package workbench

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
)

func TestSciencePackageObjectReference(t *testing.T) {
	want := `base::get("\"\\\u0009\u000a\u202e", envir = base::as.environment("package:stats"), inherits = FALSE)[[2]][[1]]`
	if got := scienceObjectReference("package:stats", "\"\\\t\n\u202e", []int{2, 1}); got != want {
		t.Errorf("quoted reference = %q, want %q", got, want)
	}
	if got := scienceObjectReference("", "mean", nil); got != "mean" {
		t.Errorf("global reference = %q", got)
	}
	for _, environment := range []string{"stats", ".GlobalEnv", "package:", "package:stats.", "package:.stats", `package:stats"); stop("oops`} {
		if got := scienceObjectReference(environment, "x", nil); got != "" {
			t.Errorf("unexpected reference for %q: %s", environment, got)
		}
	}
	for _, root := range []string{"", "\x00", "\xff"} {
		if got := scienceObjectReference("package:stats", root, nil); got != "" {
			t.Errorf("unexpected reference for %q: %s", root, got)
		}
	}
	if got := scienceObjectReference("package:stats", ".lm.fit", []int{0}); got != "" {
		t.Errorf("unexpected subscript in %s", got)
	}
}

func TestSciencePackageObjectReferenceRoundTripR(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 validates references with Rscript")
	}
	code := fmt.Sprintf(`
lm <- .lm.fit <- mtcars <- "shadow"
get <- as.environment <- function(...) stop("shadowed")
stopifnot(identical(%s, stats::lm), identical(%s, stats::.lm.fit),
          identical(%s, datasets::mtcars[[11]][[1]]))
`, scienceObjectReference("package:stats", "lm", nil), scienceObjectReference("package:stats", ".lm.fit", nil),
		scienceObjectReference("package:datasets", "mtcars", []int{11, 1}))
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "Rscript", "--vanilla", "-")
	cmd.Dir, cmd.Stdin = t.TempDir(), strings.NewReader(code)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("bad package reference: %v\n%s", err, out)
	}
}

func TestSciencePackageReferenceCopyAndInsertLeaveBindingDeferred(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	v := &s.panels.objects
	v.environment = "package:stats"
	row := v.newRow("lm", nil, &datasession.Object{Name: "lm", Binding: "lazy"})
	original, copied := treeCopyText, ""
	t.Cleanup(func() { treeCopyText = original })
	treeCopyText = func(text string) error { copied = text; return nil }
	a.useScienceObjectReference(p, row, false, surfaceButton)
	a.useScienceObjectReference(p, row, true, surfaceButton)
	want := `base::get("lm", envir = base::as.environment("package:stats"), inherits = FALSE)`
	if copied != want || s.panels.prompt.Text() != want {
		t.Fatalf("copied %q, inserted %q", copied, s.panels.prompt.Text())
	}
	v.environment, copied = "", ""
	a.useScienceObjectReference(p, row, false, surfaceButton)
	a.useScienceObjectReference(p, row, true, surfaceButton)
	if copied != "" || s.panels.prompt.Text() != want || s.client != nil || s.busy || len(s.panels.history) != 0 {
		t.Fatal("stale reference copied or inserted, or a reference started an R request")
	}
}

func TestSciencePackageResolveRejectsStaleAndUnsafeBindings(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	v := &s.panels.objects
	v.environment = "package:stats"
	v.environments = []string{v.environment}
	row := v.newRow("lm", nil, &datasession.Object{Name: "lm", Binding: "lazy"})
	v.rows, v.indices = []scienceObjectRow{row}, []int{0}
	p.trust.codeAllowed.Store(true)
	client := datasession.New(p.ctx, &integrations.R, p.root)
	s.client = client
	defer func() { client.Close(); s.client = nil }()
	if !row.packagePromise() || !a.canResolveScienceObject(p, client, row) {
		t.Fatal("live package promise is unavailable")
	}
	if req := row.request("resolveObject"); req.Name != "lm" || req.Environment != "package:stats" || req.ObjectKey != row.key || len(req.ObjectPath) != 0 {
		t.Fatalf("incomplete row request: %+v", req)
	}
	for _, change := range []func(*scienceObjectRow){
		func(r *scienceObjectRow) { r.environment = "" },
		func(r *scienceObjectRow) { r.environment = "other" },
		func(r *scienceObjectRow) { r.item = &datasession.Object{Name: "lm", Binding: "active"} },
		func(r *scienceObjectRow) { r.item = &datasession.Object{Name: "lm"} },
		func(r *scienceObjectRow) { r.root = "alias" },
		func(r *scienceObjectRow) { r.path = []int{1} },
	} {
		bad := row
		change(&bad)
		if bad.packagePromise() {
			t.Errorf("ineligible binding accepted: %+v", bad)
		}
	}
	stale := row
	stale.key++
	a.resolveScienceObject(p, client, stale)
	stale = row
	stale.item = &datasession.Object{Name: "lm", Binding: "lazy"}
	a.resolveScienceObject(p, client, stale)
	v.environment = "package:base"
	a.resolveScienceObject(p, client, row)
	v.environment = "package:stats"
	s.busy = true
	a.resolveScienceObject(p, client, row)
	s.busy = false
	client.Close()
	a.resolveScienceObject(p, client, row)
	if v.selected != 0 || s.busy {
		t.Fatal("stale click started a resolve operation")
	}
}
