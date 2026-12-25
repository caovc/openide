package workbench

import (
	"fmt"
	"os"
	"runtime"
	"slices"
	"strconv"
	"testing"
	"time"
	"weak"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
)

const (
	gridCycleTables = 8
	gridCycleRows   = 1_000_000
	gridCycleLimit  = 24
)

func TestScienceGridTableLifecycle(t *testing.T) {
	// Two generations exercise a same-name late reply without running R.
	checkGridTableLifecycle(t, false, 2)
}

func TestScienceGridTableLifecycleArkScale(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" || os.Getenv("OPENIDE_TEST_ARK_ADAPTER") == "" || os.Getenv("OPENIDE_TEST_ARK_SCALE") != "1" {
		t.Skip("set OPENIDE_TEST_R, OPENIDE_TEST_ARK_ADAPTER and OPENIDE_TEST_ARK_SCALE=1 for ten live Ark restarts")
	}
	checkGridTableLifecycle(t, true, 10)
}

func gridCyclePage(req datasession.Request, stamp int) *datasession.Table {
	p := &datasession.Table{
		Name: req.Name, Total: gridCycleRows, TotalColumns: 2, QueryVersion: 1, Offset: req.Offset,
		Columns: []datasession.Column{{Name: "id", Type: "integer"}, {Name: "stamp", Type: "integer"}},
	}
	for i := range gridCycleLimit {
		p.Rows = append(p.Rows, []*string{new(strconv.Itoa(req.Offset + i + 1)), new(strconv.Itoa(stamp))})
	}
	return p
}

func checkGridTableLifecycle(t *testing.T, live bool, rounds int) {
	t.Helper()
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	var pages []weak.Pointer[datasession.Table]
	var previous *datasession.Client
	for round := 1; round <= rounds; round++ {
		previous = runGridTableCycle(t, h, live, round, previous, &pages)
		if live {
			// These measurements diagnose retention. The assertions check
			// ownership directly, independent of the garbage collector.
			// Render the session after the restart to release any events
			// or draw closures left by the previous frame.
			h.redraw()
			runtime.GC()
			var mem runtime.MemStats
			runtime.ReadMemStats(&mem)
			var held []int
			for i, page := range pages {
				if page.Value() != nil {
					held = append(held, i+1)
				}
			}
			t.Logf("round %d after restart: open=%d recent=%t weak pages still live=%d/%d indices=%v heap=%d KiB goroutines=%d", round, s.openTableCount(), s.tables.recent != nil, len(held), len(pages), held, mem.HeapAlloc>>10, runtime.NumGoroutine())
		}
	}
}

