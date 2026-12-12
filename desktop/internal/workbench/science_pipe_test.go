package workbench

import (
	"context"
	"testing"
	"time"

	"github.com/1lck/Lithe-IDEA/desktop/internal/core"
	"github.com/1lck/Lithe-IDEA/desktop/internal/store"
	"github.com/caovc/openide/integrations"
)

func TestSciencePipeMenuAndPersistence(t *testing.T) {
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(scienceLayoutProject(t))
	a, p := h.app, h.app.project
	p.scienceLayout.expanded = itemScience
	p.science.panels.prompt.SetText("mtcars")
	a.selectScienceTool(p, itemScience)
	a.invalidator.Invalidate()
	h.settleChain()
	if a.sciencePipeOperator() != "|>" {
		t.Fatal("a new user must get the native R pipe")
	}
	open := func() { h.clickNamed(h.shared("desktop.science.panelOptions")) }
	open()
	h.popupClick(h.shared("desktop.science.pipe.label"))
	h.popupClick(h.shared("desktop.science.pipe.magrittr"))
	h.settleChain()
	if a.sciencePipeOperator() != "%>%" || p.science.panels.prompt.Text() != "mtcars" || p.science.client != nil {
		t.Fatal("changing the operator altered the draft, started a session or did not take effect")
	}
	var initial settings
	if found, err := h.store.Load(settingsFile, &initial); err != nil || !found || !initial.UseMagrittrPipe {
		t.Fatalf("the selected pipe was not saved: found %t, err %v", found, err)
	}
	reloaded := newHarnessWithOptions(t, Options{Kernel: &testKernel{Client: core.NewClient()}, Store: h.store})
	if reloaded.app.sciencePipeOperator() != "%>%" {
		t.Fatal("a new window did not read the saved pipe")
	}
	a.settingsWindowOptions().SetUseMagrittrPipe(false)
	h.settleChain()
	var saved settings
	if found, err := h.store.Load(settingsFile, &saved); err != nil || !found || saved.UseMagrittrPipe || a.sciencePipeOperator() != "|>" {
		t.Fatalf("settings did not restore the native pipe: found %t, err %v", found, err)
	}
	a.changeScience(p, &integrations.SAS, nil)
	a.invalidator.Invalidate()
	h.settleChain()
	open()
	if _, ok := h.findPageHit(h.shared("desktop.science.pipe.label")); ok {
		t.Fatal("SAS console offers an R pipe preference")
	}
}

func TestSciencePipeAcrossWindows(t *testing.T) {
	first := newHarness(t, &testKernel{Client: core.NewClient()})
	second := newHarnessWithOptions(t, Options{Kernel: &testKernel{Client: core.NewClient()}, Store: first.store})
	other := newHarness(t, &testKernel{Client: core.NewClient()})
	first.app.setUseMagrittrPipe(true)
	// Save another preference before the second window processes its wake.
	second.app.settings.HideProjectColors = true
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := second.app.queueSettingsSave().wait(ctx); err != nil {
		t.Fatal(err)
	}
	second.app.drain()
	other.app.drain()
	var saved settings
	if found, err := first.store.Load(settingsFile, &saved); err != nil || !found || !saved.UseMagrittrPipe || !saved.HideProjectColors {
		t.Fatalf("concurrent save lost a preference: found %t, err %v", found, err)
	}
	if second.app.sciencePipeOperator() != "%>%" || other.app.sciencePipeOperator() != "|>" {
		t.Fatal("the preference must reach only windows sharing the same user settings")
	}
}

func TestSciencePipeExternalChangeSurvivesStaleWindowSave(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.settleChain()
	// An independently launched process shares the file, without a common
	// in-memory publication. Save locally before processing its notification.
	external := store.At(h.store.Dir())
	for _, enabled := range []bool{true, false} {
		if err := external.Save(settingsFile, settings{UseMagrittrPipe: enabled}); err != nil {
			t.Fatal(err)
		}
		h.app.settings.HideProjectColors = true
		h.app.saveSettings()
		h.settle()
		var saved settings
		if _, err := external.Load(settingsFile, &saved); err != nil {
			t.Fatal(err)
		}
		if !saved.HideProjectColors || saved.UseMagrittrPipe != enabled {
			t.Fatalf("unrelated save replaced the external pipe setting, want enabled=%t", enabled)
		}
		h.await("external pipe choice to reach the shortcut", func() bool {
			return h.app.settings.UseMagrittrPipe == enabled
		})
	}
}

func TestSciencePipePendingChangeSurvivesExternalRead(t *testing.T) {
	enabled := true
	state := &editorPreferencesPublication{magrittrPipe: &enabled, pendingPipe: true}
	state.completeEditorPreferencesRead(settings{}, core.EditorPreferences{}, 0, 0, nil)
	if state.magrittrPipe != &enabled || !state.pendingPipe {
		t.Fatal("a stale external read replaced an unsaved pipe change")
	}
}
