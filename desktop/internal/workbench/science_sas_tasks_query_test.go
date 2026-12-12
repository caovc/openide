package workbench

import (
	"slices"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations/sascode"
	"github.com/vivaui/viva/gfx"
)

func seedSASQueryPartner(s *scienceState, d *sasTaskDraft) {
	d.spec.Join.Kind, d.partner = "left", "WORK.STORES"
	s.schemaName = d.partner
	s.schema = []datasession.Column{{Name: "store", Type: "character"}, {Name: "units", Type: "numeric"}, {Name: "city", Type: "character"}}
	d.acceptSchema(s)
}

func TestScienceSASTaskQueryRoles(t *testing.T) {
	s := &scienceState{}
	seedSASTasks(s)
	d := &sasTaskDraft{spec: sascode.Task{Mode: "query", Source: sascode.Table{Name: s.schemaName}}}
	d.acceptSchema(s)
	seedSASQueryPartner(s, d)
	spec := &d.spec
	spec.Columns = []int{1, 5, 2, 4}
	spec.Aliases = []string{"location", "quantity", "revenue", "site"}
	spec.Group, spec.GroupAlias = 6, "region"
	spec.Join.Additional = []sascode.JoinKey{{Left: 3, Right: 2}}
	d.removeJoinKey(0)
	if spec.Join.Left != 3 || spec.Join.Right != 2 || len(spec.Join.Additional) != 0 {
		t.Fatal("removing the first key lost the second pair")
	}
	d.moveColumnUp(2)
	d.removeColumn(0)
	if !slices.Equal(spec.Columns, []int{2, 5, 4}) || !slices.Equal(spec.Aliases, []string{"revenue", "quantity", "site"}) {
		t.Fatal("column edits detached aliases from the selected variables")
	}
	spec.Join.Kind = ""
	d.discardPartner()
	if !slices.Equal(spec.Columns, []int{2}) || !slices.Equal(spec.Aliases, []string{"revenue"}) || spec.GroupAlias != "" || spec.Group != 0 || spec.Join.Left != 0 {
		t.Fatal("removing a join left a partner role or lost an original alias")
	}
	if code, err := spec.Build(); err != nil || !strings.Contains(code, "a.'amount'n as 'revenue'n") || strings.Contains(code, "b.") {
		t.Fatalf("unexpected output after removing join: %s %v", code, err)
	}
}

func scrollSASQueryToLimits(h *harness) {
	h.t.Helper()
	at := center(h.labelBounds(h.shared("desktop.sasQueryAdvanced.joinKeys")))
	if err := h.driver.Scroll(gfx.ScrollEvent{X: at.X, Y: at.Y, DeltaY: 2000, Precise: true}); err != nil {
		h.t.Fatal(err)
	}
	h.settleChain()
}

func TestScienceSASTaskAdvancedQuery(t *testing.T) {
	h, d := sasValidationDialog(t, true)
	p := h.app.project
	s := &p.science
	seedSASQueryPartner(s, d)
	h.redraw()
	h.clickLabeled(h.shared("desktop.sasQueryAdvanced.addKey"))
	h.settleChain()
	if !slices.Equal(d.spec.Join.Additional, []sascode.JoinKey{{Left: 3, Right: 2}}) || !strings.Contains(d.preview.source, "and a.'units'n = b.'units'n") {
		t.Fatalf("second key should prefer an unused compatible name: %s", d.preview.source)
	}
	h.clickLabeled(h.shared("desktop.sasTasks.addColumn"))
	h.clickLabeled(h.shared("desktop.sasQueryAdvanced.alias"))
	h.typeText("store_id")
	h.settleChain()
	if !strings.Contains(d.preview.source, "a.'store'n as 'store_id'n") {
		t.Fatalf("alias missing from preview: %s", d.preview.source)
	}
	scrollSASQueryToLimits(h)
	h.clickLabeled(h.shared("desktop.sasQueryAdvanced.inputRows"))
	h.typeText("500")
	h.clickLabeled(h.shared("desktop.sasQueryAdvanced.outputRows"))
	h.typeText("20")
	h.settleChain()
	preview := d.preview.source
	if !strings.HasPrefix(preview, "proc sql inobs=500 outobs=20;") {
		t.Fatalf("limits not reflected in preview: %s", preview)
	}
	req, ok := d.beginValidation(preview)
	expected := strings.Replace(preview, "create table WORK.'REPORT'n as\n  select ", "validate select ", 1)
	if !ok || req.Code != expected || strings.Contains(req.Code, "create table") || !req.Silent {
		t.Fatalf("wrong query validated: %s", req.Code)
	}
	s.sasTaskView.receiveValidation(req, datasession.Response{OK: true, Log: "NOTE: SQL statement was valid."}, nil)
	h.redraw()
	if _, ok := d.submission(preview); ok {
		t.Fatal("validation permitted a write")
	}
	h.clickLabeled(h.shared("desktop.sasTasks.confirm"))
	if req, ok := d.submission(preview); !ok || req.Code != preview || !req.Complete || req.Silent || req.Op != "execute" {
		t.Fatalf("execution differs from the confirmed preview: %+v", req)
	}
	d.spec.OutputRows = "30"
	if _, ok := d.submission(preview); ok {
		t.Fatal("accepted a stale preview before repaint")
	}
	h.redraw()
	if d.confirmed || d.validation != nil || !strings.Contains(d.preview.source, "outobs=30;") {
		t.Fatal("changed query retained a write confirmation or validation log")
	}
	h.clickLabeled(h.shared("desktop.sasTasks.confirm"))
	preview = d.preview.source
	h.clickLabeled(h.shared("desktop.sasTasks.addStep"))
	h.settleChain()
	if s.sasTaskView.task != nil || len(s.sasFlowView.steps) != 1 || s.sasFlowView.steps[0].Code != preview || s.client != nil {
		t.Fatal("flow failed to preserve exactly the confirmed query")
	}
	s.sasFlowView.dirty = false
}

func TestScienceSASTaskQueryRejection(t *testing.T) {
	h, d := sasValidationDialog(t, false)
	a, p := h.app, h.app.project
	h.clickLabeled(h.shared("desktop.sasTasks.confirm"))
	h.settleChain()
	if _, ok := d.submission(d.preview.source); !ok {
		t.Fatal("expected a reviewed query before running")
	}
	// Both the underlying workbench and the dialog have a Run control.
	h.popupClick(h.shared("workbench.run"))
	h.settleChain()
	if !p.trust.asking || p.science.client != nil || !d.open {
		t.Fatalf("blocked run left asking=%v, client=%v, open=%v", p.trust.asking, p.science.client != nil, d.open)
	}
	a.answerPrompt(nil)
	preview := d.preview.source
	d.spec.InputRows = "1;quit;"
	h.redraw()
	if d.confirmed || d.preview.source != "" || !h.showsWrapped(h.shared("desktop.sasQueryAdvanced.invalidLimit")) {
		t.Fatal("invalid input must clear the preview and show the row limit error")
	}
	if req, ok := d.beginValidation(preview); ok || req.Code != "" {
		t.Fatal("injected option reached validation")
	}
	a.submitSASTask(p, d, "Query", preview, false)
	if p.trust.asking || p.science.client != nil || p.science.sasTaskView.task != d {
		t.Fatal("stale submission reached the session")
	}
}