func runGridTableCycle(t *testing.T, h *harness, live bool, round int, previous *datasession.Client, pages *[]weak.Pointer[datasession.Table]) *datasession.Client {
	t.Helper()
	a, p := h.app, h.app.project
	s := &p.science
	var durations []time.Duration
	ready := func() {
		t.Helper()
		if live {
			awaitStateWithin(t, h, 45*time.Second, "Ark grid response", func() bool { return !s.busy })
			if s.client == nil || !s.rStarted || s.client.ArkDirectory() == "" {
				t.Fatalf("round %d: Ark unavailable: %.400s", round, s.console)
			}
		}
		h.redraw()
	}
	start := time.Now()
	if live {
		code := fmt.Sprintf("for (k in 1:%d) assign(paste0('cycle_', k), data.frame(id=seq_len(%dL), stamp=rep.int(%dL+k,%dL)))", gridCycleTables, gridCycleRows, round*100, gridCycleRows)
		a.sendScience(p, datasession.Request{Op: "execute", Code: code})
		ready()
	} else {
		s.client = datasession.New(p.ctx, &integrations.R, p.root)
	}
	client := s.client
	if client == previous || s.tables.recent != nil || s.openTableCount() != 0 {
		t.Fatalf("round %d inherited an old session or page", round)
	}
	startup := time.Since(start)

	var tabs [gridCycleTables]*scienceTableTab
	for index := range tabs {
		stamp := round*100 + index + 1
		req := datasession.Request{Op: "table", Name: "cycle_" + strconv.Itoa(index+1), Limit: gridCycleLimit, ColumnLimit: 2}
		for _, offset := range []int{0, gridCycleRows - gridCycleLimit} {
			req.Offset = offset
			started := time.Now()
			target := tabs[index]
			if live {
				a.sendScienceTo(p, req, target)
				if !s.busy {
					t.Fatalf("round %d: read %s offset %d rejected", round, req.Name, offset)
				}
			} else if !a.showScienceTable(p, target, gridCyclePage(req, stamp), req) {
				t.Fatalf("did not show %s", req.Name)
			}
			ready()
			durations = append(durations, time.Since(started))
			tab := s.tables.recent
			if tab == nil || tab.page == nil || target != nil && target != tab || tab.grid.page != tab.page || tab.grid.stale ||
				p.selectedScienceTable(p.docs.group) != tab || s.openTableCount() != index+1 || tab.page.Total != gridCycleRows ||
				tab.page.Offset != offset || len(tab.page.Rows) != gridCycleLimit || tab.page.Name != req.Name {
				t.Fatalf("round %d: wrong page for %s offset %d: %.400s", round, req.Name, offset, s.console)
			}
			for _, row := range []int{0, gridCycleLimit - 1} {
				id, value := tab.grid.raw(row, 1), tab.grid.raw(row, 2)
				if id == nil || value == nil || *id != strconv.Itoa(offset+row+1) || *value != strconv.Itoa(stamp) {
					t.Fatalf("round %d: wrong owner or source row for %s at %d", round, req.Name, offset+row)
				}
			}
			tabs[index] = tab
			*pages = append(*pages, weak.Make(tab.page))
			if previous != nil && index == 0 && offset == 0 {
				before := tab.page
				// Old clients can post an unaddressed result after a restart.
				// The name and dimensions alone must not identify this table.
				a.deliverScienceResult(p, previous, req, datasession.Response{OK: true, Table: gridCyclePage(req, stamp-100)}, nil, nil)
				if tab.page != before || s.client != client || s.tables.recent != tab || tab.grid.stale {
					t.Fatal("late reply replaced the new session's same-named table")
				}
			}
		}
	}

	// Close the issuing editor before accepting its reply. The first table
	// still accepts local input even when a kernel request is outstanding.
	first, last := tabs[0], tabs[len(tabs)-1]
	req := last.request
	req.Offset = 0
	if live {
		a.sendScienceTo(p, req, last)
	} else {
		s.busy = true
	}
	if !s.busy {
		t.Fatal("expected a pending read")
	}
	started := time.Now()
	a.closeScienceTable(p, last)
	if !a.selectScienceTable(p, first) {
		t.Fatal("could not select a surviving table")
	}
	a.invalidator.Invalidate()
	if err := h.driver.Pump(); err != nil {
		t.Fatal(err)
	}
	h.sendNamed(h.shared("desktop.science.grid.find.toggle"))
	h.typeText("1000000")
	input := time.Since(started)
	if !live {
		if a.showScienceTable(p, last, gridCyclePage(req, round*100+gridCycleTables), req) {
			t.Fatal("closed editor accepted its late reply")
		}
		s.busy = false
	}
	ready()
	if s.openTableCount() != gridCycleTables-1 || s.editorTable(last.member) != nil || p.selectedScienceTable(p.docs.group) != first ||
		!first.grid.find.open || first.grid.find.field.Text() != "1000000" || first.page.Offset != gridCycleRows-gridCycleLimit {
		t.Fatalf("round %d: a late read reopened the closed table, stole focus or discarded input", round)
	}
	h.key(gfx.KeyEscape)
	for i := len(tabs) - 2; i >= 0; i-- {
		a.closeScienceTable(p, tabs[i])
	}
	if s.openTableCount() != 0 || s.tables.recent != first || p.scienceTableOpen() {
		t.Fatal("only the last closed table should be reopenable")
	}
	a.openScienceTable(p)
	h.redraw()
	if s.openTableCount() != 1 || p.selectedScienceTable(p.docs.group) != first || first.grid.find.open || first.grid.page != first.page {
		t.Fatal("reopen lost its accepted page or restored a dismissed search")
	}

	restart := time.Now()
	a.restartActiveRSession(p, nil)
	h.settleChain()
	a.openScienceTable(p)
	if s.client != nil || s.busy || s.tables.recent != nil || s.openTableCount() != 0 || client.ArtifactContext().Err() == nil {
		t.Fatal("restart retained an old client or table")
	}
	for _, tab := range tabs {
		if p.terms.bench.GroupOf(tab.member) != nil || s.editorTable(tab.member) != nil {
			t.Fatalf("restart left editor %q", tab.member)
		}
	}
	if live {
		slices.Sort(durations)
		t.Logf("round %d: startup and fixtures=%s reads=%d median=%s max=%s close, switch and type=%s restart=%s", round, startup, len(durations), durations[len(durations)/2], durations[len(durations)-1], input, time.Since(restart))
	}
	return client
}
