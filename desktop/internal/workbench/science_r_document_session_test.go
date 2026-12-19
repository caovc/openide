package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/datasession"
)

func TestScienceRDocumentModes(t *testing.T) {
	for _, ext := range []string{".qmd", ".Rmd", ".ipynb"} {
		d := &document{path: "demo" + ext}
		if d.usesDedicatedR() != (ext != ".Rmd") {
			t.Fatalf("wrong default for %s", ext)
		}
		d.rSessionMode = rDocumentUseCurrent
		if d.usesDedicatedR() {
			t.Fatal("ignored current console choice")
		}
		d.rSessionMode = rDocumentUseDedicated
		if !d.usesDedicatedR() {
			t.Fatal("ignored dedicated session choice")
		}
	}
}

func TestScienceRDocumentInteractiveArk(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" || os.Getenv("OPENIDE_TEST_ARK_ADAPTER") == "" {
		t.Skip("set OPENIDE_TEST_R and OPENIDE_TEST_ARK_ADAPTER")
	}
	h, s := scienceConsoleHarness(t)
	a := h.app
	p, d := openSyncDocumentText(t, h, a.project.root, "input.qmd", "```{r}\nname <- readline('Name? ')\ncat('answer=',name,sep='')\n```\n")
	t.Cleanup(func() { a.closeScience(p) })
	d.view.SetSelection(8, 8)
	h.redraw()
	a.startScienceRChunks(p, d, "chunkSource")
	awaitStateWithin(t, h, 30*time.Second, "document input", func() bool {
		return !s.busy || s.live != nil && s.live.input != nil
	})
	if !s.busy || s.live == nil || s.live.input == nil || s.rActive != 1 {
		t.Fatalf("interactive chunk did not ask through its paired console: %.450s", s.console)
	}
	input := s.live.input
	a.closeDocument(p, d.id)
	awaitStateWithin(t, h, 10*time.Second, "close prompt for an active document", func() bool { return len(a.prompts.queue) != 0 })
	if len(a.prompts.queue[0].actions) != 2 || a.prompts.queue[0].actions[0] != h.shared("desktop.science.document.keep") {
		t.Fatal("a waiting kernel could be terminated by closing its editor")
	}
	back := 1
	a.answerPrompt(&back)
	// The worker is waiting for input. Pump the returned editor without
	// waiting for the evaluation to finish before supplying its answer.
	a.invalidator.Invalidate()
	if err := h.driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if s.live == nil || s.live.input != input || p.docs.find(d.id) != d {
		t.Fatal("returning to the document lost the pending question")
	}
	input.field.SetText("iris")
	a.sendRInput(p, input)
	if !input.sending || !a.switchScienceRSession(p, 0) {
		t.Fatal("could not answer and park the document")
	}
	awaitStateWithin(t, h, 20*time.Second, "parked document reply", func() bool { return !s.rSessions[1].away.busy })
	if d.rChunks.run != nil || !strings.Contains(d.rChunks.result, "answer=iris") || strings.Contains(s.console, "answer=iris") {
		t.Fatalf("interactive response did not stay with its document: %.350s", d.rChunks.result)
	}
}

func TestScienceRDocumentSessionArk(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" || os.Getenv("OPENIDE_TEST_ARK_ADAPTER") == "" {
		t.Skip("set OPENIDE_TEST_R and OPENIDE_TEST_ARK_ADAPTER")
	}
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	a.sendScience(p, datasession.Request{Op: "execute", Code: "x <- 100L"})
	h.settleChain()
	primary := s.client
	if primary == nil || primary.ArkDirectory() == "" {
		t.Fatal("missing primary Ark console")
	}
	const source = "```{r}\nx <- if (exists('x', inherits=FALSE)) x + 1L else as.integer(readLines('value.txt'))\ncat('value', x, sep='=')\n```\n"
	open := func(dir, value string) *document {
		t.Helper()
		folder := filepath.Join(p.root, dir)
		if err := os.MkdirAll(folder, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(folder, "value.txt"), []byte(value+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
		_, d := openSyncDocumentText(t, h, p.root, filepath.Join(dir, "same.qmd"), source)
		d.view.SetSelection(8, 8)
		h.redraw()
		return d
	}
	run := func(d *document, want string) *datasession.Client {
		t.Helper()
		a.startScienceRChunks(p, d, "chunkSource")
		h.settleChain()
		v := d.rChunks
		if v == nil || v.run != nil || !v.ownsActive(p, d) || !strings.Contains(v.result, "value="+want) || s.client == nil || s.client == primary {
			t.Fatalf("missing isolated result %q for %s: %.500s", want, d.path, s.console)
		}
		return s.client
	}
	left := open("one", "11")
	if s.client != primary || len(s.rSessions) != 0 {
		t.Fatal("opening an editor allocated a session")
	}
	leftClient := run(left, "11")
	right := open("two", "20")
	rightClient := run(right, "20")
	if leftClient == rightClient || !left.rChunks.current(p, left) || left.rChunks.ownsActive(p, left) || len(s.rSessions) != 3 {
		t.Fatal("document sessions or outputs were shared")
	}
	a.selectDocument(p, left.id)
	h.redraw()
	if run(left, "12") != leftClient {
		t.Fatal("running a document replaced its original client")
	}
	a.closeDocument(p, right.id)
	h.settleChain()
	if len(a.prompts.queue) != 1 || !strings.Contains(a.prompts.queue[0].text, "two/same.qmd") {
		t.Fatal("missing document close prompt")
	}
	keep := 1
	a.answerPrompt(&keep)
	h.settleChain()
	if p.docs.find(right.id) != nil || rightClient.ArkDirectory() == "" || s.client != leftClient {
		t.Fatal("keeping a parked session affected another document")
	}
	reopened := open("two", "20")
	if s.rDocumentRecord(reopened) != nil || a.reconnectRDocument(p, reopened, leftClient) || !a.reconnectRDocument(p, reopened, rightClient) {
		t.Fatal("reconnection failed to verify the retained client")
	}
	if run(reopened, "21") != rightClient {
		t.Fatal("retained state was not reused")
	}
	a.closeDocument(p, left.id)
	h.settleChain()
	stop := 0
	a.answerPrompt(&stop)
	h.settleChain()
	if p.docs.find(left.id) != nil || leftClient.ArtifactContext().Err() == nil || s.client != rightClient || primary.ArkDirectory() == "" {
		t.Fatal("closing a parked document stopped another console")
	}
}
