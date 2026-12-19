package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/rnotebook"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

const notebookExample = `{"nbformat":4,"nbformat_minor":5,
"metadata":{"kernelspec":{"language":"R","name":"ir","display_name":"R"},"custom":{"large":9007199254740993}},
"cells":[
{"id":"description","cell_type":"markdown","source":["# Iris experiment"],"metadata":{}},
{"id":"data","cell_type":"code","execution_count":null,"source":["x <- 41L\n","cat('first=', x, sep='')"],"outputs":[],"metadata":{}},
{"id":"raw","cell_type":"raw","source":"stop('never run')","metadata":{}},
{"id":"result","cell_type":"code","execution_count":null,"source":["cat('answer=', x+1L, sep='')\n","plot(1:4)"],"outputs":[],"metadata":{"trusted":false}}
]}`

func TestScienceNotebookCreateAndSave(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	a.settings.DisableAutoSave = true
	_, d := openSyncDocumentText(t, h, p.root, "新实验.ipynb", "")
	h.settleChain()
	h.clickLabeled(h.shared("desktop.science.notebook.create"))
	h.settleChain()
	v := d.rNotebook
	if v == nil || !v.selected() || v.book.Cells[0].Kind != "code" || !d.dirty() {
		t.Fatal("new notebook did not create the first code cell")
	}
	v.editor.SetText("数据")
	if !a.scienceRShortcut(gfx.KeyEvent{Target: v.fieldID, Modifiers: gfx.ModifierAlt, Text: "-"}) || !strings.Contains(v.book.Cells[0].Source, "<-") {
		t.Fatal("the R assignment key did not update the notebook")
	}
	v.editor.SetText("数据 <- 42L\nprint(数据)")
	if !a.scienceRShortcut(gfx.KeyEvent{Target: v.fieldID, Modifiers: ui.Primary | ui.Shift, Text: "m"}) || !strings.Contains(v.book.Cells[0].Source, a.sciencePipeOperator()) {
		t.Fatal("the notebook did not use the selected pipe")
	}
	v.editor.SetText("数据 <- 42L\nprint(数据)")
	a.editNotebook(p, d, v, notebookMarkdown)
	h.settleChain()
	if v.index != 1 || v.book.Cells[1].Kind != "markdown" {
		t.Fatal("failed to insert Markdown")
	}
	v.editor.SetText("## 结果")
	if a.scienceRShortcut(gfx.KeyEvent{Target: v.fieldID, Modifiers: gfx.ModifierAlt, Text: "-"}) {
		t.Fatal("R assignment should not run in Markdown")
	}
	a.saveDocument(p, d.id)
	h.settleChain()
	saved, err := os.ReadFile(d.path)
	if err != nil {
		t.Fatal(err)
	}
	book, err := rnotebook.Parse(string(saved))
	if err != nil || len(book.Cells) != 2 || book.Cells[1].Source != "## 结果" || book.Cells[0].Source != "数据 <- 42L\nprint(数据)" || d.dirty() {
		t.Fatalf("saving lost editor input: %v, %.480s", err, saved)
	}
	if p.science.client != nil {
		t.Fatal("editing started a kernel")
	}
	a.editNotebook(p, d, v, notebookUp)
	h.settleChain()
	if v.index != 0 || v.editor.Text() != "## 结果" {
		t.Fatal("moving a cell lost the selection")
	}
	a.editNotebook(p, d, v, notebookRemove)
	h.settleChain()
	if len(v.book.Cells) != 1 || v.book.Cells[0].ID != book.Cells[0].ID {
		t.Fatal("wrong cell removed")
	}
	a.editNotebook(p, d, v, notebookRemove)
	h.settleChain()
	if v.selected() || v.index != -1 {
		t.Fatal("empty notebook retained an editor")
	}
	a.editNotebook(p, d, v, notebookCode)
	h.settleChain()
	if !v.selected() || v.index != 0 {
		t.Fatal("could not insert into an empty notebook")
	}
}

