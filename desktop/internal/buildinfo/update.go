package buildinfo

import "strings"

// OpenIDE updates from one of two channels: the stable releases, which go through the release
// process, and AutoBuild, built from main every day. Each has its own signed feed. The channel a
// build was packaged for, when and from which commit, and the keys the feeds are signed with are
// set by package_info.go, which scripts/desktop/package-desktop.sh generates for the
// lithe_package_info build tag and removes once it has packaged (viva package takes no -ldflags).
// A build without a channel, a development or local build, never replaces itself.
const (
	ChannelStable    = "stable"
	ChannelAutoBuild = "autobuild"
)

// Channels are the update channels, in the order the settings list them.
var Channels = []string{ChannelStable, ChannelAutoBuild}

// DownloadSource is shared by desktop updates and the community plugin store.
// Each can have its own mirror. An empty preference means automatic selection.
const (
	DownloadSourceAuto   = ""
	DownloadSourceGitHub = "github"
	DownloadSourceCNB    = "cnb"
)

// DownloadSources are the download sources, in the order the settings list them.
var DownloadSources = []string{DownloadSourceAuto, DownloadSourceGitHub, DownloadSourceCNB}

var (
	// PackageVersion includes the AutoBuild prerelease identity for packaged clients.
	PackageVersion string
	// Channel is the channel the build was packaged for: ChannelStable or ChannelAutoBuild.
	Channel string
	// BuildTime is when the build was packaged, in RFC 3339 and UTC.
	BuildTime string
	// Commit is the Git commit the build was packaged from.
	Commit string
	// UpdatePublicKeys are the Ed25519 keys a feed may be signed with, base64, separated by
	// commas, so a key can be rotated. Both channels and every feed address the user sets are
	// checked against them.
	UpdatePublicKeys string
	// Both feeds belong to OpenIDE and require the public keys embedded at packaging time.
	StableFeedURL    = "https://github.com/caovc/openide/releases/download/desktop-update-feed/stable.json"
	AutoBuildFeedURL = "https://github.com/caovc/openide/releases/download/desktop-update-feed/autobuild.json"
	DownloadsURL     = "https://github.com/caovc/openide/releases"
	// No OpenIDE desktop mirror is configured. Keep the user's plugin store preference
	// while using the same OpenIDE release for all desktop download modes.
	CNBStableFeedURL    = StableFeedURL
	CNBAutoBuildFeedURL = AutoBuildFeedURL
	CNBDownloadsURL     = DownloadsURL
)

// UpdateApp is the identifier the feed and the installed application carry.
const UpdateApp = "io.github.caovc.openide"

// InstalledChannel is the channel the running build was packaged for, empty for a development
// or local build, which does not update.
func InstalledChannel() string {
	if Development {
		return ""
	}
	return KnownChannel(Channel)
}

// KnownChannel is channel when it names one of the channels, else empty.
func KnownChannel(channel string) string {
	switch channel = strings.TrimSpace(channel); channel {
	case ChannelStable, ChannelAutoBuild:
		return channel
	}
	return ""
}

// ReleaseBase is version without its pre-release and build suffixes: the release an AutoBuild
// version, 0.7.0-autobuild.<time>, builds towards. An empty version stays empty.
func ReleaseBase(version string) string {
	if cut := strings.IndexAny(version, "-+"); cut >= 0 {
		version = version[:cut]
	}
	return version
}

// DefaultFeedURL is the feed a channel reads unless the user set another.
func DefaultFeedURL(channel string) string {
	if channel == ChannelAutoBuild {
		return AutoBuildFeedURL
	}
	return StableFeedURL
}

// KnownDownloadSource normalizes a stored download source preference, returning DownloadSourceAuto
// when unknown or empty.
func KnownDownloadSource(source string) string {
	switch strings.ToLower(strings.TrimSpace(source)) {
	case DownloadSourceGitHub:
		return DownloadSourceGitHub
	case DownloadSourceCNB:
		return DownloadSourceCNB
	default:
		return DownloadSourceAuto
	}
}

// FeedURLForSource returns the built-in feed URL of channel for the given download source.
func FeedURLForSource(channel, source string) string {
	if KnownDownloadSource(source) == DownloadSourceCNB {
		if channel == ChannelAutoBuild {
			return CNBAutoBuildFeedURL
		}
		return CNBStableFeedURL
	}
	return DefaultFeedURL(channel)
}

// HasDesktopMirror reports whether choosing another built-in source changes
// the desktop feed. Marketplace mirrors have independent distribution URLs.
func HasDesktopMirror(channel string) bool {
	return FeedURLForSource(channel, DownloadSourceCNB) != DefaultFeedURL(channel)
}

// DownloadsURLForSource returns the manual downloads page for the given download source.
func DownloadsURLForSource(source string) string {
	if KnownDownloadSource(source) == DownloadSourceCNB {
		return CNBDownloadsURL
	}
	return DownloadsURL
}
