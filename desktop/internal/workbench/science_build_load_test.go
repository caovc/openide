package workbench

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/vivaui/viva/gfx"
)

func buildSessionFixture(t *testing.T) (*harness, string) {
	t.Helper()
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	root := t.TempDir()
	for file, text := range map[string]string{
		"DESCRIPTION":                 "Package: tinycheck\nVersion: 0.1.0\nTitle: Local Session Test\nAuthor: Test User\nMaintainer: Test User <test@example.org>\nDescription: A local package.\nLicense: GPL-3\n",
		"NAMESPACE":                   "export(increment)\n",
		"R/increment.R":               "increment <- function(x) {\n  x + 1L\n}\n",
		"tests/testthat/test-score.R": "# one\n# two\n# three\n# four\n  stop('test')\n",
		"00check.log":                 "Failure (test-score.R:5:3)\nwriteLines('ran','log-ran')\n",
		".Rprofile":                   "writeLines('ran', 'profile-ran')\n",
	} {
		path := filepath.Join(root, file)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	h.open(root)
	showScienceBuild(t, h)
	p := h.app.project
	t.Cleanup(func() { h.app.closeScience(p) })
	return h, root
}

func TestScienceBuildSessionGate(t *testing.T) {
	h, root := buildSessionFixture(t)
	a, p := h.app, h.app.project
	r := p.build.rPackage
	p.trust.codeAllowed.Store(false)
	for _, id := range []string{"desktop.science.build.load", "desktop.science.build.readLog"} {
		h.clickLabeled(h.shared(id))
		if !p.trust.asking || len(a.prompts.queue) != 1 || p.science.client != nil || r.choosing {
			t.Fatalf("%s bypassed trust", id)
		}
		h.key(gfx.KeyEscape)
		h.settleChain()
	}
	p.trust.codeAllowed.Store(true)
	if err := h.driver.QueueOpenFiles([]string{filepath.Join(t.TempDir(), "outside.log")}, nil); err != nil {
		t.Fatal(err)
	}
	h.clickLabeled(h.shared("desktop.science.build.readLog"))
	h.settleChain()
	if p.science.client != nil || p.build.operation != nil || r.choosing {
		t.Fatal("an invalid log started a session")
	}
	if err := os.WriteFile(filepath.Join(root, "DESCRIPTION"), []byte("Package: changed\nVersion: 1.0\n"), 0600); err != nil {
		t.Fatal(err)
	}
	h.clickLabeled(h.shared("desktop.science.build.load"))
	h.settleChain()
	if p.science.client != nil || p.build.operation != nil || p.build.rPackage == r {
		t.Fatal("loaded against a stale DESCRIPTION")
	}
}

func TestScienceBuildSessionBoundedLog(t *testing.T) {
	b := newOutputBuffer(10000, 2<<20)
	lines := []styledLine{{text: "old.R:5"}}
	for range 512 {
		lines = append(lines, styledLine{text: strings.Repeat("x", 600)})
	}
	lines = append(lines, styledLine{text: strings.Repeat("y", 4097)}, styledLine{text: "R/new.R:6"})
	b.apply(outputChunk{lines: lines})
	text, partial := scienceBuildLogTail(&b)
	if !partial || len(text) > scienceBuildLogLimit || strings.Contains(text, "old.R") || strings.Contains(text, "y") || !strings.HasSuffix(text, "R/new.R:6") || b.count() != len(lines) {
		t.Fatalf("incorrect log tail: %d bytes, partial=%t", len(text), partial)
	}
	for _, path := range []string{"../outside.R", "x/../outside.R", "C:/outside.R", "/root.R", "project.txt", "R/a.R\nR/b.R"} {
		if scienceBuildLocationValid(datasession.CommandLocation{Path: path, Line: 1}) {
			t.Fatalf("accepted %q", path)
		}
	}
}

func TestScienceBuildSessionSourceLifecycle(t *testing.T) {
	h, root := buildSessionFixture(t)
	a, p := h.app, h.app.project
	r := p.build.rPackage
	req := datasession.Request{Op: "cmdSource", BuildToken: 11, Path: "00check.log", Silent: true}
	loc := datasession.CommandLocation{Path: "R/increment.R", Line: 2, Column: 3}
	source := &datasession.CommandSource{Path: req.Path, Locations: []datasession.CommandLocation{loc}}
	result := datasession.Response{OK: true, CmdSource: source}
	r.session = scienceBuildSession{token: req.BuildToken, generation: p.science.rGeneration, trustRevision: p.trust.revision}
	p.science.rGeneration++
	a.receiveScienceBuildSession(p, req, &result, nil)
	if r.session.source != nil {
		t.Fatal("previous session exposed links")
	}
	r.session.generation = p.science.rGeneration
	a.receiveScienceBuildSession(p, req, &result, nil)
	if r.session.source != source {
		t.Fatal("missing source links")
	}
	h.redraw()
	h.clickLabeled("R/increment.R:2:3")
	h.settleChain()
	d := p.docs.byPath(filepath.Join(root, "R", "increment.R"))
	if d == nil {
		t.Fatal("link did not open the source")
	}
	if from, to := d.view.Selection(); from != to || from != len("increment <- function(x) {\n  ") {
		t.Fatalf("source caret %d:%d", from, to)
	}
	if p.science.client != nil {
		t.Fatal("opening a source ran R")
	}
}

func TestScienceBuildSessionLoadAndLocate(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 runs a local package in the active R session")
	}
	h, root := buildSessionFixture(t)
	a, p := h.app, h.app.project
	s, r := &p.science, p.build.rPackage
	settle := func() {
		t.Helper()
		h.awaitWithin(30*time.Second, "R package session", func() bool { return !r.choosing && !s.busy })
		h.settleChain()
	}
	a.sendScience(p, datasession.Request{Op: "execute", Code: "demo <- 42L; process <- Sys.getpid(); cat(requireNamespace('pkgload', quietly=TRUE))"})
	settle()
	if strings.HasSuffix(strings.TrimSpace(s.console), "FALSE") {
		t.Skip("optional pkgload package unavailable")
	}
	client := s.client
	h.clickLabeled(h.shared("desktop.science.build.load"))
	settle()
	if client == nil || s.client != client || p.build.newest != nil || len(s.panels.history) != 1 || !strings.Contains(s.console, "tinycheck") {
		t.Fatalf("load changed session or ran a build: %s", s.console)
	}
	a.sendScience(p, datasession.Request{Op: "execute", Code: "stopifnot(process == Sys.getpid(), tinycheck::increment(demo) == 43L); cat('same-process')"})
	settle()
	if !strings.HasSuffix(strings.TrimSpace(s.console), "same-process") {
		t.Fatalf("package not callable in the same session: %s", s.console)
	}
	if err := h.driver.QueueOpenFiles([]string{filepath.Join(root, "00check.log")}, nil); err != nil {
		t.Fatal(err)
	}
	h.clickLabeled(h.shared("desktop.science.build.readLog"))
	settle()
	if r.session.source == nil || len(r.session.source.Locations) != 1 || r.session.source.Locations[0].Line != 5 || s.client != client {
		t.Fatalf("check log missing: %s", s.console)
	}
	entry := &runEntry{id: "failed-package", label: "tests", outcome: runFailed, output: newOutputBuffer(100, 4096)}
	entry.output.apply(outputChunk{lines: []styledLine{{text: "Error in R/increment.R:2:3"}}})
	a.addRunSession(p, entry)
	r.session.failedRun = entry.id
	h.redraw()
	h.clickLabeled(h.shared("desktop.science.build.findFailure"))
	settle()
	if r.session.source == nil || r.session.source.Locations[0].Path != "R/increment.R" || entry.output.row(0).text != "Error in R/increment.R:2:3" {
		t.Fatalf("run lost its link or output: %s", s.console)
	}
	if err := os.WriteFile(filepath.Join(root, "R", "increment.R"), []byte("increment <- function(x) {\n  x +\n}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	h.clickLabeled(h.shared("desktop.science.build.load"))
	settle()
	if source := r.session.source; source == nil || len(source.Locations) == 0 || source.Locations[0].Path != "R/increment.R" || source.Locations[0].Line != 3 || s.client != client {
		t.Fatalf("package syntax error did not link to the source in this session: %s", s.console)
	}
	for _, marker := range []string{"profile-ran", "log-ran"} {
		if _, err := os.Stat(filepath.Join(root, marker)); !os.IsNotExist(err) {
			t.Fatalf("executed %s", marker)
		}
	}
}

func TestScienceBuildSessionInterruptLoad(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" || os.Getenv("OPENIDE_TEST_ARK_ADAPTER") == "" {
		t.Skip("requires an Ark session")
	}
	h, root := buildSessionFixture(t)
	a, p := h.app, h.app.project
	s := &p.science
	execute := func(code string) {
		t.Helper()
		a.sendScience(p, datasession.Request{Op: "execute", Code: code})
		h.settleChain()
	}
	execute("answer <- 42L; pid <- Sys.getpid(); cat(requireNamespace('pkgload', quietly=TRUE))")
	if strings.HasSuffix(strings.TrimSpace(s.console), "FALSE") {
		t.Skip("optional pkgload package unavailable")
	}
	client := s.client
	started := filepath.Join(root, "started")
	hook := filepath.Join(root, "R", "onload.R")
	code := ".onLoad <- function(libname, pkgname) { file.create(" + strconv.Quote(filepath.ToSlash(started)) + "); Sys.sleep(60) }"
	if err := os.WriteFile(hook, []byte(code), 0600); err != nil {
		t.Fatal(err)
	}
	h.sendClick(center(h.hitLabeled(h.shared("desktop.science.build.load"))))
	awaitStateWithin(t, h, 30*time.Second, "package .onLoad", func() bool {
		_, err := os.Stat(started)
		return err == nil
	})
	if s.interrupt == nil || !s.busy {
		t.Fatal("package load cannot be interrupted")
	}
	h.frames()
	h.sendClick(center(h.hitLabeled(h.shared("desktop.science.interrupt"))))
	awaitStateWithin(t, h, 15*time.Second, "interrupt load", func() bool { return !s.busy })
	h.settleChain()
	if s.client != client || s.interrupt != nil || !strings.Contains(s.console, h.shared("desktop.science.interrupted")) ||
		strings.Contains(s.console, h.shared("desktop.science.build.loadProblem")) {
		t.Fatalf("unexpected interrupted session: %.600s", s.console)
	}
	execute("stopifnot(pid == Sys.getpid(), answer == 42L, !isNamespaceLoaded('tinycheck')); cat('ready-again')")
	if !strings.HasSuffix(strings.TrimSpace(s.console), "ready-again") {
		t.Fatalf("session lost or partial package left behind: %.700s", s.console)
	}
	if err := os.Remove(hook); err != nil {
		t.Fatal(err)
	}
	h.clickLabeled(h.shared("desktop.science.build.load"))
	h.settleChain()
	execute("stopifnot(pid == Sys.getpid(), tinycheck::increment(answer) == 43L); cat('reloaded')")
	if !strings.HasSuffix(strings.TrimSpace(s.console), "reloaded") {
		t.Fatalf("retry failed: %.800s", s.console)
	}
}

func TestScienceBuildSessionRejectsChangedLink(t *testing.T) {
	h, root := buildSessionFixture(t)
	a, p := h.app, h.app.project
	r := p.build.rPackage
	loc := datasession.CommandLocation{Path: "R/linked.R", Line: 2, Column: 3}
	source := &datasession.CommandSource{Path: "00check.log", Locations: []datasession.CommandLocation{loc}}
	r.session = scienceBuildSession{source: source, generation: p.science.rGeneration, trustRevision: p.trust.revision}
	outside := filepath.Join(t.TempDir(), "secret.R")
	if err := os.WriteFile(outside, []byte("x <- 42\n"), 0600); err != nil {
		t.Fatal(err)
	}
	linked := filepath.Join(root, "R", "linked.R")
	if err := os.Symlink(outside, linked); err != nil {
		t.Skipf("cannot create a symlink: %v", err)
	}
	a.openScienceBuildSource(p, r, source, 0)
	h.settleChain()
	if p.docs.byPath(linked) != nil || p.docs.byPath(outside) != nil || p.science.client != nil {
		t.Fatal("opened a replaced source through a link")
	}
}
