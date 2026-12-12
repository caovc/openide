//go:build openide_bundled_plugin

package pluginservice

import _ "embed"

// These two inputs are staged by package-desktop.sh, before linking and
// signing. No resource is extracted into the application installation.

//go:embed bundled-plugin.zip
var defaultArchive string

//go:embed bundled-plugin.json
var defaultManifest string

func init() {
	bundled = bundledPlugin{manifest: defaultManifest, archive: defaultArchive}
}
