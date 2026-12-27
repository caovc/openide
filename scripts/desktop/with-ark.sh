#!/usr/bin/env bash
# Build the local R plugin for a desktop development run or test.
#   ./scripts/desktop/with-ark.sh run -tags dev ./cmd/openide
#   ./scripts/desktop/with-ark.sh test -tags 'dev vivahead lithevisual' -run '^TestVisualScienceArkConsole$' ./internal/workbench
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd -P)"
case "${1:-}" in
    run|test|build) action="$1"; shift ;;
    *) printf 'Usage: %s run|test|build [go flags] [packages]\n' "$0" >&2; exit 2 ;;
esac

# Go uses the last -tags flag. Merge both comma and space separated lists
# without splitting arguments such as test patterns or linker options.
tags=""
args=("$action" "" "")
while (( $# )); do
    case "$1" in
        -tags|--tags)
            if (( $# < 2 )); then printf '%s\n' 'Missing Go build tags.' >&2; exit 2; fi
            tags="$2"; shift ;;
        -tags=*|--tags=*) tags="${1#*=}" ;;
        -overlay|--overlay|-overlay=*|--overlay=*)
            printf '%s\n' 'with-ark.sh uses -overlay to embed the plugin.' >&2; exit 2 ;;
        -args|--|./cmd/openide|./cmd/openide/) args+=("$@"); break ;;
        *) args+=("$1") ;;
    esac
    shift
done
tags="${tags//[[:space:]]/,}"
case ",$tags," in
    *,openide_bundled_plugin,*) ;;
    *) tags="${tags:+$tags,}openide_bundled_plugin" ;;
esac
args[1]="-tags=$tags"

native_path() {
    if command -v cygpath >/dev/null 2>&1; then cygpath -m "$1"; else printf '%s\n' "$1"; fi
}

# package.mjs writes relative to its source directory. Keep each build in a
# private tree, including the parent module used by the rhome and rcode imports.
stage="$(mktemp -d "${TMPDIR:-/tmp}/openide-with-ark.XXXXXXXX")"
trap 'rm -rf -- "$stage"' EXIT
stage="$(cd "$stage" && pwd -P)"
mkdir -p "$stage/integrations/r"
cp "$root/integrations/go.mod" "$root/integrations/go.sum" "$stage/integrations/"
cp -R "$root/integrations/rcode" "$stage/integrations/"
cp -R "$root/integrations/r/language" "$root/integrations/r/rhome" "$stage/integrations/r/"

arch="$(go env GOARCH)"
os="$(go env GOOS)"
cache="$root/.artifacts/r-env/ark.zip"
if [[ "${arch/amd64/x64}" != "$(node -p process.arch)" ]]; then
    cache="$root/.artifacts/r-env/ark-$os-${arch/amd64/x64}.zip"
fi
if [[ -z "${OPENIDE_ARK_ZIP:-}" && -f "$cache" ]]; then
    export OPENIDE_ARK_ZIP="$(native_path "$cache")"
fi
zip="$(OPENIDE_ARK_ARCH="$arch" node "$stage/integrations/r/language/package.mjs")"
manifests=("$stage/.artifacts/integrations/r-language"/*/plugin.json)
if [[ ${#manifests[@]} != 1 || ! -f "${manifests[0]}" ]]; then
    printf '%s\n' 'Expected one staged Ark plugin.' >&2
    exit 1
fi
plugin="${manifests[0]%/plugin.json}"
overlay="$(native_path "$stage/overlay.json")"
node - "$(native_path "$root")" "$(native_path "$plugin")" "$zip" "$overlay" <<'NODE'
const { join } = require("node:path");
const { writeFileSync } = require("node:fs");
const [root, plugin, zip, output] = process.argv.slice(2);
const dir = join(root, "desktop", "internal", "pluginservice");
writeFileSync(output, JSON.stringify({ Replace: {
  [join(dir, "bundled-plugin.json")]: join(plugin, "plugin.json"),
  [join(dir, "bundled-plugin.zip")]: zip,
}}));
NODE
args[2]="-overlay=$overlay"
if [[ "$action" == test ]]; then
    suffix=""
    if [[ "$os" == windows ]]; then suffix=.exe; fi
    export OPENIDE_TEST_R=1
    export OPENIDE_TEST_R_PLUGIN="$(native_path "$plugin")"
    export OPENIDE_TEST_ARK_ADAPTER="$(native_path "$plugin/bin/openide-ark-lsp$suffix")"
fi
"$root/scripts/desktop/desktop-go.sh" "${args[@]}"
