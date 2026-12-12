package pluginservice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync/atomic"

	"github.com/caovc/openide/desktop/internal/plugininstall"
	"github.com/caovc/openide/desktop/internal/pluginpkg"
	"github.com/caovc/openide/desktop/internal/plugintrust"
)

const bundledArkID = "io.github.caovc.r"

// The immutable release can be shared by all windows. Installed files, user
// approvals, selected versions and enablement are always checked afresh.
type arkRelease struct {
	pkg           bundledPlugin
	contentDigest string
	manifest      json.RawMessage
}

var linkedArkRelease atomic.Pointer[arkRelease]

func cacheArkRelease(pkg bundledPlugin, plan plugininstall.Plan) *arkRelease {
	release := &arkRelease{pkg, plan.ContentDigest, plan.Manifest}
	linkedArkRelease.Store(release)
	return release
}

// Disk installs do not record a ZIP digest. Derive the expected tree digest
// from the linked ZIP using the same extraction and review as first install.
func (s *Service) arkRelease(ctx context.Context, pkg bundledPlugin, id bundledChoice) (_ *arkRelease, err error) {
	if cached := linkedArkRelease.Load(); cached != nil && cached.pkg == pkg {
		return cached, nil
	}
	// Avoid unpacking a disabled or removed plugin merely to resolve it.
	// A second check under the package locks handles concurrent changes.
	if _, ok, err := s.bundledCandidate(ctx, id.ID, id.Version, []string{"r"}); err != nil || !ok {
		return nil, err
	}
	unlock, err := pluginpkg.ProtectStaging(ctx, s.Root)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, unlock()) }()
	plan, err := s.Installer.PrepareBundled(ctx, s.Root, id.ID, id.Version, pkg.archive)
	if err != nil {
		return nil, err
	}
	if err := s.Installer.Discard(plan); err != nil {
		return nil, err
	}
	if plan.ID != id.ID || plan.Version != id.Version {
		return nil, plugininstall.ErrManifest
	}
	return cacheArkRelease(pkg, plan), nil
}

// BundledArkAdapter returns an empty path when the current package cannot
// serve an Ark console. Call off the UI thread after workspace trust checks.
// Read bundled here, after the build-tagged archive's init has run.
func (s *Service) BundledArkAdapter(ctx context.Context) (string, error) {
	return s.bundledArkAdapter(ctx, bundled)
}

func (s *Service) bundledArkAdapter(ctx context.Context, pkg bundledPlugin) (path string, err error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if s == nil || s.Manager == nil || s.Installer == nil || pkg.archive == "" {
		return "", nil
	}
	var id bundledChoice
	if err := json.Unmarshal([]byte(pkg.manifest), &id); err != nil {
		return "", err
	}
	// Session mode first shipped with 0.2.2. Never take a path from a
	// project, the environment, or a different provider's manifest.
	if id.ID != bundledArkID || !bundledPatch("0.2.1", id.Version) || s.HasActiveLifecycle(id.ID) {
		return "", nil
	}
	release, err := s.arkRelease(ctx, pkg, id)
	if err != nil || release == nil {
		return "", err
	}
	unlockPlugin, err := s.lockPluginLifecycle(ctx, id.ID)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, unlockPlugin()) }()
	unlockPackages, err := s.lockPackageChanges(ctx)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, unlockPackages()) }()
	base, ok, err := s.bundledCandidate(ctx, id.ID, id.Version, []string{"r"})
	if err != nil || !ok {
		return "", err
	}
	if pending, err := s.Installer.HasPending(s.Root, id.ID); err != nil || pending {
		return "", err
	}
	record, found, err := s.Manager.Approval(id.ID, id.Version)
	if err != nil || !found || record.PluginID != id.ID || record.Version != id.Version ||
		record.ContentDigest != release.contentDigest || !slices.Contains(record.Permissions, "languageServer.launch") {
		return "", err
	}
	if record.Source != plugintrust.Bundled && record.Source != plugintrust.Disk {
		return "", nil
	}
	// A rebuilt ZIP can have different timestamps. The recorded archive
	// hash identifies the original install, while the linked and installed
	// file trees must both match the digest from that approval.
	if record.Source == plugintrust.Bundled || record.ArchiveSHA256 != "" {
		if data, err := hex.DecodeString(record.ArchiveSHA256); err != nil || len(data) != sha256.Size {
			return "", nil
		}
	}
	review, err := NewReviewer(s.kernel).ReviewPluginInstall(ctx, release.manifest, id.ID, id.Version, record.ApprovedPrograms)
	if err != nil || len(review.NewPrograms) != 0 || len(review.Programs) == 0 {
		return "", err
	}
	for _, permission := range review.Permissions {
		if !slices.Contains(record.Permissions, permission) {
			return "", nil
		}
	}
	digest, err := plugininstall.PackageContentDigest(ctx, base.Path)
	if err != nil || digest != release.contentDigest {
		return "", err
	}
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	path = filepath.Join(base.Path, "bin", "openide-ark-lsp"+suffix)
	for _, binary := range []string{path, filepath.Join(base.Path, "bin", "ark"+suffix)} {
		info, err := os.Lstat(binary)
		if err != nil || !info.Mode().IsRegular() || suffix == "" && info.Mode().Perm()&0100 == 0 {
			return "", err
		}
	}
	if s.HasActiveLifecycle(id.ID) || ctx.Err() != nil {
		return "", ctx.Err()
	}
	return path, nil
}
