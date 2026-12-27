package workbench

import (
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/rnotebook"
	"github.com/caovc/openide/integrations"
)

const notebookWidgetText = "desktop.science.notebookWidget."

const notebookWithTables = `{"nbformat":4,"nbformat_minor":5,
"metadata":{"kernelspec":{"language":"R","name":"ir","display_name":"R"}},
"cells":[
{"id":"flowers","cell_type":"code","execution_count":null,"source":["cat('Flowers only')\n","DT::datatable(head(iris, 3))"],"outputs":[],"metadata":{}},
{"id":"cars","cell_type":"code","execution_count":null,"source":["DT::datatable(head(mtcars, 4))"],"outputs":[],"metadata":{}}
]}`

func runNotebookTables(t *testing.T, h *harness) (*document, *scienceNotebook) {
	t.Helper()
	a, p := h.app, h.app.project
	s := &p.science
	a.settings.DisableAutoSave = true
	t.Cleanup(func() { a.closeScience(p) })
	_, d := openSyncDocumentText(t, h, p.root, "tables.ipynb", notebookWithTables)
	h.settleChain()
	d.rSessionMode = rDocumentUseCurrent
	v := d.rNotebook
	if v == nil || !v.selected() || d.dirty() {
		t.Fatal("expected a passive notebook")
	}
	a.runNotebook(p, d, v, false, true)
	awaitStateWithin(t, h, 60*time.Second, "two interactive notebook cells", func() bool { return !s.busy && v.run == nil })
	h.settleChain()
	if v.index != 1 || len(v.widgets) != 2 || len(s.widgetPaths) != 2 || s.widgetIndex != 1 || s.widgetPreview == nil || s.widgetPreview.path != v.widgets[1].path {
		t.Fatalf("cell %d: %d live links, %d Viewer entries, %.800s", v.index, len(v.widgets), len(s.widgetPaths), s.console)
	}
	a.notebookPick(p, d, v, 0)
	h.redraw()
	h.settleChain()
	if !strings.Contains(v.output.result, "Flowers only") || strings.Contains(v.output.result, h.shared(notebookWidgetText+"notice")) {
		t.Fatalf("live output duplicated or hid stdout: %q", v.output.result)
	}
	h.clickShared(notebookWidgetText + "show")
	h.settleChain()
	if s.widgetIndex != 0 || s.widgetPreview == nil || s.widgetPreview.path != v.widgets[0].path || len(s.widgetPaths) != 2 {
		t.Fatal("reopening first cell did not reuse its Viewer entry")
	}
	return d, v
}

func TestScienceNotebookWidgetArk(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" || os.Getenv("OPENIDE_TEST_ARK_ADAPTER") == "" {
		t.Skip("requires Ark, R and DT")
	}
	h, s := scienceConsoleHarness(t)
	opened := replaceOpenURL(t)
	d, v := runNotebookTables(t, h)
	a, p := h.app, h.app.project
	first, second := v.widgets[0], v.widgets[1]
	if len(*opened) != 0 || len(s.widgetBrowsers) != 0 {
		t.Fatal("execution launched an external URL")
	}
	h.clickShared(notebookWidgetText + "browser")
	h.settleChain()
	if len(*opened) != 1 {
		t.Fatalf("browser launches=%d, notices=%v", len(*opened), noticeTexts(a))
	}
	addr, err := url.Parse((*opened)[0])
	if err != nil || addr.Scheme != "http" || addr.Hostname() != "127.0.0.1" || addr.Port() == "" {
		t.Fatal("not a loopback widget address")
	}
	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}, Timeout: 5 * time.Second}
	resp, err := client.Get(addr.String())
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	resp.Body.Close()
	if err != nil || resp.StatusCode != 200 || !strings.Contains(string(data), "Sepal.Length") || strings.Contains(string(data), "Mazda RX4") {
		t.Fatalf("opened wrong interactive result: %v, status=%d", err, resp.StatusCode)
	}
	a.saveDocument(p, d.id)
	h.settleChain()
	saved, err := os.ReadFile(d.path)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{s.client.ArkDirectory(), first.path, second.path, addr.Host, "text/html", "<script", "application/vnd.jupyter.widget"} {
		if secret != "" && strings.Contains(string(saved), secret) {
			t.Fatal("saved output must exclude live resources")
		}
	}
	parsed, err := rnotebook.Parse(string(saved))
	if err != nil {
		t.Fatal(err)
	}
	for _, cell := range parsed.Cells {
		if len(cell.Outputs) == 0 || cell.Outputs[len(cell.Outputs)-1].Text != h.shared(notebookWidgetText+"notice") {
			t.Fatal("missing text/plain alternative")
		}
	}
	original := s.client
	if !a.addScienceRSession(p, "") {
		t.Fatal("cannot park the original session")
	}
	h.settleChain()
	session, entry, ok := first.lookup(p, d)
	if !ok || session < 0 || s.client == original || entry != 0 {
		t.Fatal("link did not follow its owning session")
	}
	a.revealCellWidget(p, d, first, true)
	if s.client == original || len(*opened) != 1 {
		t.Fatal("a delayed browser click switched sessions or launched a site")
	}
	h.redraw()
	label := i18n.SharedFormat(a.language(), notebookWidgetText+"switch", map[string]string{"session": s.rSessions[session].name})
	h.clickLabeled(label)
	h.settleChain()
	if s.client != original || s.widgetIndex != 0 || len(*opened) != 1 || len(s.widgetPaths) != 2 {
		t.Fatal("could not explicitly return to owning session")
	}
	a.editNotebook(p, d, v, notebookDown)
	h.settleChain()
	if v.index != 1 || v.widgets[1] != first || v.widgets[0] != second {
		t.Fatal("widget links lost their cells during reorder")
	}
	a.editNotebook(p, d, v, notebookClear)
	h.settleChain()
	if len(v.widgets) != 1 || v.widgets[0] != second || len(v.book.Cells[1].Outputs) != 0 {
		t.Fatal("clear changed the wrong output")
	}
	a.notebookPick(p, d, v, 0)
	a.setScienceWidget(p, "")
	if _, _, ok := second.lookup(p, d); ok || len(s.widgetBrowsers) != 0 {
		t.Fatal("cleared history retained live content")
	}
	a.revealCellWidget(p, d, second, true)
	if len(*opened) != 1 {
		t.Fatal("expired action opened a browser")
	}
	v.editor.SetText("message('new code')")
	if !a.flushNotebook(p, d, v) || len(v.widgets) != 0 || !v.stale[0] {
		t.Fatal("editing source retained an old link")
	}
}

