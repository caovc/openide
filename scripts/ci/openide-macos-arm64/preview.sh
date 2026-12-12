#!/usr/bin/env bash
# Build a preview only. Signing credentials and release permissions are unnecessary.
set -euo pipefail
cd "$(dirname "$0")/../../.."
if [[ "$(uname -s)-$(uname -m)" != Darwin-arm64 ]]; then
    printf '%s\n' 'Run on Apple Silicon with a native ARM64 shell.' >&2
    exit 2
fi

work="$(mktemp -d "${TMPDIR:-/tmp}/openide-preview.XXXXXXXX")"
trap 'rm -rf -- "$work"' EXIT
out="$PWD/dist/desktop/preview-darwin-arm64"
mkdir -p "$out/Plugins"
# Exercise the native menu arrangement without opening any document or window.
# Test the manual ownership used by cgo as well as ARC builds.
for mode in no-objc-arc objc-arc; do
    clang -framework AppKit "-f$mode" desktop/internal/macmenu/menu_darwin.m \
        desktop/internal/macmenu/testdata/menu_check.m -o "$work/menu-check"
    python3 - "$work/menu-check" <<'PYTHON'
import subprocess
import sys
subprocess.run([sys.argv[1]], check=True, timeout=30)
PYTHON
done
# Keep the packaged guide in sync with both families of desktop glyphs.
./scripts/desktop/generate-desktop-file-icons.sh --science-only
git diff --exit-code -- desktop/internal/fileicons/icons_science.go
node scripts/desktop/science-icon-preview.mjs --check
node scripts/desktop/science-icon-preview.mjs --html "$out/OpenIDE-Icons.html"
./scripts/desktop/package-desktop.sh --arch arm64 --format app,dmg --out "$work" --ad-hoc-sign
app="$work/OpenIDE.app"
plist="$app/Contents/Info.plist"
[[ "$(/usr/libexec/PlistBuddy -c 'Print :CFBundleIdentifier' "$plist")" == io.github.caovc.openide ]]
[[ "$(/usr/libexec/PlistBuddy -c 'Print :CFBundleExecutable' "$plist")" == openide ]]
lipo "$app/Contents/MacOS/openide" -verify_arch arm64
codesign --verify --deep --strict "$app"
# Exercise the actual app executable on its target architecture, including
# loading its linked native libraries, without opening a window or a project.
version="$(/usr/libexec/PlistBuddy -c 'Print :CFBundleShortVersionString' "$plist")"
actual="$("$app/Contents/MacOS/openide" --version)"
manifest_version="$(sed -n 's/^version = "\([0-9.]*\)"$/\1/p' desktop/viva.toml)"
[[ -n "$version" && "$actual" == "$version" && "$version" == "$manifest_version" ]]
printf 'OpenIDE %s on %s\n' "$version" "$(uname -m)"
# Check the platform's real Command modifier and the grid's copy bounds
# without launching a window, changing the clipboard or requiring a project.
if ! LITHE_DESKTOP_CORE_PROFILE=release ./scripts/desktop/desktop-go.sh test -count=1 -timeout=120s -tags 'vivahead lithevisual' \
    -run '^TestScienceGrid(CellRange|RangeRetainsOriginalFields|ScrollWheel|ScrollSASTies|ExportAllGuarded)$' \
    ./internal/workbench 2>&1 | tee "$work/grid.log"; then
    grep -E -- '--- FAIL:|science_grid.*\.go:[0-9]+:|^panic:' "$work/grid.log" | head -8 |
        while IFS= read -r line; do printf '::error title=Grid::%s\n' "${line//%/%25}"; done
    exit 1
