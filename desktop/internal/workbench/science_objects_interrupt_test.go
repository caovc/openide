package workbench

import (
	"context"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestScienceObjectFindInterruptedPages(t *testing.T) {
	for _, recursive := range []bool{false, true} {
		t.Run("recursive="+strconv.FormatBool(recursive), func(t *testing.T) {
			s := &scienceState{}
			v := prepareScienceRecursiveScope(t, s)
			if recursive {
				req := scienceRecursiveRequest(t, s)
				if !v.acceptObjectFind(req, scienceRecursiveResults(req, 52)) {
					t.Fatal("missing first page")
				}
				v.sync(s.objects, false)
			} else {
				showScienceFindPage(t, s, 0)
			}
			selection, first, rows, total := v.selected, v.descendants, slices.Clone(v.rows), v.findMatched
			req, ok := v.objectFindPage(false, scienceObjectPage)
			if !ok || !v.acceptObjectFind(req, datasession.Response{Interrupted: true}) {
				t.Fatal("second page did not stop")
			}
			v.sync(s.objects, false)
			if v.findStopped != req.FindToken || v.findToken != 0 || v.selected != selection ||
				v.descendants != first || v.findOffset != 0 || v.findMatched != total ||
				!slices.EqualFunc(rows, v.rows, func(a, b scienceObjectRow) bool { return a.key == b.key && a.item == b.item }) {
				t.Fatal("interruption changed the accepted page or selection")
			}
			if _, again := v.objectFindRequest(false); again {
				t.Fatal("paint resubmitted the stopped search")
			}
			if _, again := v.retryObjectFind(req.FindToken, true); again {
				t.Fatal("busy R session accepted a retry")
			}
			retry, ok := v.retryObjectFind(req.FindToken, false)
			if !ok || retry.Offset != scienceObjectPage || retry.FindToken == req.FindToken || retry.Recursive != recursive ||
				!slices.Equal(retry.ObjectPath, req.ObjectPath) || retry.Query != req.Query || retry.ObjectKey != req.ObjectKey {
				t.Fatalf("retry changed branch or query: %+v", retry)
			}
			if _, again := v.retryObjectFind(req.FindToken, false); again || v.acceptObjectFind(req, datasession.Response{Interrupted: true}) {
				t.Fatal("late click or response interrupted the retry")
			}
			result := scienceRecursiveResults(retry, 52)
			if !recursive {
				result.ObjectFind = &datasession.ObjectFind{ChildCount: 120, Matched: 120, More: true, Matches: scienceFindReadings(50)}
			}
			if !v.acceptObjectFind(retry, result) || v.findOffset != scienceObjectPage || v.findStopped != 0 {
				t.Fatal("retry did not advance to the requested page")
			}
		})
	}
}

func TestScienceObjectFindParkedInterrupt(t *testing.T) {
	a := &App{project: &project{}}
	p := a.project
	s := &p.science
	v := prepareScienceRecursiveScope(t, s)
	req := scienceRecursiveRequest(t, s)
	away := &rSessionAway{busy: true, client: &datasession.Client{}, catalog: *v, console: "still here"}
	s.rSessions = []rSessionRecord{{away: away}}
	s.busy = true
	a.finishParkedRSession(p, away.client, req, datasession.Response{Interrupted: true, Error: "interrupt"}, nil, nil)
	if away.busy || away.catalog.findStopped != req.FindToken || away.console != "still here" ||
		!s.busy || v.findToken != req.FindToken || v.findStopped != 0 {
		t.Fatal("parked interruption changed the active session or wrote to the console")
	}
	away.catalog.query.SetText("other")
	if _, ok := away.catalog.retryObjectFind(req.FindToken, false); ok {
		t.Fatal("retried a changed query")
	}
	away.catalog.sync(s.objects, false)
	if away.catalog.findStopped != 0 {
		t.Fatal("stopped state followed a changed query")
	}
}

func TestScienceObjectFindStoppedNarrow(t *testing.T) {
	for _, lang := range []i18n.Language{i18n.English, i18n.Chinese} {
		t.Run(lang.Code(), func(t *testing.T) {
			a, page := scienceCatalogPage(lang, lang == i18n.Chinese, shellPanelMin, itemScienceVariables)
			s := &a.project.science
			v := prepareScienceRecursiveScope(t, s)
			req := scienceRecursiveRequest(t, s)
			if !v.acceptObjectFind(req, datasession.Response{Interrupted: true}) {
				t.Fatal("ignored interruption")
			}
			driver, err := app.NewDriver(ui.Configure(page, app.Config{Width: 880, Height: 480}), nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(driver.Close)
			if err := driver.Pump(); err != nil {
				t.Fatal(err)
			}
			f := scienceCatalogFrame{t, page, driver, driver.Snapshot(), lang}
			f.text(i18n.Shared(lang, "desktop.science.objects.findStopped"))
			retry := f.buttons("desktop.science.objects.findRetry", 1)
			if retry.X < 0 || retry.Right() > shellPanelMin || retry.Width != shellHideSize {
				t.Fatalf("retry outside the panel: %+v", retry)
			}
		})
	}
}

func TestScienceObjectFindInterruptArk(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" || os.Getenv("OPENIDE_TEST_ARK_ADAPTER") == "" {
		t.Skip("set OPENIDE_TEST_R and OPENIDE_TEST_ARK_ADAPTER")
	}
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	a.sendScience(p, datasession.Request{Op: "execute", Code: `wide <- setNames(rep(list(101L), 100000L), rep("hit", 100000L))
original_pid <- Sys.getpid()`})
	h.settleChain()
	a.openToolWindow(itemScienceVariables)
	h.redraw()
	v := &s.panels.objects
	index := slices.IndexFunc(v.indices, func(i int) bool { return v.rows[i].root == "wide" })
	if index < 0 {
		t.Fatal("missing list")
	}
	h.click(center(h.hit(v.tree.DisclosureID(index))))
	h.click(center(h.hit(v.tree.RowID(index))))
	h.clickLabeled(h.shared("desktop.science.panels.variables"))
	client, console := s.client, s.console
	h.typeText("absent")
	ready := func() bool {
		_, shown := h.findPageHit(h.shared("desktop.science.objects.findStop"))
		return shown && s.busy && v.findToken != 0 && v.findInterrupt != nil && s.interrupt == v.findInterrupt && !s.interrupting
	}
	awaitStateWithin(t, h, 10*time.Second, "active R search", ready)
	first, handle := v.findToken, v.findInterrupt
	h.clickShared("desktop.science.objects.findStop")
	if s.busy || v.findStopped != first || v.findToken != 0 || v.findInterrupt != nil || v.query.Text() != "absent" || s.console != console {
		t.Fatalf("search did not stay stopped: busy=%v token=%d stopped=%d", s.busy, v.findToken, v.findStopped)
	}
	h.sendClick(center(h.pageHit(h.shared("desktop.science.objects.findRetry")).Bounds))
	awaitStateWithin(t, h, 10*time.Second, "retry search", ready)
	if v.findToken == first || v.findInterrupt == handle {
		t.Fatal("reused old request")
	}
	a.interruptScience(p, handle, surfaceButton)
	if s.interrupting {
		t.Fatal("old stop crossed into the retry")
	}
	// Supersede the slow scan without clicking Stop again. This search
	// matches every field name, so R can return immediately.
	v.query.SetText("hit")
	a.invalidator.Invalidate()
	awaitStateWithin(t, h, 25*time.Second, "replace obsolete object search", func() bool { return !s.busy && v.findMatched == 100000 })
	if v.findStopped != 0 || v.findToken != 0 || v.findInterrupt != nil || s.client != client || s.console != console {
		t.Fatal("new query retained old interruption or changed the console")
	}
	a.sendScience(p, datasession.Request{Op: "execute", Code: `stopifnot(original_pid == Sys.getpid()); print(42L)`})
	h.settleChain()
	if !strings.Contains(s.console, "[1] 42") || s.client != client {
		t.Fatal("console lost its session")
	}
}

func TestScienceObjectFindStopDoesNotCrossRequests(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	a.openToolWindow(itemScienceVariables)
	v := prepareScienceRecursiveScope(t, s)
	req := scienceRecursiveRequest(t, s)
	s.client = datasession.NewWithArk(p.ctx, p.root, "", func(context.Context) (string, error) { return "", context.Canceled })
	t.Cleanup(s.client.Close)
	s.busy = true
	s.interrupt, s.interruptSerial = s.client.PrepareInterrupt(&req), 1
	if s.interrupt == nil {
		t.Fatal("missing interrupt handle")
	}
	v.findInterrupt = s.interrupt
	h.redraw()
	for _, key := range []string{"desktop.science.objects.findStop", "desktop.science.interrupt"} {
		label := h.shared(key)
		at := center(h.pageHit(label).Bounds)
		if err := h.driver.Press(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
			t.Fatal(err)
		}
		if err := h.driver.Pump(); err != nil {
			t.Fatal(err)
		}
		if !v.acceptObjectFind(req, datasession.Response{Interrupted: true}) {
			t.Fatal("missing accepted stop")
		}
		retry, ok := v.retryObjectFind(req.FindToken, false)
		if !ok {
			t.Fatal("retry refused")
		}
		req = retry
		// Both controls are at the same coordinates but now belong to
		// a different request, even in the same interpreter.
		s.interruptSerial++
		s.interrupt = s.client.PrepareInterrupt(&req)
		if s.interrupt == nil {
			t.Fatal("missing retry handle")
		}
		v.findInterrupt = s.interrupt
		h.redraw()
		if err := h.driver.Release(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
			t.Fatal(err)
		}
		if err := h.driver.Pump(); err != nil {
			t.Fatal(err)
		}
		if s.interrupting || !s.busy || v.findToken != req.FindToken {
			t.Fatalf("release interrupted newer search through %s", label)
		}
	}
}

func TestScienceObjectFindPagePressDoesNotCrossAnswers(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	p.trust.codeAllowed.Store(false)
	a.openToolWindow(itemScienceVariables)
	v := prepareScienceRecursiveScope(t, s)
	req := scienceRecursiveRequest(t, s)
	if !v.acceptObjectFind(req, scienceRecursiveResults(req, 120)) {
		t.Fatal("missing first page")
	}
	for _, changeSession := range []bool{false, true} {
		h.redraw()
		label := h.shared("desktop.science.objects.findNext")
		at := center(h.pageHit(label).Bounds)
		if err := h.driver.Press(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
			t.Fatal(err)
		}
		if err := h.driver.Pump(); err != nil {
			t.Fatal(err)
		}
		if changeSession {
			s.rGeneration++
		} else {
			v.resetObjectFind()
			v.sync(s.objects, false)
			other, ok := v.objectFindRequest(false)
			if !ok || other.FindToken == req.FindToken || !v.acceptObjectFind(other, scienceRecursiveResults(other, 120)) {
				t.Fatal("could not repeat the same search")
			}
		}
		h.redraw()
		if center(h.pageHit(label).Bounds) != at {
			t.Fatal("test did not place the new action at the original coordinates")
		}
		if err := h.driver.Release(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
			t.Fatal(err)
		}
		if err := h.driver.Pump(); err != nil {
			t.Fatal(err)
		}
		if v.findToken != 0 || v.findOffset != 0 || s.client != nil || s.busy || p.trust.asking {
			t.Fatalf("old press requested another page after session change=%v", changeSession)
		}
	}
}
