package workbench

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/editorview"
)

func TestScienceRSectionsBoundaries(t *testing.T) {
	src := strings.Join([]string{
		"intro <- 2", "# Setup ----", "x <- 2", "fn <- function(x) {",
		"  # Not a heading ----", "  x", "}", "text <- r\"(",
		"# Example ----", ")\"", "", "### 模型 =====", "y <- fn(x)", "# Done ####", "",
	}, "\r\n")
	folds, index := scienceRSectionRanges(t.Context(), []byte(src), nil)
	want := []editorview.FoldRange{{StartLine: 1, EndLine: 9}, {StartLine: 11, EndLine: 12}}
	if !slices.Equal(folds, want) || index == nil || len(index.items) != 3 ||
		index.items[0].title != "Setup" || index.items[1].title != "模型" || index.items[2].title != "Done" ||
		index.at(0) != -1 || index.at(9) != 0 || index.at(11) != 1 || index.at(13) != 2 || index.items[2].fold {
		t.Fatalf("unexpected section boundaries or labels: %v %+v", folds, index)
	}
	for _, line := range []string{"# Ordinary prose", "# %% Cell", "# +", "# Short ---", "# No space----", "########", "#' Example ----", "x <- 2 # Trailing ===="} {
		if title := scienceRSectionTitle(line); title != "" {
			t.Errorf("unexpected heading %q from %q", title, line)
		}
	}
	for _, pending := range []string{"x <-", "if (ok)", "values |>", "score +"} {
		text := pending + "\n# Inside ----\nnextValue()\n# Outside ----\nprint(x)\n"
		folds, index := scienceRSectionRanges(t.Context(), []byte(text), nil)
		if index == nil || len(index.items) != 1 || index.items[0].title != "Outside" ||
			len(folds) != 1 || folds[0].StartLine != 3 {
			t.Errorf("a heading split an unfinished expression %q: %v %+v", pending, folds, index)
		}
	}
}

func TestScienceRSectionsProviderRanges(t *testing.T) {
	source := []byte(strings.Repeat("# Model ----\nx\ny\nz\n", 3))
	first := editorview.FoldRange{StartLine: 0, EndLine: 3}
	middle := editorview.FoldRange{StartLine: 4, EndLine: 7}
	last := editorview.FoldRange{StartLine: 8, EndLine: 11}
	for _, tc := range []struct {
		name     string
		provider editorview.FoldRange
		added    []editorview.FoldRange
	}{
		{"nested", editorview.FoldRange{StartLine: 1, EndLine: 2}, []editorview.FoldRange{first, middle, last}},
		{"crossing", editorview.FoldRange{StartLine: 2, EndLine: 5}, []editorview.FoldRange{last}},
		{"same start", editorview.FoldRange{StartLine: 0, EndLine: 1}, []editorview.FoldRange{middle, last}},
		{"already supplied", middle, []editorview.FoldRange{first, last}},
		{"enclosing", editorview.FoldRange{StartLine: 1, EndLine: 10}, []editorview.FoldRange{middle}},
	} {
		got, index := scienceRSectionRanges(t.Context(), source, []editorview.FoldRange{tc.provider})
		if !slices.Equal(got, append([]editorview.FoldRange{tc.provider}, tc.added...)) || index == nil || len(index.items) != 3 {
			t.Errorf("%s: lost an original fold or added a conflicting section: %+v", tc.name, got)
		}
	}
}

