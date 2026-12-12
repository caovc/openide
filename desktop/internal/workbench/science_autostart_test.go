package workbench

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/integrations"
)

func TestScienceAutoStartLayout(t *testing.T) {
	for _, tc := range []struct {
		name, file string
		optOut     bool
		want       int32
	}{
		{"plain", "readme.txt", false, 0},
		{"R script", "report.R", false, 1},
		{"RStudio project", "project.Rproj", false, 1},
		{"renv", "renv.lock", false, 1},
		{"SAS only", "report.sas", false, 0},
		{"disabled", "report.r", true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, tc.file), nil, 0600); err != nil {
				t.Fatal(err)
			}
			h, calls := scienceAutoStartHarness(t)
			a := h.app
			a.settings.Science.DisableRAutoStart = tc.optOut
			h.open(root)
			h.settleChain()
			p := a.project
			if got := calls.Load(); got != tc.want || p.scienceLayout.rStartAttempted != (tc.want == 1) {
				t.Fatalf("unexpected automatic launch count %d, want %d", got, tc.want)
			}
			if tc.want == 1 {
				// A failed start cannot create an automatic retry loop.
				a.switchScienceProfile(p, &integrations.SAS)
				a.switchScienceProfile(p, &integrations.R)
				a.selectScienceTool(p, itemScience)
				h.settleChain()
				if calls.Load() != 1 {
					t.Fatal("repeated automatic startup")
				}
			}
		})
	}
}

func sciencePluginHarness(t *testing.T) *harness {
	t.Helper()
	// An unset theme asks AppKit for the system appearance before the
	// headless driver exists. These tests have no native event loop.
	return newHarnessWithOptions(t, Options{
		Kernel: &testKernel{Client: core.NewClient()}, PluginKernel: &testKernel{Client: core.NewClient()},
		PluginRoot: t.TempDir(), Store: newTestDarkStore(t), Languages: []string{"en-US"},
	})
}

func scienceAutoStartHarness(t *testing.T) (*harness, *atomic.Int32) {
	t.Helper()
	h := sciencePluginHarness(t)
	calls := new(atomic.Int32)
	h.app.arkAdapter = func(context.Context) (string, error) { calls.Add(1); return "", nil }
	return h, calls
}

func TestScienceAutoStartTrustAndSupersededLayout(t *testing.T) {
	h, calls := scienceAutoStartHarness(t)
	a := h.app
	a.openProjectWithTrust(t.TempDir(), false)
	h.settleChain()
	p := a.project
	a.ensureScienceLayout(p)
	h.settleChain()
	if calls.Load() != 0 || p.trust.asking || p.science.client != nil {
		t.Fatal("safe mode must not run or prompt for R")
	}
	a.applyProjectTrust(p, true)
	a.switchScienceProfile(p, &integrations.SAS)
	h.settleChain()
	if calls.Load() != 0 {
		t.Fatal("a queued start survived a switch to SAS")
	}
	a.switchScienceProfile(p, &integrations.R)
	a.applyProjectTrust(p, false)
	h.settleChain()
	if calls.Load() != 0 {
		t.Fatal("a queued start survived trust revocation")
	}
	a.applyProjectTrust(p, true)
	h.settleChain()
	if calls.Load() != 1 {
		t.Fatal("opening a trusted R layout should start one kernel")
	}
}
