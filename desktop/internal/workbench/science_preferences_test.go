package workbench

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/scienceprefs"
	"github.com/caovc/openide/desktop/internal/store"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
)

func TestSciencePreferencesCrossWindowSave(t *testing.T) {
	first := newHarness(t, &testKernel{Client: core.NewClient()})
	second := newHarnessWithOptions(t, Options{Kernel: &testKernel{Client: core.NewClient()}, Store: first.store})
	other := newHarness(t, &testKernel{Client: core.NewClient()})
	want := scienceprefs.Preferences{
		CRANMirror:     "https://mirror.example.org/CRAN",
		RRepositories:  "https://other.example.org/R\nhttps://third.example.org",
		Rscript:        filepath.Join(t.TempDir(), "Rscript"),
		AirExecutable:  filepath.Join(t.TempDir(), "air"),
		SASExecutable:  filepath.Join(t.TempDir(), "OpenIDE.Sas.exe"),
		KeepSASConsole: true, DisableRConsoleSuggestions: true, DisableRAutoStart: true,
	}
	// Both windows change distinct fields before either drains a publication.
	first.app.setSciencePreferences(scienceprefs.Preferences{}, scienceprefs.Preferences{Rscript: want.Rscript, AirExecutable: want.AirExecutable, CRANMirror: want.CRANMirror, DisableRConsoleSuggestions: true})
	second.app.setSciencePreferences(scienceprefs.Preferences{}, scienceprefs.Preferences{
		SASExecutable: want.SASExecutable, RRepositories: want.RRepositories, KeepSASConsole: true, DisableRAutoStart: true,
	})
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := first.app.queueSettingsSave().wait(ctx); err != nil {
		t.Fatal(err)
	}
	first.app.drain()
	second.app.drain()
	other.app.drain()
	if first.app.settings.Science != want || second.app.settings.Science != want || other.app.settings.Science != (scienceprefs.Preferences{}) {
		t.Fatal("changes must reach just the windows sharing the store")
	}
	var saved settings
	if found, err := first.store.Load(settingsFile, &saved); err != nil || !found || saved.Science != want {
		t.Fatalf("lost a setting: %+v, %v", saved.Science, err)
	}
	if first.app.scienceLauncher(&integrations.R) != want.Rscript || first.app.scienceLauncher(&integrations.SAS) != want.SASExecutable {
		t.Fatal("launcher selection crossed runtimes")
	}
}

func TestSciencePreferencesPreserveIndependentProcessEdits(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.settleChain()
	external := store.At(h.store.Dir())
	// An external writer changes R. The current view has not reloaded yet.
	launcher := filepath.Join(t.TempDir(), "Rscript")
	if err := external.Save(settingsFile, settings{Science: scienceprefs.Preferences{Rscript: launcher}}); err != nil {
		t.Fatal(err)
	}
	h.app.setSciencePreferences(scienceprefs.Preferences{}, scienceprefs.Preferences{KeepSASConsole: true})
	h.settleChain()
	var saved settings
	if _, err := external.Load(settingsFile, &saved); err != nil || !saved.Science.KeepSASConsole || saved.Science.Rscript != launcher {
		t.Fatalf("the SAS edit overwrote an independent R edit: %+v, %v", saved.Science, err)
	}
	h.await("launcher change", func() bool { return h.app.settings.Science.Rscript == launcher })
	h.app.setSciencePreferences(h.app.settings.Science, scienceprefs.Preferences{})
	h.settleChain()
	var reset settings
	if _, err := external.Load(settingsFile, &reset); err != nil || reset.Science != (scienceprefs.Preferences{}) {
		t.Fatalf("returning to defaults lost empty edits: %+v %v", reset.Science, err)
	}
}

func TestSciencePreferencesQueuedEditPreservesLauncher(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	a := h.app
	// A settings window took this snapshot before another window chose Rscript.
	before := a.settings.Science
	other := scienceprefs.Preferences{Rscript: filepath.Join(t.TempDir(), "Rscript")}
	a.setSciencePreferences(before, other)
	a.settingsWindowOptions().SetScience(before, scienceprefs.Preferences{KeepSASConsole: true})
	h.settleChain()
	if a.settings.Science.Rscript != other.Rscript || !a.settings.Science.KeepSASConsole {
		t.Fatal("the delayed SAS toggle must not undo an R launcher change")
	}
}