func TestScienceNotebookWidgetGuards(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	a.settings.DisableAutoSave = true
	s := &p.science
	a.showScienceSessionProfile(p, &integrations.R)
	s.client = datasession.New(p.ctx, &integrations.R, p.root)
	t.Cleanup(func() { a.closeScience(p) })
	_, d := openSyncDocumentText(t, h, p.root, "safety.ipynb", notebookWithTables)
	h.settleChain()
	v := d.rNotebook
	if v == nil || !v.selected() {
		t.Fatal("missing notebook")
	}
	v.showCell(a.language(), 0, false)
	artifact := scienceWidgetFixture(t, t.TempDir(), "widget-first")
	activated := replaceOpenURL(t)
	arm := func() {
		v.run = &notebookExecution{document: d, book: v.book, index: 0, revision: v.revision, client: s.client,
			path: d.path, trust: p.trust.revision, generation: s.rGeneration, token: notebookSequence.Add(1), count: 5}
	}
	earlier := scienceWidgetFixture(t, t.TempDir(), "widget-before")
	receive := func(reply datasession.Response) {
		reply.PreviousWidgets = []string{earlier}
		a.deliverScienceResult(p, s.client, datasession.Request{Op: "execute", ChunkDocument: d.id, NotebookToken: v.run.token}, reply, nil, nil)
		h.settleChain()
	}
	arm()
	p.trust.revision++
	receive(datasession.Response{OK: true, Widget: artifact})
	if len(v.widgets) != 0 || len(s.widgetPaths) != 0 || d.dirty() {
		t.Fatal("accepted a widget from a previous trust decision")
	}
	arm()
	receive(datasession.Response{Error: "failed", Widget: artifact})
	if len(v.widgets) != 0 || len(s.widgetPaths) != 0 || !strings.Contains(v.output.result, "failed") {
		t.Fatal("published a widget from a failed cell")
	}
	arm()
	receive(datasession.Response{OK: true, Widget: artifact})
	w := v.widgets[0]
	if len(s.widgetPaths) != 2 || s.widgetPaths[0] != earlier || s.widgetPaths[1] != artifact || w.path != artifact {
		t.Fatal("only the last widget should own the cell link")
	}
	session, _, ok := w.lookup(p, d)
	if !ok || session >= 0 {
		t.Fatal("live widget detached from the foreground session")
	}
	v.editor.SetText("new draft")
	if v.widgetReady(p, d, 0, w) {
		t.Fatal("a changed editor draft accepted a live link")
	}
	if len(*activated) != 0 || len(s.widgetBrowsers) != 0 {
		t.Fatal("stale draft started browser")
	}
	v.editor.SetText(v.book.Cells[0].Source)
	old := s.client
	s.client = datasession.New(p.ctx, &integrations.R, p.root)
	if _, _, ok := w.lookup(p, d); ok {
		t.Fatal("identical widget path reused by another session")
	}
	s.client.Close()
	s.client = old
	for range scienceWidgetLimit {
		s.addWidget(artifact + "-other")
	}
	if _, _, ok := w.lookup(p, d); ok {
		t.Fatal("evicted widget still usable")
	}
	v.openSource()
	if len(v.widgets) != 0 {
		t.Fatal("raw JSON retained session links")
	}
	v.source, v.revision = false, -1
	a.readNotebook(p, d, v)
	h.settleChain()
	if len(v.widgets) != 0 || !strings.Contains(v.output.result, h.shared(notebookWidgetText+"notice")) || len(*activated) != 0 {
		t.Fatalf("raw JSON restored active content or lost fallback: %.200q", v.output.result)
	}
}

func TestScienceNotebookWidgetBackground(t *testing.T) {
	var viewer scienceViewers
	viewer.widgetPaths = []string{"chosen", "recent"}
	viewer.recordWidget("another", false)
	if viewer.widgetIndex != 0 || viewer.widgetPreview != nil {
		t.Fatal("parked session changed page or created a preview")
	}
	viewer.selectWidget(1)
	first := viewer.widgetPreview
	viewer.recordWidget("from notebook", false)
	if viewer.widgetIndex != 1 || viewer.widgetPreview != first {
		t.Fatal("background cell replaced current page")
	}
	for len(viewer.widgetPaths) < scienceWidgetLimit {
		viewer.recordWidget("more", false)
	}
	viewer.recordWidget("next", false)
	if viewer.widgetIndex != 0 || viewer.widgetPreview != first {
		t.Fatal("a previous page dropped the selected preview")
	}
	viewer.recordWidget("last", false)
	if viewer.widgetIndex != 0 || viewer.widgetPreview == first || viewer.widgetPreview == nil || viewer.widgetPreview.path != "another" {
		t.Fatal("eviction selected a background result")
	}
}
