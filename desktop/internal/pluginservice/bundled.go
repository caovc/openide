package pluginservice

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/1lck/Lithe-IDEA/desktop/internal/filelock"
	"github.com/1lck/Lithe-IDEA/desktop/internal/plugininstall"
	"github.com/1lck/Lithe-IDEA/desktop/internal/pluginpkg"
	"github.com/1lck/Lithe-IDEA/desktop/internal/pluginprofile"
)

// A distribution may seed a plugin once. Only the linked application can
// supply the archive. Unpack to the normal writable plugin root and keep
// the decision in preferences so removal is durable even after an update.
type bundledPlugin struct{ manifest, archive string }

var bundled bundledPlugin

type bundledChoice struct {
	ID      string `json:"id"`
	Version string `json:"version"`
}

const bundledChoices = "bundled-plugin.json"

func (s *Service) InstallBundled(ctx context.Context) error {
	return s.seedPlugin(ctx, bundled)
}

func (s *Service) seedPlugin(ctx context.Context, pkg bundledPlugin) (err error) {
	if pkg.archive == "" {
		return nil
	}
	var id bundledChoice
	if err = json.Unmarshal([]byte(pkg.manifest), &id); err != nil {
		return err
	}
	if id.ID == "" || id.Version == "" {
		return errors.New("incomplete built-in plugin identity")
	}
	protect, err := pluginpkg.ProtectStaging(ctx, s.Root)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, protect()) }()
	unlock, err := filelock.Acquire(ctx, filepath.Join(s.Root, ".bundled-install.lock"))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, unlock()) }()
	var previous bundledChoice
	found, err := s.preferences.Load(bundledChoices, &previous)
	if err != nil {
		return err
	}
	if found && previous.ID == id.ID {
		return nil
	}
	// An earlier user installation (even if disabled) or an active server
	// for the same language wins. Never displace another provider by default.
	servers, visible, err := pluginprofile.Inspect(strings.NewReader(pkg.manifest))
	if err != nil {
		return err
	}
	if !visible {
		return errors.New("unsupported built-in manifest")
	}
	entries, err := s.CurrentInstalled(ctx)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.Installed.ID == id.ID {
			return s.preferences.Save(bundledChoices, id)
		}
		if !entry.Enabled || len(servers) == 0 {
			continue
		}
		data, readErr := pluginpkg.ReadFile(entry.Installed.Path, []string{pluginpkg.ManifestFile}, plugininstall.MaxManifestBytes)
		if readErr != nil {
			return readErr
		}
		languages, _, readErr := pluginprofile.Inspect(bytes.NewReader(data))
		if readErr != nil {
			return readErr
		}
		for _, language := range servers {
			if slices.Contains(languages, language) {
				return s.preferences.Save(bundledChoices, id)
			}
		}
	}
	plan, err := s.Installer.PrepareBundled(ctx, s.Root, id.ID, id.Version, pkg.archive)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, s.Installer.Discard(plan)) }()
	if plan.ID != id.ID || plan.Version != id.Version {
		return fmt.Errorf("unexpected bundled plugin %s %s", plan.ID, plan.Version)
	}
	outcome := s.CommitInstall(ctx, nil, plan, nil)
	if err = errors.Join(outcome.CommitErr, outcome.ApprovalErr, outcome.EnableErr, outcome.CleanupErr); err != nil {
		return err
	}
	return s.preferences.Save(bundledChoices, id)
}
