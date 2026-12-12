package pluginprofile

import (
	"slices"
	"strings"

	"github.com/1lck/Lithe-IDEA/desktop/internal/core"
)

// HiddenListing filters the validated public metadata. The index has no
// contribution catalog, so admission checks the actual manifest again.
func HiddenListing(plugin core.MarketplacePlugin) bool {
	has := func(tag string) bool {
		return slices.ContainsFunc(plugin.Tags, func(t string) bool { return strings.EqualFold(t, tag) })
	}
	if !has("java") && !has("jdk") && !has("jdtls") && !has("tomcat") {
		return false
	}
	// A shared listing may advertise several JVM languages or runtimes.
	if has("kotlin") || has("scala") || has("groovy") || has("clojure") || has("javascript") || has("node") || has("python") {
		return false
	}
	if has("jdk") || has("jdtls") || has("tomcat") {
		return true
	}
	// A shared build or runtime manager can also support Java.
	if has("toolchain") || has("build") && (has("maven") || has("gradle")) {
		return false
	}
	return true
}

// HiddenRecommendation also suppresses automatic prompts for the companion
// build systems. Users can still find shared build tools for other languages.
func HiddenRecommendation(rec core.MarketplaceRecommendation) bool {
	if HiddenListing(rec.Plugin) || slices.ContainsFunc(rec.MatchedExtensions, javaExtension) {
		return true
	}
	for _, tag := range rec.Plugin.Tags {
		switch strings.ToLower(tag) {
		case "maven", "gradle":
			return true
		}
	}
	return false
}
