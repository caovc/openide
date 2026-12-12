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
	return s.currentInstalledFor(ctx, "")
}

func (s *Service) currentInstalledFor(ctx context.Context, diagnosticID string) ([]pluginmanager.Entry, error) {
	if s == nil || s.Manager == nil {
		return nil, ErrAssembly
	}
	entries, err := s.Manager.Installed()
	if err != nil {
		return nil, err
	}
	return s.selectInstalledFor(ctx, entries, true, diagnosticID)
}

func (s *Service) selectInstalled(ctx context.Context, entries []pluginmanager.Entry, includeDisabled bool) ([]pluginmanager.Entry, error) {
	return s.selectInstalledFor(ctx, entries, includeDisabled, "")
}

// A single package check still needs every selected competing provider.
// Unrelated rejected versions are reported by the full inventory. Never
// suppress a selection failure, or a rejected version of the target itself.
func (s *Service) selectInstalledFor(ctx context.Context, entries []pluginmanager.Entry, includeDisabled bool, diagnosticID string) ([]pluginmanager.Entry, error) {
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
	var rejected []error
	for _, failure := range selection.Rejected {
		entry := entries[failure.Index]
		if diagnosticID != "" && entry.Installed.ID != diagnosticID {
			// A rejected version is never launched, but lifecycle planning
			// can still displace its provider. Include it in conflict checks.
			selected = append(selected, entry)
			continue
		}
		rejected = append(rejected, fmt.Errorf("plugin %s version %s: %s", entry.Installed.ID, entry.Installed.Version, failure.Code))
	}
	return selected, errors.Join(rejected...)
}
