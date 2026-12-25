//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
)

func TestVisualScienceNotebookLanguageArk(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("requires R and the packaged Ark plugin")
	}
	h, window := scienceArkHarness(t, true)
	a, p := h.app, h.app.project
	s := &p.science
	t.Cleanup(func() { a.closeScience(p) })
	a.switchScienceProfile(p, &integrations.R)
	ready := func() bool {
		return s.rStarted && !s.busy && s.client == s.arkClient && a.scienceRFieldServer(p) != nil
	}
	awaitStateWithin(t, h, 40*time.Second, "parent kernel", ready)
	parent := s.client
	const outside = "openide_nb_parent_5468"
	const inside = "openide_nb_cell_0317"
	a.sendScience(p, datasession.Request{Op: "execute", Code: outside + " <- 1L"})
	awaitStateWithin(t, h, 30*time.Second, "parent variable", ready)
	d, v := openNotebookForCompletion(t, h)
	capture := func(name string) {
		t.Helper()
		if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
			if err := os.MkdirAll(dir, 0755); err != nil {
				t.Fatal(err)
			}
			if err := window.Screenshot(filepath.Join(dir, "science-notebook-"+name+".png")); err != nil {
				t.Fatal(err)
			}
		}
	}
	m := &v.language.suggestions
	notebookDraft(t, h, d, inside+" <- 2L")
	a.runNotebook(p, d, v, false, false)
	awaitStateWithin(t, h, 45*time.Second, "dedicated notebook kernel", func() bool { return v.run == nil && s.client != parent && ready() })
	kernel := s.client
	if s.rDocumentRecord(d) != s.activeRRecord() {
		t.Fatal("wrong active console")
	}
	if a.lspStatusServer() != a.scienceRFieldServer(p) || a.lspStatusServer() == nil {
		t.Fatal("status bar did not follow the dedicated kernel")
	}
	complete := func(want, exclude string) {
		t.Helper()
		notebookDraft(t, h, d, "# 分析 🧪\nvalue <- openide_nb_")
		if err := h.driver.Key(gfx.KeySpace, gfx.ModifierControl); err != nil {
			t.Fatal(err)
		}
		awaitStateWithin(t, h, 12*time.Second, "notebook completion", func() bool { return m.ark == nil })
		if !m.current(v.editor.GetEditor()) || !slices.ContainsFunc(m.edits.Items, func(item integrations.ConsoleSuggestion) bool { return item.Source == "Ark" && item.Insert == want }) ||
			slices.ContainsFunc(m.edits.Items, func(item integrations.ConsoleSuggestion) bool { return item.Insert == exclude }) {
			t.Fatalf("incorrect notebook candidates, want %s, not %s: %+v", want, exclude, m.edits.Items)
		}
		rect := h.popupHit(want)
		if rect.Width < 80 || rect.Height < 14 {
			t.Fatalf("invalid cell popup %+v", rect)
		}
		capture("ark-" + want)
		pt := center(rect)
		if err := h.driver.Click(pt.X, pt.Y); err != nil {
			t.Fatal(err)
		}
		awaitStateWithin(t, h, 5*time.Second, "completion insertion", func() bool { return !m.open })
		if !strings.HasSuffix(v.editor.Text(), want) || v.book.Cells[v.index].Source != v.editor.Text() || m.open || s.busy {
			t.Fatalf("completion did not insert the visible item: %q", v.editor.Text())
		}
	}
	complete(inside, outside)
	notebookDraft(t, h, d, "stats::rnor")
	if err := h.driver.Key(gfx.KeySpace, gfx.ModifierControl); err != nil {
		t.Fatal(err)
	}
	awaitStateWithin(t, h, 12*time.Second, "notebook function completion", func() bool { return m.ark == nil })
	index := slices.IndexFunc(m.edits.Items, func(item integrations.ConsoleSuggestion) bool {
		return item.Source == "Ark" && item.Insert == "rnorm()" && item.InsideCall
	})
	if index < 0 || !m.current(v.editor.GetEditor()) {
		t.Fatalf("missing rnorm completion: %+v", m.edits.Items)
	}
	m.list.Select(index)
	h.key(gfx.KeyTab)
	awaitStateWithin(t, h, 12*time.Second, "accepted notebook function", func() bool { return m.signature.pending == nil })
	if !m.signature.shown || m.signature.highlighted != "n" || !m.signature.current(v.editor.GetEditor()) ||
		v.editor.Text() != "stats::rnorm()" || v.book.Cells[v.index].Source != v.editor.Text() || s.client != kernel || s.busy {
		t.Fatalf("wrong inserted call or hint in the dedicated notebook: %q, %+v", v.editor.Text(), m.signature)
	}
	capture("ark-accepted-function")
	h.key(gfx.KeyEscape)
	// Select the third parameter out of order. Only Ark's answer can tell
	// the UI which default belongs to this named argument.
	notebookDraft(t, h, d, "stats::rnorm(n = 12, sd")
	if err := h.driver.Key(gfx.KeySpace, gfx.ModifierControl); err != nil {
		t.Fatal(err)
	}
	awaitStateWithin(t, h, 12*time.Second, "notebook named parameter", func() bool { return m.ark == nil })
	index = slices.IndexFunc(m.edits.Items, func(item integrations.ConsoleSuggestion) bool {
		return item.Source == "Ark" && item.Insert == "sd = " && item.Kind == integrations.ConsoleArgument
	})
	if index < 0 || !m.current(v.editor.GetEditor()) {
		t.Fatalf("missing sd completion: %+v", m.edits.Items)
	}
	m.list.Select(index)
	h.key(gfx.KeyEnter)
	awaitStateWithin(t, h, 12*time.Second, "named parameter hint", func() bool { return m.signature.pending == nil })
	if !m.signature.shown || m.signature.highlighted != "sd = 1" || !m.signature.current(v.editor.GetEditor()) ||
		v.editor.Text() != "stats::rnorm(n = 12, sd = " || v.book.Cells[v.index].Source != v.editor.Text() || s.client != kernel || s.busy {
		t.Fatalf("wrong named parameter hint: %q, %+v", v.editor.Text(), m.signature)
	}
	capture("ark-accepted-argument")
	h.key(gfx.KeyEscape)
	notebookDraft(t, h, d, "stats::rnorm")
	h.typeText("(")
	awaitStateWithin(t, h, 12*time.Second, "notebook signature", func() bool { return m.signature.pending == nil })
	if !m.signature.shown || !strings.Contains(m.signature.label, "rnorm") {
		t.Fatalf("missing signature: %q", m.signature.label)
	}
	capture("ark-signature")
	h.key(gfx.KeyEscape)
	if m.signature.shown {
		t.Fatal("escape did not close the signature")
	}
	notebookDraft(t, h, d, "stats::rnorm")
	h.key(gfx.KeyF1)
	awaitStateWithin(t, h, 18*time.Second, "notebook help", func() bool { return !s.busy && s.panels.docs.scienceHelpPage != nil })
	if s.client != kernel || !strings.Contains(s.help, "rnorm") {
		t.Fatalf("wrong help or kernel: %.150s", s.help)
	}
	if !a.switchScienceRSession(p, 0) {
		t.Fatal("cannot return to parent")
	}
	awaitStateWithin(t, h, 40*time.Second, "parent language server", ready)
	if s.client != parent {
		t.Fatal("wrong parent kernel")
	}
	notebookDraft(t, h, d, "openide_nb_parent_54")
	if err := h.driver.Key(gfx.KeySpace, gfx.ModifierControl); err != nil {
		t.Fatal(err)
	}
	if m.open || m.ark != nil {
		t.Fatal("inactive dedicated session borrowed parent variables")
	}
	d.rSessionMode = rDocumentUseCurrent
	complete(outside, inside)
	if s.client != parent || len(s.rSessions) != 2 {
		t.Fatal("requests created a third session")
	}
}
