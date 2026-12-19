package workbench

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/editor/rope"
	"github.com/caovc/openide/desktop/internal/i18n"
)

func TestScienceROutlineFences(t *testing.T) {
	src := strings.Join([]string{
		"---", "title: Example", "sample: |", "  ```{r yaml}", "  print(1)", "  ```", "---",
		"Inline `r 2 + 2` and ```{r inline}```.",
		"````markdown", "```{r nested}", "x <- 1", "```", "````",
		"~~~text", "```{r nested2}", "x <- 2", "```", "~~~",
		"    ```{r indented}", "    x <- 1", "    ```",
		"Notes <!--x--> <!--", "```{r comment}", "x <- 3", "```", "-->",
		"<pre><!--", "-->", "```{r pre}", "x <- 3", "```", "</pre>",
		"> ```{r quote}", "> x <- 4", "> ```",
		"```{python}", "x = 1", "```",
		"```{r wrong, 'engine'='python'}", "x = 2", "```",
		"```{r child}", "#| child: other.Rmd", "x <- 1", "```",
		"```{r flow}", "#| {engine: python}", "x = 7", "```",
		"  ````{r, label='目录 数据'}", "x <- 1", "  ````",
		"```{r}", "#| label: chart", "#| eval: false", "plot(x)", "```",
		"```{r final}", "x <- r\"(", "#| label: inner", ")\"", "```",
		"```{r unfinished}", "never <- 1",
	}, "\r\n")
	source := rope.FromString(src)
	fences := newScienceRChunkGuard(source).closed
	symbols := scienceROutline(t.Context(), i18n.English, source, fences, nil)
	if len(symbols) != 3 || symbols[0].Name != "目录 数据" || symbols[1].Name != "chart" || symbols[2].Name != "final" {
		t.Fatalf("misclassified example, nested or foreign fences: %+v", symbols)
	}
	first := symbols[0]
	if first.SelectionRange.Start.UTF16Column != 2 || first.Range.Start.Line != source.LineOf(strings.Index(src, "目录")) ||
		!symbolContains(first.Range, first.Range.Start.Line+1, 4) || symbolContains(first.Range, first.Range.Start.Line+3, 0) {
		t.Fatalf("invalid source range: %+v", first)
	}
	skipped := i18n.Shared(i18n.English, "desktop.science.rOutline.batchSkipped")
	if row := symbols[1]; row.Detail == nil || !strings.HasPrefix(*row.Detail, skipped) {
		t.Fatal("an explicitly disabled chunk must remain navigable with a skipped indicator")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got := scienceROutline(ctx, i18n.English, source, fences, nil); len(got) != 0 {
		t.Fatal("canceled scan published symbols")
	}
}

func TestScienceROutlineCommentsAndOptions(t *testing.T) {
	src := "Intro <!--\n# Hidden heading\n```{r hidden}\nfoo()\n```\n-->\n" +
		"# Visible\n```{r, fig.cap='caption, label = not-a-label, text'}\nbar()\n```\n" +
		"```{r, options=list(x, label='nested'), label='real label'}\nbaz()\n```\n"
	symbols, err := scienceRDocumentOutline(t.Context(), core.NewClient(), i18n.English, rope.FromString(src))
	if err != nil {
		t.Fatal(err)
	}
	if len(symbols) != 1 || symbols[0].Name != "Visible" || len(symbols[0].Children) != 2 ||
		symbols[0].Children[0].Name != scienceRChunkTitle(i18n.English, 8, "") ||
		symbols[0].Children[1].Name != "real label" {
		t.Fatalf("a hidden heading, comment or option value became a title: %+v", symbols)
	}
}

const scienceROutlineReport = "---\ntitle: Iris review\n---\n\n" +
	"```{r setup}\nmeasure <- iris$Sepal.Length\n```\n\n" +
	"# Analysis\n\n```{r summary}\nsummary(measure)\n```\n\n" +
	"## Distribution\n\n```{r}\n#| label: fig-petals\nhist(measure)\n```\n\n" +
	"## Notes\n\n```{r inspect, eval=FALSE}\nhead(iris)\n```\n\n" +
	"# Appendix\n\n```{r}\nprint(length(measure))\n```"

func TestScienceROutlineStructure(t *testing.T) {
	for _, ext := range []string{".qmd", ".Rmd"} {
		t.Run(ext, func(t *testing.T) {
			h := newHarness(t, &testKernel{Client: core.NewClient()})
			d := openMarkdownFiles(t, h, [2]string{"report" + ext, scienceROutlineReport})[0]
			p := h.app.project
			h.app.applyProjectTrust(p, false)
			if ext == ".Rmd" {
				h.app.toggleReadOnly(d)
				if scienceRChunkDocument(p, d) {
					t.Fatal("read-only outline enabled execution")
				}
			}
			at := strings.Index(scienceROutlineReport, "hist(measure)")
			d.view.SetSelection(at, at)
			showStructure(t, h, d)
			s := &h.app.editor.outline
			want := []string{"setup", "Analysis", "  summary", "  Distribution", "    fig-petals", "  Notes", "    inspect", "Appendix", "  " + scienceRChunkTitle(h.app.language(), 30, "")}
			if !s.loaded || s.total != len(want) || !s.rMarkdown || !slices.Equal(outlineNames(s), want) {
				t.Fatalf("bad report hierarchy: availability %d, rows %q, want %q", s.availability, outlineNames(s), want)
			}
			if s.selected != 4 {
				t.Fatalf("caret in plot selected row %d", s.selected)
			}
			h.clickLabeled("inspect")
			h.settleChain()
			if line, column := d.view.CaretUTF16(); line != 23 || column != 0 || p.trust.asking || p.science.client != nil || d.dirty() {
				t.Fatalf("chunk navigation did not reach its fence without executing: %d:%d", line, column)
			}
			if !d.view.Owns(h.driver.Snapshot().Focused) {
				t.Fatal("the outline retained keyboard focus")
			}
			s.filter = "petals"
			s.buildRows()
			if got := outlineNames(s); !slices.Equal(got, []string{"Analysis", "  Distribution", "    fig-petals"}) {
				t.Fatalf("filter lost the chunk's heading chain: %q", got)
			}
		})
	}
}

func TestScienceROutlineUnsaved(t *testing.T) {
	kernel := newOutlineKernel()
	h := newHarness(t, kernel)
	h.app.settings.DisableAutoSave = true
	const first = "# Report\n\n```{r saved}\nx <- 1\n```\n"
	const more = "\n```{r draft}\nprint(x)\n```\n"
	d := openMarkdownFiles(t, h, [2]string{"report.qmd", first})[0]
	p := h.app.project
	h.app.applyProjectTrust(p, false)
	started, release := kernel.hold()
	t.Cleanup(release)
	h.app.reduceChrome(core.SetChromeOpen(itemStructure, true))
	h.app.invalidator.Invalidate()
	if err := h.driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if got := awaitValueWithin(t, h, 5*time.Second, started, "document outline"); got != first {
		t.Fatalf("unexpected source %q", got)
	}
	h.app.insertForTest(d, more)
	release()
	h.settle()
	s := &h.app.editor.outline
	if s.loaded && s.revision != d.view.Revision() {
		t.Fatal("a delayed response published old chunk positions")
	}
	if err := h.driver.Advance(outlineDelay + outlineDelay/2); err != nil {
		t.Fatal(err)
	}
	h.settleUntil("updated report outline", func() bool { return s.loaded && s.revision == d.view.Revision() })
	if got := outlineNames(s); !slices.Equal(got, []string{"Report", "  saved", "  draft"}) || !d.dirty() || p.trust.asking || p.science.client != nil {
		t.Fatalf("outline did not follow the unsaved draft: %q", got)
	}
}
