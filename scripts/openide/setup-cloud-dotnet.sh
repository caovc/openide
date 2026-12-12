#!/usr/bin/env bash
# Install only the Linux build SDK. SAS and the COM workspace run on Windows.
set -euo pipefail
umask 077

[[ "$(uname -sm)" == "Linux x86_64" ]] || {
    echo "The OpenIDE cloud SDK installer requires amd64 Linux." >&2
    exit 1
}
repo=$(cd "$(dirname "$0")/../.." && pwd -P)
version=10.0.405
# SHA-512 from Microsoft's .NET 10 release metadata for linux-x64.
checksum=04194d97c08e371b9a91fa0617ad23dc6b228d3f7c776201c01af1433d569f95f3f30c88c6617c3bbc70f54eb8b4c4333a8b02bdb3ec80fb684dce54e2a37da5
tools="$HOME/.local/share/lithe-cloud"
sdk="$tools/dotnet-$version"
state="$repo/.artifacts/integrations/dotnet"
mkdir -p "$tools" "$state"
if [[ ! -x "$sdk/dotnet" ]]; then
    tmp=$(mktemp -d "$tools/.dotnet.XXXXXXXX")
    trap 'rm -rf -- "$tmp"' EXIT
    curl --fail --silent --show-error --location --retry 2 \
        "https://builds.dotnet.microsoft.com/dotnet/Sdk/$version/dotnet-sdk-$version-linux-x64.tar.gz" \
        --output "$tmp/sdk.tar.gz"
    (cd "$tmp" && printf '%s  sdk.tar.gz\n' "$checksum" | sha512sum --check -)
    mkdir "$tmp/extracted"
    tar -xzf "$tmp/sdk.tar.gz" -C "$tmp/extracted"
    mv -T "$tmp/extracted" "$sdk"
fi
{
    printf 'export DOTNET_ROOT=%q\n' "$sdk"
    printf 'export DOTNET_CLI_HOME=%q\n' "$state"
    printf 'export NUGET_PACKAGES=%q\n' "$state/.nuget/packages"
    echo 'export DOTNET_CLI_TELEMETRY_OPTOUT=1 DOTNET_NOLOGO=1'
    echo 'export PATH="$DOTNET_ROOT:$PATH"'
} > "$state/activate.sh"
source "$state/activate.sh"
[[ "$(dotnet --version)" == "$version" ]]
printf 'To activate .NET %s, run source %q\n' "$version" "$state/activate.sh"
