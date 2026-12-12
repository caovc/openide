package pluginservice

import (
	"context"
	"errors"
	"fmt"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/pluginmanager"
)

// CurrentInstalled returns Core's current version per plugin, including disabled
// plugins for settings and inventory. A non-nil result may accompany diagnostics.
func (s *Service) CurrentInstalled(ctx context.Context) ([]pluginmanager.Entry, error) {
	return s.currentInstalledForBundle(ctx, "")
}

func (s *Service) currentInstalledForBundle(ctx context.Context, bundledID string) ([]pluginmanager.Entry, error) {
	if s == nil || s.Manager == nil {
		return nil, ErrAssembly
	}
	entries, err := s.Manager.Installed()
	if err != nil {
		return nil, err
	}
	return s.selectInstalledFor(ctx, entries, true, bundledID)
}

func (s *Service) selectInstalled(ctx context.Context, entries []pluginmanager.Entry, includeDisabled bool) ([]pluginmanager.Entry, error) {
	return s.selectInstalledFor(ctx, entries, includeDisabled, "")
}

// A single package check still needs every selected competing provider.
// Unrelated rejected versions are reported by the full inventory. Never
// suppress a selection failure, or a rejected version of the target itself.
func (s *Service) selectInstalledFor(ctx context.Context, entries []pluginmanager.Entry, includeDisabled bool, bundledID string) ([]pluginmanager.Entry, error) {
	if s == nil || s.kernel == nil {
		return nil, ErrAssembly
	}
	facts := make([]core.InstalledPluginFact, len(entries))
	for index, entry := range entries {
		facts[index] = core.InstalledPluginFact{PluginID: entry.Installed.ID, Version: entry.Installed.Version, Enabled: entry.Enabled}
	}
	selection, err := s.kernel.SelectInstalledPluginVersions(ctx, facts, includeDisabled)
	if err != nil {
		return nil, err
	}
	selected := make([]pluginmanager.Entry, 0, len(selection.Selected))
	for _, index := range selection.Selected {
		selected = append(selected, entries[index])
	}
	// Lifecycle planning falls back to the first invalid version only
	// when the ID has no valid version. Check that claim during seeding,
	// without treating obsolete directories as active providers.
	var covered map[string]bool
	if bundledID != "" && len(selection.Rejected) > 0 {
		covered = make(map[string]bool, len(selected))
		for _, entry := range selected {
			covered[entry.Installed.ID] = true
		}
	}
	var rejected []error
	for _, failure := range selection.Rejected {
		entry := entries[failure.Index]
		if bundledID != "" && entry.Installed.ID != bundledID {
			if !covered[entry.Installed.ID] {
				selected = append(selected, entry)
				covered[entry.Installed.ID] = true
			}
			continue
		}
		rejected = append(rejected, fmt.Errorf("plugin %s version %s: %s", entry.Installed.ID, entry.Installed.Version, failure.Code))
	}
	return selected, errors.Join(rejected...)
}