func TestSciencePreferencesEditsDuringSave(t *testing.T) {
	for _, tc := range []struct {
		name                       string
		editR, restoreR, failFirst bool
	}{
		{name: "different field"},
		{name: "same field", editR: true},
		{name: "same field back to first value", editR: true, restoreR: true},
		{name: "failed batch retries its edits", failFirst: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, &testKernel{Client: core.NewClient()})
			h.settleChain()
			a := h.app
			first := scienceprefs.Preferences{
				Rscript: "A", SASExecutable: "original", DisableRConsoleSuggestions: true, DisableRAutoStart: true,
			}
			external := scienceprefs.Preferences{Rscript: "B", SASExecutable: "external"}
			want := external
			if tc.failFirst {
				want = first
			}

			// The first batch has already captured its edits and owns the file lock.
			started, release := make(chan struct{}), make(chan struct{})
			resume := sync.OnceFunc(func() { close(release) })
			defer resume()
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			a.settingsDiskWriter = func(disk *store.Store, next settings) (string, error) {
				close(started)
				select {
				case <-release:
				case <-ctx.Done():
					return "", ctx.Err()
				}
				if tc.failFirst {
					return "", os.ErrPermission
				}
				return disk.SaveWithBackup(settingsFile, next)
			}
			a.setSciencePreferences(a.settings.Science, first)
			awaitSettingsSave(t, started, "first science save")
			a.settingsDiskWriter = nil
			second := first
			if tc.editR {
				second.Rscript = "C"
				want.Rscript = "C"
			} else {
				second.KeepSASConsole = true
				want.KeepSASConsole = true
			}
			a.setSciencePreferences(first, second)
			if tc.restoreR {
				a.setSciencePreferences(second, first)
				want.Rscript = first.Rscript
			}

			// The worker releases the OS lock before acknowledging the write.
			// Hold that acknowledgement until an independent writer has acquired
			// the same OS lock and changed the file between the two local batches.
			func() {
				state := a.settingsSaveState()
				state.Lock()
				defer state.Unlock()
				resume()
				unlock, err := lockSettingsFile(h.store.Dir())
				if err != nil {
					t.Fatal(err)
				}
				defer func() {
					if err := unlock(); err != nil {
						t.Error(err)
					}
				}()
				disk := store.At(h.store.Dir())
				var current settings
				if _, err := disk.Load(settingsFile, &current); err != nil {
					t.Fatal(err)
				}
				if !tc.failFirst && current.Science != first {
					t.Fatalf("first write included a newer edit: %+v", current.Science)
				}
				current.Science = external
				if err := disk.Save(settingsFile, current); err != nil {
					t.Fatal(err)
				}
			}()
			h.settleChain()
			var saved settings
			if ok, err := store.At(h.store.Dir()).Load(settingsFile, &saved); err != nil || !ok || saved.Science != want {
				t.Fatalf("second write saved %+v, want %+v (found=%v, err=%v)", saved.Science, want, ok, err)
			}
		})
	}
}

func TestSciencePreferencesRManualCompletion(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	s.objects = []datasession.Object{{Name: "flowers"}}
	h.typeText("fl")
	h.popupHit("flowers")
	h.app.settingsWindowOptions().SetScience(scienceprefs.Preferences{}, scienceprefs.Preferences{DisableRConsoleSuggestions: true})
	h.settleChain()
	h.typeText("o")
	if s.panels.suggestions.open || s.panels.prompt.Text() != "flo" {
		t.Fatal("automatic popup or draft change after disabling automatic suggestions")
	}
	if err := h.driver.Key(gfx.KeySpace, gfx.ModifierControl); err != nil {
		t.Fatal(err)
	}
	h.popupHit("flowers")
	h.key(gfx.KeyTab)
	if s.panels.prompt.Text() != "flowers" || s.client != nil {
		t.Fatal("manual completion must still insert without executing")
	}
}

func TestSciencePreferencesKeepSASConsole(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	seedSASLibrary(&p.science)
	a.ensureScienceLayout(p)
	a.openToolWindow(itemScience)
	a.setSciencePreferences(scienceprefs.Preferences{}, scienceprefs.Preferences{KeepSASConsole: true})
	for i, reply := range []datasession.Response{
		{OK: true, Output: "listing"},
		{OK: true, Widget: scienceWidgetFixture(t, t.TempDir(), "report")},
		{Error: "syntax", Log: "ERROR 180-322"},
	} {
		a.receiveScience(p, datasession.Request{Op: "execute", Code: "proc print; run;"}, reply, nil)
		if !a.chrome.isOpen(catalogIndex[itemScience]) || len(p.science.sasResults.items) != i+1 {
			t.Fatal("SAS report routing changed the console or lost history")
		}
	}
	if !strings.Contains(p.science.console, "syntax") {
		t.Fatal("staying in the console must not hide errors")
	}
}

func TestSciencePreferencesLauncherOnRestart(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 runs an actual local R session")
	}
	h, s := scienceConsoleHarness(t)
	p, a := h.app.project, h.app
	t.Cleanup(func() { a.closeScience(p) })
	cmd := datasession.Request{Op: "execute", Code: "x <- 21"}
	a.sendScience(p, cmd)
	h.settleChain()
	client := s.client
	absent := filepath.Join(t.TempDir(), "missing Rscript")
	a.setSciencePreferences(scienceprefs.Preferences{}, scienceprefs.Preferences{Rscript: absent, DisableRAutoStart: true})
	cmd.Code = "print(2 * x)"
	a.sendScience(p, cmd)
	h.settleChain()
	if client == nil || client != s.client || !strings.Contains(s.console, "[1] 42") {
		t.Fatal("changing launchers or disabling automatic startup must keep the current session running")
	}
	a.closeScience(p)
	a.sendScience(p, cmd)
	h.settleChain()
	if s.client != nil || !strings.Contains(s.console, absent) {
		t.Fatalf("invalid explicit path must be reported without fallback: %s", s.console)
	}
}

func TestScienceRunSwitchRechecksSelectionBeforeStopping(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a := h.app
	p, d := openSyncDocumentText(t, h, a.project.root, "analysis.R", "x <- 42\nprint(x)\n")
	// The SAS provider is a fixture. Neither command should start a process.
	client := datasession.New(p.ctx, &integrations.SAS, p.root)
	t.Cleanup(client.Close)
	p.science.provider, p.science.client = &integrations.SAS, client
	d.view.SetSelection(0, 7)
	a.runScience(p, d, false)
	if len(a.prompts.queue) != 1 {
		t.Fatal("switching to the R script must first confirm stopping SAS")
	}
	d.view.SetSelection(8, 16)
	yes := 1
	a.answerPrompt(&yes)
	if p.science.client != client || p.science.busy || p.science.active() != &integrations.SAS {
		t.Fatal("a stale confirmation stopped the previous session or ran the old selection")
	}
}
