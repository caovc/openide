package workbench

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/buildprocess"
	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/documentio"
	"github.com/caovc/openide/desktop/internal/editor/rope"
)

const scienceRRenderExample = "---\ntitle: Flowers\nformat: pdf\n---\n\n" +
	"```{r}\n#| echo: false\nspecies <- readLines('value.txt')\ncat('rendered-', species, ' / R ', as.character(getRversion()), sep='')\n```\n\n" +
	"![diagram](diagram.svg)\n"

func TestScienceRRenderLocation(t *testing.T) {
	source := rope.FromString(scienceRRenderExample)
	for log, want := range map[string]int{
		"Error\nQuitting from source.qmd:6-10 [unnamed-chunk-1]\nExecution halted\n": 8,
		"Quitting from lines 6-10 [a] (source.qmd)":                                  8,
		"Quitting from source.qmd:6-16 [a]":                                          0,
		"Quitting from other.qmd:6-10 [a]":                                           0,
		"Quitting from ../source.qmd:6-10 [a]":                                       0,
		"Quitting from source.Rmd:6-10 [a]":                                          0,
	} {
		if got := scienceRRenderErrorLine(source, "study.qmd", log); got != want {
			t.Fatalf("location for %q: got %d, want %d", log, got, want)
		}
	}
}