fi
hdiutil verify "$work"/*.dmg
codesign --verify --strict "$work"/*.dmg
cp "$work"/*.dmg "$out/OpenIDE-arm64.dmg"

bash integrations/agents/build.sh
plugins="$PWD/.artifacts/integrations"
r_version="$(node -p "require('./integrations/r/language/io.github.caovc.r/plugin.json').version")"
for binary in "$plugins/r-language/io.github.caovc.r/bin/ark" \
              "$plugins/r-language/io.github.caovc.r/bin/openide-ark-lsp" \
              "$plugins/agents/bin/openide-acp"; do
    test -x "$binary"
    lipo "$binary" -verify_arch arm64
done
# A Cellar prefix can expose lib/libR.dylib while only lib/R contains
# library/base/DESCRIPTION. --version bypasses runtime discovery, so exercise
# the packaged adapter with the Homebrew launcher and no inherited R_HOME.
# macOS aliases /var/folders to /private/var/folders. Use the same
# physical path for document URIs and runtime-resolved definitions.
r_test_tmp="$(cd "$work" && pwd -P)"
(cd integrations/r/language && TMPDIR="$r_test_tmp" go test -count=1 -run 'TestFindMacRHome|TestMacHomebrew|TestMacREnvironment' ./...)
if [[ ! -x "$(brew --prefix)/opt/r/bin/R" ]]; then
    HOMEBREW_NO_AUTO_UPDATE=1 brew install --formula r
fi
r_bin="$(brew --prefix r)/bin"
real_home="$(env -u R_HOME "$r_bin/R" RHOME)"
test -f "$real_home/library/base/DESCRIPTION"
test -f "$real_home/lib/libR.dylib"
printf 'Testing Ark %s with Homebrew R at %s\n' "$r_version" "$real_home"
env -u R_HOME TMPDIR="$r_test_tmp" PATH="$r_bin:$PATH" node --test --test-name-pattern='Ark serves a real R document' \
    integrations/r/language/ark.test.mjs
cp "$plugins/r-language/io.github.caovc.r-$r_version-darwin-arm64.zip" "$out/Plugins/R-Posit-Ark.zip"
# Check the actual signed Mach-O before uploading it. A separate, working
# ZIP alone must not pass if the application was built without its default.
python3 - "$app/Contents/MacOS/openide" "$out/Plugins/R-Posit-Ark.zip" <<'PY'
import mmap
import pathlib
import sys

archive = pathlib.Path(sys.argv[2]).read_bytes()
with open(sys.argv[1], "rb") as binary, mmap.mmap(binary.fileno(), 0, access=mmap.ACCESS_READ) as image:
    if not archive or image.find(archive) == -1:
        sys.exit("Missing embedded R plugin in the signed application")
print("Verified that OpenIDE contains the matching R plugin archive")
PY
cp "$plugins/agents.zip" "$out/Plugins/OpenIDE-ACP.zip"
node scripts/desktop/science-icon-preview.mjs --check --html "$out/OpenIDE-Icons.html"
# Check real package discovery without requiring a mirror to be online.
# Report an offline skip separately from a successful lookup.
OPENIDE_TEST_CRAN=1 ./scripts/desktop/desktop-go.sh test -count=1 -v -run '^TestLiveCRAN$' ./internal/cranindex | tee "$work/cran.log"
if grep -q -- '^--- PASS: TestLiveCRAN ' "$work/cran.log"; then
    grep 'packages, map' "$work/cran.log" > "$out/CRAN.txt"
    count="$(sed -nE 's/^.*: ([0-9]+) packages, map.*/\1/p' "$out/CRAN.txt")"
    if [[ "$count" =~ ^[0-9]+$ ]]; then
        printf '::notice title=CRAN::Verified %s packages including ggplot2, dplyr and data.table.\n' "$count"
    fi
elif grep -q -- '^--- SKIP: TestLiveCRAN ' "$work/cran.log"; then
    printf '%s\n' 'Skipped live CRAN verification. No mirror was reachable.' > "$out/CRAN.txt"
    printf '%s\n' '::notice title=CRAN::Live check skipped because no public mirror was reachable.'
else
    printf '%s\n' 'No CRAN test result.' >&2
    exit 1
fi
if [[ -n "${GITHUB_STEP_SUMMARY:-}" ]]; then
    cat "$out/CRAN.txt" >> "$GITHUB_STEP_SUMMARY"
fi
cp docs/development/openide-jetbrains-grid-demo.R "$out/OpenIDE-Grid-Checks.R"
cp docs/development/openide-grid-demo.R "$out/OpenIDE-Grid-Demo.R"
cp docs/development/openide-session-demo.R "$out/OpenIDE-Session-Demo.R"
# Run each packaged dataset in a fresh session with the same Homebrew R as Ark.
env -u R_HOME TMPDIR="$r_test_tmp" python3 - "$r_bin/Rscript" "$out/OpenIDE-Session-Demo.R" \
    "$out/OpenIDE-Grid-Demo.R" "$out/OpenIDE-Grid-Checks.R" <<'PY'
import os
import subprocess
import sys
import tempfile

for sample in sys.argv[2:]:
    with tempfile.TemporaryDirectory() as home:
        subprocess.run([sys.argv[1], "--vanilla", sample], check=True, timeout=30,
                       cwd=home, env=dict(os.environ, HOME=home, R_USER=home))
PY
cp docs/development/openide-widgets-demo.R "$out/OpenIDE-Widgets-Demo.R"
cp docs/development/openide-shiny-demo.R "$out/OpenIDE-Shiny-Demo.R"
cp docs/development/macos-arm64.md "$out/README.md"
git rev-parse HEAD > "$out/COMMIT.txt"
printf '%s\n' "$version" > "$out/VERSION.txt"
(
    cd "$out"
    unzip -tq Plugins/R-Posit-Ark.zip
    unzip -tq Plugins/OpenIDE-ACP.zip
    shasum -a 256 OpenIDE-arm64.dmg Plugins/*.zip OpenIDE-Icons.html OpenIDE-Session-Demo.R \
        OpenIDE-Grid-Demo.R OpenIDE-Grid-Checks.R OpenIDE-Widgets-Demo.R OpenIDE-Shiny-Demo.R \
        README.md CRAN.txt COMMIT.txt VERSION.txt > SHA256SUMS.txt
    shasum -a 256 -c SHA256SUMS.txt
)
