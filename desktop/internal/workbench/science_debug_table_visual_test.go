//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"
)

func TestVisualScienceDebugRTable(t *testing.T) {
	h, window := scienceArkHarness(t, false)
	a, p := h.app, h.app.project
	d := &p.debug
	a.ensureScienceLayout(p)
	doc := openAgentContextFile(t, h, "local-data.R", `samples <- data.frame(id = 99L)
inspect <- function() {
  samples <- data.frame(id=1:67, site=rep(c("上海", "西安", "深圳"), length.out=67),
                        group=factor(rep(c("A","B"),length.out=67)), day=as.Date("2026-01-01")+0:66,
                        score=c(NA_real_,seq(1.25,66.25)), valid=rep(c(TRUE,FALSE),length.out=67))
  attr(samples$id,"label") <- "受试者编号"
  attr(samples$site,"label") <- "研究中心"
  row.names(samples) <- sprintf("case-%03d",1:67)
  samples$when <- as.POSIXct("2026-01-01 03:30:00", tz="UTC") + 0:66 + 0.25
  attr(samples$when, "tzone") <- "Asia/Shanghai"
  samples[paste0("x",8:13)] <- list(seq_len(67))
  bytes <- matrix(as.raw(1:2), 1L, 2L)
  browser()
  stopifnot(samples$id[1] == 1L)
}
inspect()
cat("global=", samples$id, "\n", sep="")
`)
	wait := func(what string, ready func() bool) {
		t.Helper()
		awaitStateWithin(t, h, 45*time.Second, what, func() bool {
			if d.failure != "" {
				t.Fatalf("%s: %s", what, d.failure)
			}
			if table := d.vars.table; table != nil && table.failure != nil {
				t.Fatalf("%s: %v", what, table.failure)
			}
			return ready()
		})
	}
	wait("the script in Ark", func() bool { server, ok := a.semanticServer(doc); return ok && server.isReady() && doc.sync.opened })
	if !a.debugScienceFile(p, doc) {
		t.Fatal("R debug launch failed")
	}
	wait("the paused watch field", func() bool { return d.hasLocalFrame() && h.showsControl(debugEvaluateLabel(a)) })
	d.watch.input = "draft"
	click := func(label string) {
		t.Helper()
		wait("the action "+label, func() bool { return h.showsControl(label) })
		target := center(h.popupHit(label))
		if err := h.driver.Click(target.X, target.Y); err != nil {
			t.Fatal(err)
		}
	}
	openTable := func(name string) {
		t.Helper()
		var binding *debugVarNode
		wait(name+" in paused locals", func() bool {
			if !d.hasLocalFrame() || d.vars.source != nil {
				return false
			}
			for _, n := range d.localBindings {
				if n.name == name && h.showsControl(debugVariableLabel(n)) {
					binding = n
					return true
				}
			}
			return false
		})
		// The suspended debugger still has an event reader. Wait for UI
		// changes, never for the whole project to stop receiving events.
		at := center(h.pageHit(debugVariableLabel(binding)).Bounds)
		if err := h.driver.ClickButton(at.X, at.Y, gfx.PointerButtonSecondary); err != nil {
			t.Fatal(err)
		}

		click(h.shared("desktop.science.debug.table.action"))
	}
	waitPage := func(row, column int) {
		t.Helper()
		wait("a complete paused table window", func() bool {
			table := d.vars.table
			return table != nil && table.pending == "" && table.grid.page != nil && table.grid.page.Offset == row &&
				table.grid.page.ColumnOffset == column && h.shows(table.title)
		})
	}
	openTable("bytes")
	waitPage(0, 0)
	raw := d.vars.table.grid.page
	if raw.Total != 1 || raw.TotalColumns != 2 || raw.Columns[0].Type != "raw" ||
		*raw.Rows[0][0] != "01" || *raw.Rows[0][1] != "02" {
		t.Fatal("lost raw matrix dimensions or byte values")
	}
	h.key(gfx.KeyEscape)
	wait("the table dialog to close", func() bool { return d.vars.table == nil })
	openTable("samples")
	waitPage(0, 0)
	table := d.vars.table
	first := table.grid.page
	if *first.Rows[0][0] != "1" || first.Total != 67 || first.TotalColumns != 13 || first.RowNames[0] != "case-001" ||
		first.Columns[0].Label != "受试者编号" || first.Columns[2].Type != "factor" || first.Rows[0][4] != nil ||
		!strings.Contains(table.title, "inspect") || !strings.Contains(table.title, "samples") {
		t.Fatal("did not show local data")
	}
	if hint := gridTimeZoneHint(a.language(), first.Columns[6]); !strings.Contains(hint, "UTC") ||
		*first.Rows[0][6] != "2026-01-01 03:30:00.250000 UTC" || gridTimeZoneHint(a.language(), first.Columns[3]) != "" {
		t.Fatalf("wrong timestamp or calendar date zone: %q, %+v", hint, first.Columns)
	}
	wait("the full width read-only footer", func() bool {
		return h.shows(h.shared("desktop.science.debug.table.scope"))
	})
	// The local dialog shares display actions with ordinary tables, while
	// every operation must stay inside the captured page.
	g := &table.grid
	actions := h.shared("desktop.files.viewOptions")
	click(actions)
	wait("display actions in the local table", func() bool { return g.actionsOpen && h.showsControl(h.shared("desktop.scienceGrid.fit")) })
	if h.showsControl(h.shared("desktop.scienceGrid.exportCSV")) || h.showsControl(h.shared("desktop.science.result.export")) {
		t.Fatal("a frame offered an editor-only export")
	}
	click(h.shared("desktop.science.grid.showRowNames"))
	wait("row names hidden", func() bool { return g.hideRowNames })
	click(h.shared("desktop.scienceGrid.spacious"))
	wait("relaxed line spacing", func() bool { return g.wideRows })
	click(h.shared("desktop.science.grid.headers"))
	click(h.shared("desktop.science.grid.headerLabels"))
	wait("the frame column label", func() bool {
		name, extra := g.headerText(1)
		return !g.actionsOpen && name == "受试者编号" && extra == ""
	})
	click(actions)
	click(h.shared("desktop.science.grid.showRowNames"))
	wait("the original case labels", func() bool { return !g.hideRowNames })
	click(h.shared("desktop.scienceGrid.fit"))
	wait("the fitted preview", func() bool { return !g.actionsOpen && g.measured })
	click(actions)
	click(h.shared("desktop.science.grid.selectPage"))
	wait("the loaded local rows", func() bool { return !g.actionsOpen && g.selected.Len() == len(first.Rows) })
	if g.page != first || table.pending != "" || p.science.client != nil || d.watch.input != "draft" {
		t.Fatal("a display change read another table or submitted a command")
	}
	cell, visible := table.grid.cellRect(0, 1)
	if !visible {
		t.Fatal("first table cell is hidden")
	}
	point := center(cell)
	if err := h.driver.Click(point.X, point.Y); err != nil {
		t.Fatal(err)
	}
	wait("the first value selected", func() bool { return table.grid.currentRow() == 0 && table.grid.active == 1 })
	if _, err := h.driver.ShortcutChord(primaryModifier(), 'a'); err != nil {
		t.Fatal(err)
	}
	wait("the modal Select All shortcut", func() bool { return table.grid.selected.Len() == len(first.Rows) && table.grid.cells.anchorColumn == 0 })
	if err := h.driver.Click(point.X, point.Y); err != nil {
		t.Fatal(err)
	}
	wait("the original cell after Select All", func() bool {
		return table.grid.currentRow() == 0 && table.grid.active == 1 && table.grid.selected.Len() == 1
	})
	if err := h.driver.Key(gfx.KeyRight, 0); err != nil {
		t.Fatal(err)
	}
	wait("the adjacent cell in the modal grid", func() bool { return table.grid.active == 2 })
	if err := h.driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	wait("the selected value in the inspector", func() bool { return table.grid.inspecting && table.detailValue == "上海" })
	click(h.shared("desktop.science.debug.table.details"))
	wait("the table after closing the inspector", func() bool { return !table.grid.inspecting })
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-debug-table.png")); err != nil {
			t.Fatal(err)
		}
	}
	click(h.shared("desktop.scienceGrid.nextRows"))
	waitPage(50, 0)
	if table.grid.headerMode() != gridHeaderLabels || !table.grid.wideRows || table.grid.hideRowNames {
		t.Fatal("the next frame page lost its display options")
	}
	click(h.shared("desktop.scienceGrid.nextColumns"))
	waitPage(50, 12)
	last := table.grid.page
	if last.Columns[0].Name != "x13" || *last.Rows[16][0] != "67" || last.RowNames[16] != "case-067" ||
		len(d.watch.entries) != 0 || d.watch.input != "draft" || d.watch.evaluated != nil || p.science.client != nil {
		t.Fatalf("paging changed the preview or watch. column=%s last=%v name=%q entries=%d draft=%q evaluated=%t client=%t", last.Columns[0].Name, *last.Rows[16][0], last.RowNames[16], len(d.watch.entries), d.watch.input, d.watch.evaluated != nil, p.science.client != nil)
	}
	a.continueDebug(p)
	wait("retiring the preview on resume", func() bool { return d.activeSession() == nil && d.vars.table == nil })
	if table.open || !strings.Contains(strings.Join(d.output, ""), "global=99") || p.science.client != nil {
		t.Fatal("resuming used the wrong binding")
	}
}
