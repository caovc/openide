package workbench

import (
	"os"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestScienceGridPreviewInspectRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises long-value inspection against a live R tab")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	send := func(req datasession.Request) { t.Helper(); a.sendScience(p, req); h.settleChain() }
	send(datasession.Request{Op: "execute", Code: `visits <- data.frame(id=1:3, note=c(NA,"",paste0(strrep("科普🙂",1900),"\nend…")), row.names=paste0("case-",1:3))`})
	send(datasession.Request{Op: "table", Name: "visits", SortColumn: 1, Descending: true, Limit: 10, ColumnLimit: 2})
	tab := p.science.tables.recent
	if tab == nil || tab.page == nil || len(tab.page.Rows) != 3 {
		t.Fatal("expected three sorted observations")
	}
	g, page := &tab.grid, tab.page
	g.startCells(0, 1, false)
	g.extendCells(2, 2)
	g.toggleTranspose()
	h.redraw()
	v := g.transpose.view
	if v == nil || v.columns[1].Title != "case-3" {
		t.Fatal("transposed heading lost the sorted row name")
	}
	previewGridClick(t, h.driver, v, 1, 1)
	h.key(gfx.KeyEnter)
	h.redraw()
	panel := g.previewDetail
	if panel == nil || !panel.current(g) || panel.field != "note" {
		t.Fatal("Enter did not inspect the transposed note")
	}
	first := strings.Join(panel.lines, "\n")
	h.clickLabeled(h.shared("desktop.scienceGrid.nextPart"))
	if full := first + strings.Join(panel.lines, "\n"); full != strings.Repeat("科普🙂", 1900)+"\nend…" {
		t.Fatal("the session value was shortened or split across a rune")
	}
	h.key(gfx.KeyEscape)
	if g.previewDetail != nil || !g.transpose.on || v.state.Selected() != 1 || v.active != 1 || g.page != page || p.science.busy {
		t.Fatal("inspection left the current orientation or requested another page")
	}
}

func TestScienceGridPreviewInspectOriginal(t *testing.T) {
	for _, swap := range []bool{false, true} {
		name := "slice"
		if swap {
			name = "transpose"
		}
		t.Run(name, func(t *testing.T) {
			const lang = i18n.English
			copied := queryPreviewClipboard(t)
			f := gridPreviewFixture(90, 6, lang, false)
			g := &f.tab.grid
			full := strings.Repeat("科普🙂", 1900) + "\nend…"
			literal := strings.Repeat("x", gridTextPreviewBytes-len("…")) + "…"
			g.page.Rows[22][2] = &full
			g.page.Rows[21][2] = &literal
			g.startCells(20, 1, false)
			g.extendCells(24, 3)
			d, err := app.NewDriver(ui.Configure(f.page, app.Config{Width: 320, Height: 542}), nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(d.Close)
			analysisPaint(t, d)
			if swap {
				g.toggleTranspose()
			} else {
				previewGridSlice(t, g)
			}
			analysisPaint(t, d)
			v, row := g.slice.view, 22
			if swap {
				v, row = g.transpose.view, 2
			} else {
				v.state.Scroll.ScrollTo(20 * g.rowHeight())
			}
			v.reveal(3, g.viewport)
			analysisPaint(t, d)
			previewGridClick(t, d, v, row, 3)
			warning := i18n.Shared(lang, "desktop.science.grid.preview.shortened")
			gridScrollHit(t, d, warning)
			x, y := v.state.Scroll.OffsetX, v.state.Scroll.Offset
			enter := func() {
				t.Helper()
				if err := d.Key(gfx.KeyEnter, 0); err != nil {
					t.Fatal(err)
				}
				analysisPaint(t, d)
			}
			if swap {
				analysisClick(t, d, i18n.Shared(lang, "desktop.science.grid.preview.openValue"))
			} else {
				enter()
			}
			panel := g.previewDetail
			if panel == nil || !panel.current(g) || !g.scrollBlocked() || panel.field != "observation" || panel.location != "Row 23 · Column 3" {
				t.Fatal("original source coordinates or dialog ownership changed")
			}
			first := strings.Join(panel.lines, "\n")
			if len(first) > gridDetailBytes || !utf8.ValidString(first) || !strings.HasPrefix(full, first) || panel.end != len(first) {
				t.Fatal("first part is not a complete UTF-8 prefix")
			}
			analysisClick(t, d, i18n.Shared(lang, "desktop.scienceGrid.nextPart"))
			if panel.start != len(first) || first+strings.Join(panel.lines, "\n") != full {
				t.Fatal("value split lost or repeated text")
			}
			analysisClick(t, d, i18n.Shared(lang, "desktop.science.grid.preview.copyOriginal"))
			if *copied != full {
				t.Fatalf("copied %d of %d original bytes", len(*copied), len(full))
			}
			if swap {
				analysisClick(t, d, i18n.Shared(lang, "ui.close"))
			} else {
				if err := d.Key(gfx.KeyEscape, 0); err != nil {
					t.Fatal(err)
				}
				analysisPaint(t, d)
			}
			if g.previewDetail != nil || panel.open || panel.lines != nil || v.state.Selected() != row || v.active != 3 || v.state.Scroll.Offset != y || v.state.Scroll.OffsetX != x ||
				d.Snapshot().Focused != v.state.Rows().At(row) || len(f.sent) != 0 {
				t.Fatalf("close did not restore the preview cursor at %d/3 and offset (%v,%v), got %d/%d (%v,%v), focus %v", row, x, y, v.state.Selected(), v.active, v.state.Scroll.OffsetX, v.state.Scroll.Offset, d.Snapshot().Focused)
			}
			// The next value ends in a literal ellipsis and fits exactly.
			literalRow, literalCol := 21, 3
			if swap {
				literalRow, literalCol = 2, 2
				v.reveal(2, g.viewport)
				analysisPaint(t, d)
			}
			previewGridClick(t, d, v, literalRow, literalCol)
			for _, hit := range d.Snapshot().Hits {
				if hit.Label == warning {
					t.Fatal("literal ellipsis was announced as a shortened preview")
				}
			}
			enter()
			panel = g.previewDetail
			if panel == nil || panel.start != 0 || strings.Join(panel.lines, "\n") != literal {
				t.Fatal("opening a shorter value retained the old text or page")
			}
			f.tab.markStale()
			analysisPaint(t, d)
			if g.previewDetail != nil || panel.open || panel.current(g) || panel.lines != nil || panel.view != nil || len(f.sent) != 0 {
				t.Fatal("stale page kept the original-value dialog alive")
			}
		})
	}
}
