package workbench

import (
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/vivaui/viva/gfx"
)

func TestScienceRChunksPress(t *testing.T) {
	for _, name := range []string{"report.Rmd", "report.qmd"} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, &testKernel{Client: core.NewClient()})
			h.open(t.TempDir())
			a := h.app
			p, d := openSyncDocumentText(t, h, a.project.root, name, scienceRAllReport)
			a.applyProjectTrust(p, false)
			label := h.shared("desktop.science.chunk.current")
			move := func(text string) {
				t.Helper()
				at := strings.Index(scienceRAllReport, text)
				d.view.SetSelection(at, at)
				h.redraw()
				h.settle()
			}
			hold := func(change func()) {
				t.Helper()
				old := h.pageHit(label)
				if old.ID.IsZero() || old.Disabled {
					t.Fatal("expected a runnable chunk")
				}
				at := center(old.Bounds)
				if err := h.driver.Press(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
					t.Fatal(err)
				}
				change()
				h.redraw()
				h.settle()
				if h.pageHit(label).ID == old.ID {
					t.Fatal("a replacement target retained the held button")
				}
				if err := h.driver.Release(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
					t.Fatal(err)
				}
				h.settleChain()
				if p.trust.asking || len(a.prompts.queue) != 0 || p.science.busy || p.science.client != nil || d.dirty() {
					t.Fatal("a changed chunk or session received the press")
				}
			}
			move("turn <-")
			hold(func() {
				move("manual <-")
				move("print(turn")
			})
			hold(func() {
				if d.usesDedicatedR() {
					d.rSessionMode = rDocumentUseCurrent
				} else {
					d.rSessionMode = rDocumentUseDedicated
				}
			})
			h.click(center(h.pageHit(label).Bounds))
			if !p.trust.asking {
				t.Fatal("fresh press did not reach project trust")
			}
		})
	}
}

func TestScienceRChunksNarrowPress(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	p, d := narrowRChunkEditor(t, h)
	insert := h.shared("desktop.science.chunk.insert")
	at := center(h.popupHit(insert))
	if err := h.driver.Press(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	d.view.SetSelection(1, 2)
	h.redraw()
	h.settleChain()
	if h.showsControl(insert) {
		t.Fatal("an earlier source menu stayed selectable")
	}
	if err := h.driver.Release(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	h.settleChain()
	if d.dirty() || p.trust.asking || p.science.busy {
		t.Fatal("the held menu edited a later selection")
	}
	h.clickLabeled(h.shared("desktop.science.chunk.more"))
	h.popupClick(insert)
	h.settleChain()
	if !d.dirty() || !d.view.Undo() || d.dirty() {
		t.Fatal("fresh insertion could not be undone")
	}
}

func TestScienceRChunksInterruptPress(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	_, d := openSyncDocumentText(t, h, h.app.project.root, "report.Rmd", scienceRAllReport)
	s := prepareScienceInterrupt(t, h)
	if s.interrupt == nil {
		t.Skip("runtime lacks process interruption")
	}
	d.rChunks = &scienceRChunks{generation: s.rGeneration, path: d.path, revision: d.view.Revision(), run: &scienceRChunkRun{op: "execute"}}
	h.redraw()
	h.settle()
	label := h.shared("desktop.science.interrupt")
	row := h.pageHit(label)
	at := center(row.Bounds)
	if err := h.driver.Press(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	s.interrupt = s.client.PrepareInterrupt(&datasession.Request{Op: "execute"})
	h.redraw()
	h.settle()
	if h.pageHit(label).ID == row.ID {
		t.Fatal("interrupt did not follow the chunk request")
	}
	if err := h.driver.Release(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if err := h.driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if s.interrupting {
		t.Fatal("interrupted another request")
	}
	h.sendClick(center(h.pageHit(label).Bounds))
	if !s.interrupting {
		t.Fatal("fresh click did not interrupt the replacement request")
	}
	s.client.Close()
	h.settle()
}
