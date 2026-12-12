package workbench

import (
	"strings"
	"testing"

	"github.com/1lck/Lithe-IDEA/desktop/internal/core"
	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
	"github.com/caovc/openide/integrations/sascode"
)

func seedSASTasks(s *scienceState) {
	s.provider = &integrations.SAS
	s.objects = []datasession.Object{{Name: "WORK.SALES", Table: true, Rows: 250, Columns: 3}, {Name: "WORK.STORES", Table: true, Rows: 10, Columns: 2}}
	s.schemaName = "WORK.SALES"
	s.schema = []datasession.Column{
		{Name: "store", Type: "character", Label: "Store ID"},
		{Name: "amount", Type: "numeric", Format: "DOLLAR10."},
		{Name: "units", Type: "numeric"},
	}
}

func TestScienceSASTaskSchemaAndJoin(t *testing.T) {
	s := &scienceState{}
	seedSASTasks(s)
	d := &sasTaskDraft{spec: sascode.Task{Mode: "query", Source: sascode.Table{Name: "WORK.SALES"}}}
	d.acceptSchema(s)
	if len(d.columns) != 3 || len(d.numeric) != 2 || d.numeric[0] != 2 {
		t.Fatal("wrong source columns")
	}
	d.spec.Join.Kind, d.partner = "left", "WORK.STORES"
	s.schemaName = d.partner
	s.schema = []datasession.Column{{Name: "store", Type: "character"}, {Name: "city", Type: "character"}}
	d.acceptSchema(s)
	d.acceptSchema(s)
	d.spec.Columns = []int{2, 5}
	d.spec.Filters = []sascode.Filter{{Column: 5, Op: "eq", Value: "Paris"}}
	code, err := d.spec.Build()
	if err != nil || len(d.columns) != 5 || !strings.Contains(code, "a.'amount'n") || !strings.Contains(code, "b.'city'n") {
		t.Fatalf("join changed source fields: %v\n%s", err, code)
	}
	d.spec.Join.Kind = ""
	d.discardPartner()
	if len(d.spec.Columns) != 1 || d.spec.Columns[0] != 2 || len(d.spec.Filters) != 0 || len(d.columns) != 3 {
		t.Fatal("columns from a previous join survived after removing the partner")
	}
}

func TestScienceSASTaskWorkflow(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	s := &p.science
	seedSASTasks(s)
	a.openToolWindow(itemSciencePackages)
	h.settleChain()
	h.clickLabeled(h.shared("desktop.sasTasks.query"))
	h.settleChain()
	d := s.sasTaskView.task
	if d == nil || !d.ready() || s.client != nil {
		t.Fatal("task did not use cached metadata")
	}
	h.clickLabeled(h.shared("desktop.sasTasks.addColumn"))
	h.clickLabeled(h.shared("desktop.scienceQuery.addFilter"))
	h.clickLabeled(h.shared("desktop.scienceQuery.value"))
	h.typeText("O'Brien")
	h.settleChain()
	if code, err := d.spec.Build(); err != nil || !strings.Contains(code, "'O''Brien'") {
		t.Fatalf("expected store filter in preview, got %q: %v, draft: %+v", code, err, d.spec)
	}
	original := treeCopyText
	t.Cleanup(func() { treeCopyText = original })
	var copied string
	treeCopyText = func(text string) error { copied = text; return nil }
	h.clickLabeled(h.shared("desktop.sasTasks.copy"))
	if !strings.Contains(copied, "select a.'store'n") || !strings.Contains(copied, "'O''Brien'") {
		t.Fatalf("wrong program copied: %q, preview=%q, button=%v", copied, d.preview.source, h.hitLabeled(h.shared("desktop.sasTasks.copy")))
	}
	h.clickLabeled(h.shared("desktop.sasTasks.addStep"))
	h.settleChain()
	steps := s.sasFlowView.steps
	if len(steps) != 1 || steps[0].Code != copied || s.client != nil || s.sasTaskView.task != nil {
		t.Fatal("adding a task should keep exactly the preview, close the dialog and run nothing")
	}
	s.sasFlowView.dirty = false
}

func TestScienceSASTaskRetargetRequiresConfirmation(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	seedSASTasks(&p.science)
	a.openSASTask(p, "WORK.SALES", "export")
	d := p.science.sasTaskView.task
	d.spec.File = "C:\\reports\\first.csv"
	a.invalidator.Invalidate()
	h.settleChain()
	h.clickLabeled(h.shared("desktop.sasTasks.confirm"))
	if !d.confirmed {
		t.Fatal("file confirmation did not take effect")
	}
	d.spec.File = "C:\\reports\\second.csv"
	a.invalidator.Invalidate()
	h.settleChain()
	if d.confirmed || d.destination != d.spec.File || p.science.client != nil {
		t.Fatal("confirmation must be for the exact file and must not perform the export")
	}
	h.clickLabeled(h.shared("ui.cancel"))
	if p.science.sasTaskView.task != nil || p.science.client != nil {
		t.Fatal("cancel did not discard the task")
	}
}