func TestScienceRRenderSnapshot(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "source.Rmd")
	if err := os.WriteFile(path, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	req := scienceRRenderRequest{
		root: root, relative: "source.Rmd", snapshot: rope.FromString("source"),
		engine: "rmarkdown", allowed: func() bool { return true },
	}
	if _, err := req.run(t.Context()); !errors.Is(err, errRRenderChanged) {
		t.Fatalf("changed source accepted: %v", err)
	}
	req.allowed = func() bool { return false }
	if _, err := req.run(t.Context()); !errors.Is(err, context.Canceled) {
		t.Fatalf("untrusted render: %v", err)
	}
	if _, err := readScienceRRenderFile(root, "../source.Rmd", 1024); err == nil {
		t.Fatal("escaped the project")
	}
	if _, err := readScienceRRenderFile(root, "source.Rmd", 3); !errors.Is(err, documentio.ErrTooLarge) {
		t.Fatalf("did not cap input: %v", err)
	}
	preview := scienceRRenderResult{path: path, digest: sha256.Sum256([]byte("changed"))}
	dest := filepath.Join(root, "out")
	if _, err := preview.save(t.Context(), dest); err != nil {
		t.Fatal(err)
	}
	if _, err := preview.save(t.Context(), dest); err == nil {
		t.Fatal("appending an extension overwrote a file")
	}
	if _, err := preview.save(t.Context(), path); err == nil {
		t.Fatal("overwrote source text")
	}
	if err := os.WriteFile(path, []byte("replacement"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := preview.save(t.Context(), dest+".html"); !errors.Is(err, documentio.ErrConflict) {
		t.Fatalf("replaced snapshot accepted: %v", err)
	}
}

func TestScienceRRenderArguments(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Project's data (2026)")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	launcher := filepath.Join(home, "bin", "Rscript")
	if runtime.GOOS == "windows" {
		launcher += ".exe"
	}
	for _, file := range []string{launcher, filepath.Join(home, "library", "base", "DESCRIPTION")} {
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte("fixture"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	req := scienceRRenderRequest{
		root: dir, relative: "document.Rmd", launcher: launcher,
		engine: "rmarkdown", allowed: func() bool { return true },
	}
	work := t.TempDir()
	cmd, err := req.command(t.Context(), work, "source.Rmd")
	if err != nil || cmd.WorkingDirectory != work || cmd.Executable != launcher ||
		len(cmd.Arguments) != 4 || cmd.Arguments[2] != rRenderScript || cmd.Arguments[3] != dir {
		t.Fatalf("unexpected renderer arguments: %+v, %v", cmd, err)
	}
	if strings.Contains(cmd.Arguments[2], dir) || strings.Contains(cmd.Arguments[2], req.relative) {
		t.Fatal("document path was inserted into R code")
	}
	if cmd.Environment["R_HOME"] != home || cmd.Environment["RHOME"] != home {
		t.Fatal("render could inherit an unrelated version of R")
	}
}

func TestScienceRRenderInterpreter(t *testing.T) {
	launcher := os.Getenv("OPENIDE_TEST_R_ALTERNATE")
	if launcher == "" || os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R_ALTERNATE names the second R installation")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	req := scienceRRenderRequest{root: t.TempDir(), relative: "study.Rmd", launcher: launcher,
		engine: "rmarkdown", allowed: func() bool { return true }}
	cmd, err := req.command(ctx, t.TempDir(), "source.Rmd")
	if err != nil {
		t.Fatal(err)
	}
	// Only probe the interpreter. An alternate R may have neither
	// rmarkdown nor knitr installed.
	cmd.Arguments = []string{"--vanilla", "--default-packages=NULL", "-e", "cat(enc2utf8(R.home()))"}
	var out strings.Builder
	proc, err := buildprocess.Start(ctx, cmd, func(stream buildprocess.Stream, text string) {
		if stream == buildprocess.Stdout && out.Len() < 4096 {
			out.WriteString(text)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := proc.Wait(); err != nil {
		t.Fatal(err)
	}
	resolved, err := filepath.EvalSymlinks(launcher)
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Dir(resolved)
	if runtime.GOOS == "windows" && strings.EqualFold(filepath.Base(bin), "x64") {
		bin = filepath.Dir(bin)
	}
	expected, err := os.Stat(filepath.Dir(bin))
	if err != nil {
		t.Fatal(err)
	}
	current, err := os.Stat(strings.TrimSpace(out.String()))
	if err != nil || !os.SameFile(expected, current) {
		t.Fatalf("expected selected launcher %q, found R home %q", launcher, out.String())
	}
	t.Logf("selected R home %s", out.String())
}

func TestScienceRRenderStopAndTrust(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	h.app.settings.DisableAutoSave = true
	p, d := openSyncDocumentText(t, h, h.app.project.root, "study.Rmd", scienceRRenderExample)
	start := func() *int {
		calls := 0
		job := &scienceRRender{cancel: func() { calls++ }}
		p.science.render = job
		d.rChunks = &scienceRChunks{path: d.path, generation: p.science.rGeneration, revision: d.view.Revision(), render: job}
		h.redraw()
		return &calls
	}
	stops := start()
	h.clickLabeled(h.shared("desktop.science.render.stop"))
	if *stops != 1 || !p.science.render.stopped {
		t.Fatal("stop did not cancel the active render")
	}
	edits := start()
	h.clickLabeled(h.shared("desktop.science.chunk.insert"))
	if *edits != 1 || !d.dirty() {
		t.Fatal("source change did not stop its render")
	}
	if !d.view.Undo() || d.dirty() {
		t.Fatal("unable to restore saved source")
	}
	revoked := start()
	h.app.applyProjectTrust(p, false)
	h.settleChain()
	if *revoked != 1 || p.science.render != nil {
		t.Fatal("revoking trust left the renderer active")
	}
	// applyProjectTrust was invoked directly. Paint the replacement
	// toolbar below the safe-mode notice before reading click positions.
	h.redraw()
	h.clickLabeled(h.shared("desktop.science.render.preview"))
	if p.science.client != nil {
		t.Fatal("preview started before project trust")
	}
	if !p.trust.asking {
		t.Fatalf("no trust prompt for a clean saved document: %v", noticeTexts(h.app))
	}
	h.app.answerPrompt(nil)
}

func TestScienceRRenderSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R_RENDER") != "1" {
		t.Skip("OPENIDE_TEST_R_RENDER=1 runs Ark, rmarkdown and Quarto")
	}
	for _, ext := range []string{".Rmd", ".qmd"} {
		t.Run(ext, func(t *testing.T) {
			h := newHarness(t, &testKernel{Client: core.NewClient()})
			launcher := os.Getenv("OPENIDE_TEST_R_ALTERNATE")
			root := filepath.Join(t.TempDir(), "R 项目")
			if err := os.Mkdir(root, 0700); err != nil {
				t.Fatal(err)
			}
			for name, text := range map[string]string{
				"study.html": "previous", "value.txt": "42\n",
				"diagram.svg": "<svg width=\"1\" height=\"1\" xmlns=\"http://www.w3.org/2000/svg\"><rect width=\"1\" height=\"1\"/></svg>",
			} {
				if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0600); err != nil {
					t.Fatal(err)
				}
			}
			h.open(root)
			p, d := openSyncDocumentText(t, h, root, "study"+ext, scienceRRenderExample)
			d.rSessionMode = rDocumentUseCurrent
			t.Cleanup(func() { h.app.closeScience(p) })
			if launcher != "" && !h.app.addScienceRSession(p, launcher) {
				t.Fatal("could not select the requested R installation")
			}
			h.redraw()
			h.sendClick(center(h.hitLabeled(h.shared("desktop.science.render.preview"))))
			h.awaitWithin(120*time.Second, "R document renderer", func() bool {
				return !p.science.busy && p.science.render == nil && d.rChunks != nil && d.rChunks.run == nil
			})
			h.settleChain()
			v := d.rChunks
			if launcher != "" && p.science.launcher != launcher {
				t.Fatalf("render used %q instead of the selected launcher %q", p.science.launcher, launcher)
			}
			if v == nil || v.engine == nil || v.preview == nil || p.science.widgetPreview == nil || p.science.widgetPreview.path != v.preview.path {
				if v != nil {
					t.Logf("renderer=%+v log=%q", v.engine, v.result)
				}
				t.Fatalf("missing HTML in Viewer: %v", noticeTexts(h.app))
			}
			data, err := os.ReadFile(v.preview.path)
			_, version := p.science.client.ArkInstallation()
			if err != nil || version == "" || !bytes.Contains(data, []byte("rendered-42 / R "+version)) || bytes.Contains(data, []byte("src=\"diagram.svg\"")) {
				t.Fatalf("missing rendered value or image: bytes=%d err=%v", len(data), err)
			}
			t.Logf("rendered %s with R %s, matching Ark", ext, version)
			if got, err := os.ReadFile(filepath.Join(root, "study.html")); err != nil || string(got) != "previous" || d.dirty() {
				t.Fatal("render changed the source or existing output")
			}
			for _, obj := range p.science.objects {
				if obj.Name == "species" {
					t.Fatal("render published objects to Ark")
				}
			}
			target := filepath.Join(t.TempDir(), "export.html")
			if err := h.driver.QueueSaveFile(target, nil); err != nil {
				t.Fatal(err)
			}
			h.clickLabeled(h.shared("desktop.science.render.save"))
			h.settleChain()
			if saved, err := os.ReadFile(target); err != nil || !bytes.Equal(saved, data) {
				t.Fatalf("save changed output: %v / %s", err, strings.Join(noticeTexts(h.app), " "))
			}
		})
	}
}
