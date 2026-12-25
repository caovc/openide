package workbench

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
)

func TestScienceGridMissingExport(t *testing.T) {
	empty, literal, text := "", "<NA>", "x<NA>中"
	page := &datasession.Table{
		Name: "labels", QueryVersion: 1, Total: 2, TotalColumns: 2,
		Columns: []datasession.Column{{Name: "name"}, {Name: "note"}},
		Rows:    [][]*string{{&empty, nil}, {nil, &text}}, RowNames: []string{"r1", "r2"},
	}
	g := previewGrid(page)
	g.export.preview.scope = gridExportScopeLoaded
	defaults := g.exportPreviewPlan(true)
	if defaults.preview != "name,note\n,\n,x<NA>中\n" || defaults.markMissing {
		t.Fatalf("export defaults changed: %q", defaults.preview)
	}
	g.export.markMissing = true
	plan := g.exportPreviewPlan(true)
	if plan.block != gridExportReady || plan.preview != "name,note\n\"\",<NA>\n<NA>,x<NA>中\n" ||
		!strings.Contains(plan.encodingHint(i18n.Chinese, false), "<NA>") {
		t.Fatalf("missing preview or format guidance: %q", plan.preview)
	}
	copied, err := plan.local.tsv()
	if err != nil || copied != "\"\"\t\n\tx<NA>中" {
		t.Fatalf("file-only marker leaked to clipboard: %q, %v", copied, err)
	}
	// Only exported cells can conflict. A selected subset is independent
	// of literal values elsewhere in the accepted page.
	page.Rows[1][1] = &literal
	g.export.markMissing = false
	if plan.local == nil || !plan.local.markMissing {
		t.Fatal("frozen selection lost marker")
	}
	onlyFirst := *plan.local
	onlyFirst.rows = []int{0}
	if got, err := onlyFirst.encode(t.Context(), '\t', false, true); err != nil || got != "\"\"\t<NA>\n" {
		t.Fatalf("unselected value blocked export: %q %v", got, err)
	}
	if g.exportPreviewPlan(true).block != gridExportReady {
		t.Fatal("literal was blocked while marker disabled")
	}
	g.export.markMissing = true
	if g.exportPreviewPlan(true).block != gridExportMarkerConflict {
		t.Fatal("literal in sample did not block save")
	}
	page.Rows[1][1] = &text
	page.RowNames[1] = literal
	if g.exportPreviewPlan(true).block != gridExportReady {
		t.Fatal("excluded row name blocked save")
	}
	g.export.includeRowNames = true
	if g.exportPreviewPlan(true).block != gridExportMarkerConflict {
		t.Fatal("literal row name was not detected")
	}
}

func TestScienceGridMissingExportLateCollision(t *testing.T) {
	req := datasession.Request{Op: "table", StableOnly: true, Name: "demo", Limit: 50, ColumnLimit: 50}
	source := gridExportFixture(req, 80)
	path := filepath.Join(t.TempDir(), "table.tsv")
	const original = "previous\n"
	if err := os.WriteFile(path, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	marker := "<NA>"
	opts := gridFileOptions{headers: true, safe: true, markMissing: true}
	conflict := true
	fetch := func(q datasession.Request) (*datasession.Table, error) {
		p := gridExportFixture(q, 80)
		if conflict && q.Offset > 0 && q.ColumnOffset > 0 {
			p.Rows[len(p.Rows)-1][len(p.Columns)-1] = &marker
		}
		return p, nil
	}
	done := 0
	save := func() error {
		return exportScienceResultWithOptions(t.Context(), path, source, req, '\t', opts, fetch, func(n, total int) { done = n })
	}
	if err := save(); !errors.Is(err, errGridMarkerCollision) || done == 0 || done >= 80 {
		t.Fatalf("unreported late conflict after %d completed rows: %v", done, err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != original {
		t.Fatalf("collision changed previous file: %v", err)
	}
	conflict = false
	if err := save(); err != nil {
		t.Fatal(err)
	}
	rows := readGridExport(t, path, '\t')
	if len(rows) != 81 || rows[1][3] != marker || rows[80][3] != marker || rows[80][64] != "80-v65" {
		t.Fatal("incorrect missing markers or field order across batches")
	}

	// A local preview samples five rows. A sixth-row collision must also
	// fail at write time, even for a path which does not yet exist.
	p := gridExportFixture(req, 6)
	p.Rows[5][0] = &marker
	g := previewGrid(p)
	g.export.markMissing = true
	g.export.preview.scope = gridExportScopeLoaded
	plan := g.exportPreviewPlan(true)
	if plan.block != gridExportReady || plan.local == nil {
		t.Fatal("preview should only sample the first rows")
	}
	out := filepath.Join(t.TempDir(), "late.csv")
	if err := plan.local.save(t.Context(), out, ',', true, true); !errors.Is(err, errGridMarkerCollision) {
		t.Fatalf("local save: %v", err)
	}
	if _, err := os.Stat(out); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("collision left a partial file")
	}
}
