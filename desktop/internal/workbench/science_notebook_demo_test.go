package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/rnotebook"
)

// The example travels with the macOS preview. Check the same file a
// user opens, with no packages beyond the standard Ark prerequisites.
func TestScienceNotebookDemoArk(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" || os.Getenv("OPENIDE_TEST_ARK_ADAPTER") == "" {
		t.Skip("requires R and the packaged Ark plugin")
	}
	name := "openide-notebook-demo.ipynb"
	src, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "development", name))
	if err != nil {
		t.Fatal(err)
	}
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	a.settings.DisableAutoSave = true
	t.Cleanup(func() { a.closeScience(p) })
	_, d := openSyncDocumentText(t, h, p.root, name, string(src))
	h.settleChain()
	v := d.rNotebook
	if v == nil || !v.selected() || len(v.book.Cells) != 7 || v.run != nil || d.dirty() {
		t.Fatal("example did not open without running")
	}
	a.runNotebook(p, d, v, false, true)
	awaitStateWithin(t, h, 60*time.Second, "example to complete", func() bool { return !s.busy && v.run == nil })
	h.settleChain()
	if v.index != 5 || v.output.plotCount() != 1 || v.book.Cells[5].Count != 3 {
		t.Fatalf("expected three code cells and one plot: index=%d plots=%d console=%.900q", v.index, v.output.plotCount(), s.console)
	}
	a.notebookPick(p, d, v, 3)
	if !strings.Contains(v.output.result, "Automatic") || !strings.Contains(v.output.result, "Manual") {
		t.Fatalf("missing grouped summary: %.250q", v.output.result)
	}
	a.saveDocument(p, d.id)
	h.settleChain()
	saved, err := os.ReadFile(d.path)
	if err != nil {
		t.Fatal(err)
	}
	book, err := rnotebook.Parse(string(saved))
	if err != nil || len(book.Cells) != 7 || book.Cells[1].Count != 1 || book.Cells[3].Count != 2 || book.Cells[5].Count != 3 ||
		!strings.Contains(string(saved), `"image/png"`) || book.Cells[0].Source != v.book.Cells[0].Source {
		t.Fatalf("saved example lost code, Markdown or plot: %v", err)
	}
}
