#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
root=$(cd ../.. && pwd -P)
if [[ ! -f "$root/.artifacts/desktop/lithe-core-rust/source/shared/plugins/sdk/go/go.mod" ]]; then
    (cd "$root" && ./scripts/desktop/build-desktop-core.sh --checkout-only)
fi
out="$root/.artifacts/integrations/agents"
mkdir -p "$out/bin"
ext=$(go env GOEXE)
CGO_ENABLED=0 go build -mod=readonly -trimpath -o "$out/bin/openide-acp$ext" .
sed "s|\"bin/openide-acp\"|\"bin/openide-acp$ext\"|" plugin.json > "$out/plugin.json"
sdk=$(go list -mod=readonly -m -f '{{.Dir}}' github.com/coder/acp-go-sdk)
install -m 0644 "$sdk/LICENSE" "$out/LICENSE-acp-go-sdk"
# The disk installer accepts a zip with plugin.json at its root. Only include
# this target's executable, even when cross-building into a reused directory.
(cd "$out" && zip -Xq - plugin.json "bin/openide-acp$ext" LICENSE-acp-go-sdk) > "$out.zip"
printf '%s\n' "$out.zip"
