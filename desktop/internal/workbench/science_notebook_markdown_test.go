package workbench

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func markdownNotebook(t *testing.T, source string) string {
	t.Helper()
	quoted, err := json.Marshal(source)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Replace(notebookExample, `"# Iris experiment"`, string(quoted), 1)
}

func awaitMarkdownPage(t *testing.T, h *harness, v *scienceNotebook, want string) *markdownFragment {
	t.Helper()
	awaitStateWithin(t, h, 8*time.Second, "notebook Markdown preview", func() bool {
		return v.markdown.page != nil && v.markdown.page.content != nil && v.markdown.page.content.laid
	})
	content := v.markdown.page.content
	if !strings.Contains(content.view.PlainText(), want) || content.openLink != nil || content.style.Image != nil {
		t.Fatalf("passive preview = %.200q", content.view.PlainText())
	}
	return content
}

func TestScienceNotebookMarkdownPassive(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	a.settings.DisableAutoSave = true
	a.applyProjectTrust(p, false)
	source := "# 中文报告\n\n**Iris**\n\n[reference](https://example.invalid)\n\n![image](file:///unreadable-local)\n\n<script>alert(1)</script>\n\n```{r}\nstop('must not run')\n```"
	_, d := openSyncDocumentText(t, h, p.root, "passive.ipynb", markdownNotebook(t, source))
	h.settleChain()
	v := d.rNotebook
	if v == nil || !v.selected() || v.markdown.page != nil {
		t.Fatal("initial cell parsed a preview without a request")
	}
	h.clickLabeled(h.shared("desktop.science.notebook.preview"))
	content := awaitMarkdownPage(t, h, v, "中文报告")
	if d.dirty() || v.editor.Text() != source || p.trust.asking || p.science.client != nil || v.run != nil || !strings.Contains(content.view.PlainText(), "must not run") {
		t.Fatal("viewing Markdown changed the notebook, requested trust or started a kernel")
	}
	for _, draft := range []string{"First", "Second", "Final 🦆"} {
		notebookDraft(t, h, d, "## "+draft)
	}
	awaitMarkdownPage(t, h, v, "Final 🦆")
	if v.book.Cells[0].Source != "## Final 🦆" || p.trust.asking || p.science.client != nil || v.run != nil {
		t.Fatal("wrong cell draft")
	}
	if err := h.driver.Key(gfx.KeyEnter, ui.Primary); err != nil {
		t.Fatal(err)
	}
	h.settleChain()
	if v.markdown.page != nil || v.markdown.enabled || v.index != 0 || v.editor.Text() != "## Final 🦆" {
		t.Fatal("preview shortcut lost selection or changed the cell")
	}
	if err := h.driver.Key(gfx.KeyEnter, ui.Primary); err != nil {
		t.Fatal(err)
	}
	awaitMarkdownPage(t, h, v, "Final 🦆")
	notebookDraft(t, h, d, "## Must disappear")
	a.notebookPick(p, d, v, 1)
	h.settleChain()
	if v.markdown.page != nil || v.index != 1 || p.trust.asking || p.science.client != nil {
		t.Fatal("preview followed a different cell")
	}
}

func TestScienceNotebookMarkdownLimits(t *testing.T) {
	if !notebookMarkdownFits(strings.Repeat("x", 64<<10)) || notebookMarkdownFits(strings.Repeat("x", 64<<10+1)) ||
		!notebookMarkdownFits(strings.Repeat("\n", 2047)) || notebookMarkdownFits(strings.Repeat("\n", 2048)) ||
		notebookMarkdownFits("\xff") {
		t.Fatal("preview bounds changed")
	}
}
