package pluginservice

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/filelock"
	"github.com/caovc/openide/desktop/internal/plugininstall"
	"github.com/caovc/openide/desktop/internal/pluginpkg"
	"github.com/caovc/openide/desktop/internal/pluginprofile"
	"github.com/caovc/openide/desktop/internal/plugintrust"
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
	if found && (previous.ID != id.ID || !bundledPatch(previous.Version, id.Version)) {
		return nil
	}
	if found {
		if _, ok, err := s.bundledApproval(previous.ID, previous.Version); err != nil || !ok {
			return err
		}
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
	// Skip extraction on every launch after a user declines a provider.
	_, eligible, err := s.bundledCandidate(ctx, id.ID, previous.Version, servers)
	if err != nil {
		return err
	}
	if !eligible {
		if found {
			return nil
		}
		return s.preferences.Save(bundledChoices, id)
	}
	plan, err := s.Installer.PrepareBundled(ctx, s.Root, id.ID, id.Version, pkg.archive)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, s.Installer.Discard(plan)) }()
	if plan.ID != id.ID || plan.Version != id.Version {
		return fmt.Errorf("unexpected bundled plugin %s %s", plan.ID, plan.Version)
	}
	servers, visible, err = pluginprofile.Inspect(bytes.NewReader(plan.Manifest))
	if err != nil {
		return err
	}
	if !visible {
		return errors.New("unsupported built-in archive")
	}
	if id.ID == bundledArkID {
		cacheArkRelease(pkg, plan)
	}

	// Use CommitInstall's normal transaction. Recheck after acquiring both
	// its plugin and package locks: another window may have installed a
	// provider or removed this one while the archive was being prepared.
	skipped := errors.New("built-in plugin is no longer eligible")
	begin := func(ctx context.Context, pluginID string) (context.Context, func() error, error) {
		work, finish, err := s.BeginRuntimeInstallation(ctx, pluginID)
		if err != nil {
			return nil, nil, err
		}
		base, allowed, err := s.bundledCandidate(work, pluginID, previous.Version, servers)
		if err == nil && allowed && found {
			allowed, err = s.bundledPatchApproved(work, base, plan)
		}
		if err == nil && allowed {
			return work, finish, nil
		}
		if err = errors.Join(err, finish()); err != nil {
			return nil, nil, err
		}
		return nil, nil, skipped
	}
	outcome := s.commitInstall(ctx, nil, plan, nil, begin)
	if outcome.CommitErr == skipped {
		if found {
			return nil
		}
		return s.preferences.Save(bundledChoices, id)
	}
	if err = errors.Join(outcome.CommitErr, outcome.ApprovalErr, outcome.EnableErr, outcome.CleanupErr); err != nil {
		return err
	}
	return s.preferences.Save(bundledChoices, id)
}

// Both versions must be plain release triples from the same major and
// minor line. Compare patch numbers numerically, including skipped releases.
func bundledPatch(before, after string) bool {
	parse := func(version string) (numbers [3]uint64, ok bool) {
		parts := strings.Split(version, ".")
		if len(parts) != 3 {
			return numbers, false
		}
		for i, part := range parts {
			n, err := strconv.ParseUint(part, 10, 32)
			if err != nil || strconv.FormatUint(n, 10) != part {
				return numbers, false
			}
			numbers[i] = n
		}
		return numbers, true
	}
	from, ok := parse(before)
	to, valid := parse(after)
	return ok && valid && from[0] == to[0] && from[1] == to[1] && from[2] < to[2]
}

// A saved choice with no remaining installation records an uninstall.
// An initial install, conversely, requires that the ID is entirely absent.
func (s *Service) bundledCandidate(ctx context.Context, id, previous string, servers []string) (pluginpkg.Installed, bool, error) {
	var base pluginpkg.Installed
	entries, err := s.currentInstalledForBundle(ctx, id)
	if err != nil {
		return base, false, err
	}
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return base, false, err
		}
		if entry.Installed.ID == id {
			if previous == "" || !entry.Enabled || entry.Installed.Version != previous {
				return base, false, nil
			}
			base = entry.Installed
			continue
		}
		if !entry.Enabled || len(servers) == 0 {
			continue
		}
		data, err := ReadInstalledManifest(entry.Installed)
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, pluginpkg.ErrReadTooLarge) {
			// log-exempt: 同一次失败已经记录过：插件清单刷新报告缺失或超限的文件，它们无法提供语言服务。
			continue
		}
		if err != nil {
			return base, false, err
		}
		// Match the lifecycle's language claims even if activation events
		// or launch details are damaged. Installation must not displace
		// the user's provider just because it cannot start.
		var declaration struct {
			LanguageServers []struct {
				LanguageID string `json:"languageID"`
			} `json:"languageServers"`
		}
		if err := json.NewDecoder(bytes.NewReader(data)).Decode(&declaration); err != nil {
			// log-exempt: 同一次失败已经记录过：插件清单刷新和语言服务发现报告无效声明。
			continue
		}
		for _, server := range declaration.LanguageServers {
			if slices.Contains(servers, server.LanguageID) {
				return base, false, nil
			}
		}
	}
	return base, previous == "" || base.ID != "", nil
}

// The original choice file has only an ID and a version. The version's
// approval, written on first install, records both origin and content. It
// cannot authorize an edited installation or a new executable declaration.
func (s *Service) bundledApproval(id, version string) (plugintrust.Record, bool, error) {
	record, found, err := s.Manager.Approval(id, version)
	if err != nil || !found || record.Source != plugintrust.Bundled || record.PluginID != id || record.Version != version ||
		len(record.ArchiveSHA256) != 64 || record.ContentDigest == "" {
		return plugintrust.Record{}, false, err
	}
	_, invalid := hex.DecodeString(record.ArchiveSHA256)
	return record, invalid == nil, nil
}

func (s *Service) bundledPatchApproved(ctx context.Context, base pluginpkg.Installed, plan plugininstall.Plan) (bool, error) {
	record, found, err := s.bundledApproval(base.ID, base.Version)
	if err != nil || !found {
		return false, err
	}
	if pending, err := s.Installer.HasPending(s.Root, base.ID); err != nil || pending {
		return false, err
	}
	if _, exists, err := s.Manager.Approval(plan.ID, plan.Version); err != nil || exists {
		return false, err
	}
	for _, permission := range plan.Review.Permissions {
		if !slices.Contains(record.Permissions, permission) {
			return false, nil
		}
	}
	// Prepare compared against approvals for the target version. Have Core
	// compare the normalized declarations with the actual active version.
	review, err := NewReviewer(s.kernel).ReviewPluginInstall(ctx, plan.Manifest, plan.ID, plan.Version, record.ApprovedPrograms)
	if err != nil || len(review.NewPrograms) > 0 {
		return false, err
	}
	digest, err := plugininstall.PackageContentDigest(ctx, base.Path)
	return digest == record.ContentDigest, err
}