func TestScienceNotebookTrustAndFallback(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	a.settings.DisableAutoSave = true
	a.applyProjectTrust(p, false)
	python := strings.Replace(notebookExample, `"language":"R"`, `"language":"python"`, 1)
	_, foreign := openSyncDocumentText(t, h, p.root, "python.ipynb", python)
	h.settleChain()
	if v := foreign.rNotebook; v == nil || v.err != rnotebook.ErrKernel || v.selected() || foreign.dirty() || p.trust.asking {
		t.Fatal("opened a foreign kernel in the R editor")
	}
	_, d := openSyncDocumentText(t, h, p.root, "example.ipynb", notebookExample)
	h.settleChain()
	v := d.rNotebook
	if v == nil || !v.selected() || v.index != 0 || p.trust.asking {
		t.Fatal("passive notebook open failed")
	}
	a.runNotebook(p, d, v, true, false)
	h.settleChain()
	if v.index != 1 || p.trust.asking {
		t.Fatal("Markdown should advance without running")
	}
	a.runNotebook(p, d, v, false, false)
	if !p.trust.asking || v.run != nil || p.science.client != nil {
		t.Fatal("R execution bypassed trust")
	}
	cancel := 0
	a.answerPrompt(&cancel)
	h.settleChain()
	if p.trust.allowed() || p.science.client != nil || d.dirty() {
		t.Fatal("declined notebook changed state")
	}
	v.openSource()
	h.redraw()
	if !v.source || v.selected() || d.view.TextSnapshot().String() != notebookExample {
		t.Fatal("JSON fallback rewrote source")
	}
	h.clickLabeled(h.shared("desktop.science.notebook.open"))
	h.settleChain()
	if v.source || !v.selected() || d.dirty() {
		t.Fatal("unable to return from JSON")
	}
}

func TestScienceNotebookArk(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" || os.Getenv("OPENIDE_TEST_ARK_ADAPTER") == "" {
		t.Skip("set OPENIDE_TEST_R and OPENIDE_TEST_ARK_ADAPTER")
	}
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	a.settings.DisableAutoSave = true
	t.Cleanup(func() { a.closeScience(p) })
	a.sendScience(p, datasession.Request{Op: "execute", Code: "x <- 100L"})
	h.settleChain()
	main := s.client
	if main == nil || main.ArkDirectory() == "" {
		t.Fatal("primary console did not start")
	}
	folder := filepath.Join(p.root, "data")
	if err := os.MkdirAll(folder, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "input.txt"), []byte("41\n"), 0600); err != nil {
		t.Fatal(err)
	}
	sample := strings.Replace(notebookExample, "x <- 41L", "x <- as.integer(readLines('input.txt'))", 1)
	_, d := openSyncDocumentText(t, h, p.root, filepath.Join("data", "research.ipynb"), sample)
	h.settleChain()
	v := d.rNotebook
	if v == nil || !v.selected() || s.client != main || d.dirty() {
		t.Fatal("opening the notebook affected the project console")
	}
	a.runNotebook(p, d, v, false, true)
	awaitStateWithin(t, h, 45*time.Second, "R notebook cells", func() bool { return v.run == nil && !s.busy })
	h.settleChain()
	if v.index != 3 || s.client == main || s.client == nil || s.client.ArkDirectory() == "" || !d.dirty() {
		t.Fatalf("did not execute only R cells in the dedicated console: index %d, %.800s", v.index, s.console)
	}
	if v.book.Cells[1].Count != 1 || v.book.Cells[3].Count != 2 || !strings.Contains(v.output.result, "answer=42") || v.output.plotCount() != 1 {
		t.Fatalf("unexpected results: counts %d/%d, plots %d, %.450s / %.500s", v.book.Cells[1].Count, v.book.Cells[3].Count, v.output.plotCount(), v.output.result, s.console)
	}
	a.saveDocument(p, d.id)
	h.settleChain()
	data, err := os.ReadFile(d.path)
	if err != nil {
		t.Fatal(err)
	}
	book, err := rnotebook.Parse(string(data))
	if err != nil || len(book.Cells) != 4 || book.Cells[1].Count != 1 || book.Cells[3].Count != 2 || !strings.Contains(string(data), `"large":9007199254740993`) || !strings.Contains(string(data), `"image/png"`) {
		t.Fatalf("saved notebook or metadata changed: %v", err)
	}
	client := s.client
	s.panels.objects.environment = "package:datasets"
	a.runNotebook(p, d, v, false, true)
	awaitStateWithin(t, h, 35*time.Second, "notebook with active package environment", func() bool { return v.run == nil && !s.busy })
	h.settleChain()
	if s.client != client || v.book.Cells[1].Count != 3 || v.book.Cells[3].Count != 4 || v.run != nil {
		t.Fatalf("catalog refresh interrupted Run All: %.500s", s.console)
	}
	v.showCell(a.language(), 1, true)
	v.editor.SetText("stop('expected notebook error')")
	a.runNotebook(p, d, v, false, true)
	awaitStateWithin(t, h, 30*time.Second, "notebook error", func() bool { return v.run == nil && !s.busy })
	h.settleChain()
	if v.index != 1 || !strings.Contains(v.output.result, "expected notebook error") || v.book.Cells[3].Count != 4 {
		t.Fatalf("continued past error %d: %.350s", v.index, v.output.result)
	}
	if !a.switchScienceRSession(p, 0) {
		t.Fatal("could not return to project")
	}
	a.sendScience(p, datasession.Request{Op: "execute", Code: "cat('main=',x,sep='')"})
	h.settleChain()
	if s.client != main || !strings.Contains(s.console, "main=100") {
		t.Fatal("the project kernel was replaced or modified")
	}
}