func TestScienceRSectionsLimits(t *testing.T) {
	src := []byte(strings.Repeat("# "+strings.Repeat("模", 130)+" ----\nx\n", scienceRSectionLimit+1))
	folds, index := scienceRSectionRanges(t.Context(), src, nil)
	if index == nil || len(index.items) != scienceRSectionLimit || index.omittedAt != 2*scienceRSectionLimit ||
		index.at(index.omittedAt) != -1 || len(folds) != scienceRSectionLimit || folds[len(folds)-1].EndLine != index.omittedAt-1 ||
		!utf8.ValidString(index.items[0].title) || utf8.RuneCountInString(index.items[0].title) > 96 {
		t.Fatal("the menu exceeded its bound or the final fold hid an omitted heading")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	original := []editorview.FoldRange{{StartLine: 2, EndLine: 3}}
	if got, index := scienceRSectionRanges(ctx, src, original); !slices.Equal(got, original) || index != nil {
		t.Fatal("canceled section scan damaged a provider's ranges")
	}
}

const scienceRSectionReport = "# Prepare data ----\nvalues <- c(12, 15, 18)\n\n" +
	"## Model ====\nscore <- function(x) {\n  mean(x)\n}\nresult <- score(values)\n\n" +
	"# Model ####\nprint(result)\n"

func TestScienceRSectionsEditor(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	h.app.settings.DisableAutoSave = true
	h.app.applyProjectTrust(h.app.project, false)
	p, d := openSyncDocumentText(t, h, h.app.project.root, "report.R", scienceRSectionReport)
	h.await("R section titles", func() bool { return d.folds.sections != nil })
	h.redraw()
	index := d.folds.sections
	// The default indentation provider ends the fold before the closing brace.
	if len(index.items) != 3 || !slices.Contains(d.view.FoldRanges(), editorview.FoldRange{StartLine: 4, EndLine: 5}) {
		t.Fatalf("a section displaced an indented function range: %+v", d.view.FoldRanges())
	}
	choose := func(label string) {
		t.Helper()
		h.clickLabeled(h.shared("desktop.science.rSections.open"))
		h.popupClick(label)
		h.settleChain()
	}
	choose(index.items[2].label(h.app.language()))
	if _, caret := d.view.SelectionOffsets(); caret != strings.Index(scienceRSectionReport, "# Model ####") || !d.view.Owns(h.driver.Snapshot().Focused) {
		t.Fatal("a duplicated section name selected the wrong source line or lost editor focus")
	}
	choose(index.items[1].label(h.app.language()))
	choose(h.shared("desktop.science.rSections.collapse"))
	if !d.view.Folded(3) || d.view.Folded(4) || p.trust.asking || p.science.client != nil || d.dirty() {
		t.Fatal("folding the section affected its nested function, source or interpreter")
	}
	choose(h.shared("desktop.science.rSections.expand"))
	if d.view.Folded(3) {
		t.Fatal("section was not expanded")
	}
	// Drive the editor's debounce clock explicitly. No real timer needs
	// to fire to verify either side of the revision boundary.
	now := h.app.now
	clock := now()
	h.app.now = func() time.Time { return clock }
	if err := d.view.ApplyEdits([]editorview.TextEdit{{Text: "# New ----\nvalue <- 1\n"}}); err != nil {
		t.Fatal(err)
	}
	h.redraw()
	if _, ok := h.findPageHit(h.shared("desktop.science.rSections.open")); ok && d.folds.sections == index {
		t.Fatal("the stale section menu was available after an edit")
	}
	clock = clock.Add(foldDelay)
	h.redraw()
	h.app.now = now
	h.await("updated R section titles", func() bool {
		return d.folds.sections != nil && d.folds.sections != index && d.folds.revision == d.view.Revision()
	})
	if got := d.folds.sections.items; len(got) != 4 || got[0].title != "New" || got[1].line != 2 {
		t.Fatalf("the edited outline has stale locations: %+v", got)
	}
	_, ordinary := openSyncDocumentText(t, h, p.root, "report.txt", scienceRSectionReport)
	h.settleChain()
	if _, ok := h.findPageHit(h.shared("desktop.science.rSections.open")); ok || ordinary.folds.sections != nil {
		t.Fatal("a non-R document acquired an R section menu")
	}
}

func TestScienceRSectionsProviderRefresh(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	p, d := openSyncDocumentText(t, h, h.app.project.root, "report.Rscript", scienceRSectionReport)
	h.await("R section folds", func() bool { return d.folds.sections != nil })
	first := d.folds.sections
	revision := d.view.Revision()
	if !d.view.ToggleFold(3) {
		t.Fatal("cannot fold the second section")
	}
	provider := []core.FoldingRange{{StartLine: 4, EndLine: 5}}
	h.app.finishDocumentFoldRanges(p, d, provider, revision)
	h.await("provider folds plus sections", func() bool { return d.folds.sections != first && d.folds.cancel == nil })
	if !d.view.Folded(3) || !slices.Contains(d.view.FoldRanges(), editorview.FoldRange{StartLine: 4, EndLine: 5}) {
		t.Fatal("updating the provider lost its range or expanded a collapsed section")
	}
	previous := d.folds.sections
	// The worker may finish immediately. Editing before the next pump
	// guarantees that even such a result belongs to an older snapshot.
	h.app.finishDocumentFoldRanges(p, d, provider, revision)
	if err := d.view.ApplyEdits([]editorview.TextEdit{{Text: "# New ----\n"}}); err != nil {
		t.Fatal(err)
	}
	h.settle()
	if d.folds.sections != previous {
		t.Fatal("late provider results replaced the outline after an edit")
	}
}
