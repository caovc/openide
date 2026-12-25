package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
)

func setRprojFixture(t *testing.T, root, body string) string {
	t.Helper()
	name := filepath.Base(root) + ".Rproj"
	if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	return name
}

func waitScriptIndent(h *harness, d *document, width int, spaces bool) {
	h.t.Helper()
	h.await("script indentation from the current project", func() bool {
		state := &h.app.project.rproj
		n, insert := d.view.IndentSettings()
		return !state.loading && n == width && insert == spaces
	})
}

func TestScienceRprojIndentEditor(t *testing.T) {
	root := t.TempDir()
	setRprojFixture(t, root, "Encoding: UTF-8\nUseSpacesForTab: Yes\nNumSpacesForTab: 2\nRestoreWorkspace: Yes\n")
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(root)
	a, p := h.app, h.app.project
	a.settings.DisableAutoSave = true
	// An R editor remains an R editor when the user changes layouts.
	p.science.provider = &integrations.SAS
	d := openAgentContextFile(t, h, "R/分析.R", "value <- 42L\n")
	waitScriptIndent(h, d, 2, true)
	summary := p.projectOptions().report
	if d.dirty() || p.science.client != nil || summary.Adopted != 3 || summary.Ignored != 1 ||
		p.rproj.report.Adopted != 1 || p.rproj.report.Ignored != 3 {
		t.Fatalf("editor choices should not start a session or rewrite its report: %+v", summary)
	}
	focusRScript(t, h, d, 0)
	h.key(gfx.KeyTab)
	if got := documentText(d); got != "  value <- 42L\n" {
		t.Fatalf("Tab inserted %q", got)
	}
	other := openAgentContextFile(t, h, "notes.txt", "x\n")
	waitScriptIndent(h, other, 4, true)
	another := openAgentContextFile(t, h, "next.Rscript", "x\n")
	waitScriptIndent(h, another, 2, true)
	a.bindSourcePreview(p, &a.problems.preview, another)
	preview := a.documentPreviewView(another)
	if preview == nil {
		t.Fatal("no editable preview")
	}
	if n, spaces := preview.IndentSettings(); n != 2 || !spaces {
		t.Fatal("editable preview lost its project setting")
	}
	a.toggleIndentation(another)
	if _, spaces := preview.IndentSettings(); spaces {
		t.Fatal("preview did not follow the status-bar choice")
	}
	a.toggleIndentation(another)
	waitScriptIndent(h, another, 2, true)
	rev := d.view.Revision()
	name := setRprojFixture(t, root, "NumSpacesForTab: 3\n")
	a.refreshIndexingForChangedFiles(p, []string{name})
	waitScriptIndent(h, d, 3, true)
	if n, spaces := another.view.IndentSettings(); n != 2 || !spaces {
		t.Fatal("a later project reply replaced a manual indentation choice")
	}
	if d.view.Revision() != rev || documentText(d) != "  value <- 42L\n" {
		t.Fatal("a preference update reformatted existing code")
	}
}

func TestScienceRprojIndentTrustAndChanges(t *testing.T) {
	root := t.TempDir()
	name := setRprojFixture(t, root, "NumSpacesForTab: 3\n")
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(root)
	a, p := h.app, h.app.project
	a.applyProjectTrust(p, false)
	d := openAgentContextFile(t, h, "source.R", "if (TRUE) {\n\tx\n}\n")
	a.reloadScienceRproj(p)
	h.await("read safe-mode summary", func() bool { return p.rproj.ready && !p.rproj.loading })
	waitScriptIndent(h, d, 4, false)
	if p.projectOptions().report.Adopted != 0 {
		t.Fatal("untrusted script received a project override")
	}
	a.applyProjectTrust(p, true)
	waitScriptIndent(h, d, 3, true)
	a.applyProjectTrust(p, false)
	waitScriptIndent(h, d, 4, false)
	a.applyProjectTrust(p, true)
	// Edits while the initial read is running schedule just one fresh read.
	token := p.rproj.token
	setRprojFixture(t, root, "NumSpacesForTab: 5\n")
	a.refreshIndexingForChangedFiles(p, []string{name, name})
	a.refreshIndexingForChangedFiles(p, []string{name})
	if !p.rproj.pending || token != p.rproj.token {
		t.Fatal("concurrent reads should be coalesced")
	}
	waitScriptIndent(h, d, 5, true)
	a.refreshIndexingForChangedFiles(p, []string{"nested/example.Rproj"})
	if p.rproj.loading {
		t.Fatal("a nested project replaced the root project")
	}
	setRprojFixture(t, root, "UseSpacesForTab: Yes\nNumSpacesForTab: 0\n")
	a.refreshIndexingForChangedFiles(p, []string{name})
	waitScriptIndent(h, d, 4, false)
	if p.rproj.report.Indent.InvalidLine != 2 {
		t.Fatal("missing invalid width location")
	}
	setRprojFixture(t, root, "UseSpacesForTab: Yes\n")
	a.refreshIndexingForChangedFiles(p, []string{name})
	waitScriptIndent(h, d, 2, true)
	if err := os.Remove(filepath.Join(root, name)); err != nil {
		t.Fatal(err)
	}
	a.refreshIndexingForChangedFiles(p, []string{name})
	waitScriptIndent(h, d, 4, false)
	if p.rproj.report.File != "" || d.dirty() {
		t.Fatal("removing .Rproj must return to file detection without edits")
	}
}

func TestScienceRprojIndentBoundaries(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	root := t.TempDir()
	setRprojFixture(t, root, "UseSpacesForTab: No\nNumSpacesForTab: 8\n")
	h.open(root)
	a, p := h.app, h.app.project
	d := openAgentContextFile(t, h, "plain.r", "value <- 3L\n")
	waitScriptIndent(h, d, 4, false)
	if v := p.projectOptions().report; v.Adopted != 1 || v.Ignored != 1 {
		t.Fatalf("unused width should not count as adopted: %+v", v)
	}
	for _, candidate := range []*document{
		{path: filepath.Join(t.TempDir(), "outside.R"), view: d.view},
		{path: d.path, view: d.view, scratch: true},
		{path: d.path, view: d.view, virtual: true},
		{path: d.path, view: d.view, large: true},
		{path: filepath.Join(root, "report.Rmd"), view: d.view},
		{path: filepath.Join(root, "analysis.sas"), view: d.view},
	} {
		if rProjectScript(p, candidate) {
			t.Fatal("applied .Rproj outside a local R script")
		}
	}
	// Leave an explicit tab choice in the R editor before renaming.
	a.toggleIndentation(d)
	a.toggleIndentation(d)
	old := d.path
	next := filepath.Join(root, "renamed.txt")
	if err := os.Rename(old, next); err != nil {
		t.Fatal(err)
	}
	a.moveOpenDocuments(p, old, next)
	waitScriptIndent(h, d, 4, true)
	if d.rIndentChoice != "" {
		t.Fatal("manual R choice survived a change of language")
	}
	a.toggleIndentation(d)
	a.toggleIndentation(d)
	a.reloadScienceRproj(p)
	waitScriptIndent(h, d, 4, true)
	if err := os.Rename(next, old); err != nil {
		t.Fatal(err)
	}
	a.moveOpenDocuments(p, next, old)
	waitScriptIndent(h, d, 4, false)
}