func TestScienceNotebookProjectTree(t *testing.T) {
	root := t.TempDir()
	writeTreeFiles(t, root, "analysis/existing.txt")
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	p := h.openTree(t, root)
	folder := p.tree.find("analysis")
	if folder == nil || !folder.dir {
		t.Fatal("missing folder")
	}
	treePromptFor(h, p, treePromptNewRNotebook, folder, "结果")
	h.app.submitTreePrompt(p)
	file := filepath.Join(root, "analysis", "结果.ipynb")
	h.await("a ready R notebook", func() bool {
		d := p.docs.byPath(file)
		return d != nil && d.rNotebook != nil && d.rNotebook.selected()
	})
	d := p.docs.byPath(file)
	if d.dirty() || p.science.client != nil || d.rNotebook.book.Cells[0].Kind != "code" {
		t.Fatal("creating a new notebook dirtied it or started R")
	}
	src, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rnotebook.Parse(string(src)); err != nil {
		t.Fatal(err)
	}
	treePromptFor(h, p, treePromptNewRNotebook, folder, "结果.ipynb")
	h.app.submitTreePrompt(p)
	h.await("a duplicate name warning", func() bool { return p.tree.prompt.err != "" })
	after, err := os.ReadFile(file)
	if err != nil || string(after) != string(src) || p.tree.prompt.err != h.shared("desktop.files.nameExists") {
		t.Fatalf("duplicate changed the first notebook: %v %q", err, p.tree.prompt.err)
	}
	if _, err := os.Stat(file + ".ipynb"); !os.IsNotExist(err) {
		t.Fatal("the notebook suffix was repeated")
	}
}

func TestScienceNotebookStaleOutputsFollowJSON(t *testing.T) {
	cell := rnotebook.Cell{Kind: "code", ID: "start", Source: "1", Count: 1, Outputs: []rnotebook.Output{{Text: "1"}}}
	next := rnotebook.Cell{Kind: "code", ID: "next", Source: "2", Count: 2, Outputs: []rnotebook.Output{{Text: "2"}}}
	before := &rnotebook.Book{Cells: []rnotebook.Cell{cell, next}}
	after := &rnotebook.Book{Cells: []rnotebook.Cell{next, cell}}
	flags := notebookStaleOutputs(before, after, map[int]bool{0: true})
	if len(flags) != 1 || !flags[1] {
		t.Fatal("JSON reordering marked a different cell stale")
	}
	after.Cells[0].Source = "4"
	after.Cells[1].Outputs = []rnotebook.Output{{Text: "updated"}}
	flags = notebookStaleOutputs(before, after, map[int]bool{0: true})
	if len(flags) != 1 || !flags[0] {
		t.Fatal("only the edited source with unchanged output should be stale")
	}
}
