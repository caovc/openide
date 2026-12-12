#!/usr/bin/env bash
# User-local R for the Debian 13 amd64 cloud image. To use a different prefix,
# set OPENIDE_R_ENV_DIR before running, then source that directory's activate.sh.
set -euo pipefail
umask 077

if [[ $(dpkg --print-architecture) != amd64 ]] || ! grep -qx 'VERSION_CODENAME=trixie' /etc/os-release; then
    echo 'The OpenIDE cloud R setup requires Debian trixie on amd64.' >&2
    exit 1
fi

repo=$(cd "$(dirname "$0")/../.." && pwd -P)
prefix=${OPENIDE_R_ENV_DIR:-"$repo/.artifacts/r-env"}
mkdir -p -- "$prefix"
cd -- "$prefix"
prefix=$(pwd -P)
root="$prefix/root"
cache="$prefix/apt"

activation() {
    printf 'R_ENV_DIR=%q\n' "$prefix"
    cat <<'ACTIVATE'
export R_HOME="$R_ENV_DIR/root/usr/lib/R"
export RHOME="$R_HOME"
export R_SHARE_DIR="$R_ENV_DIR/root/usr/share/R/share"
export R_INCLUDE_DIR="$R_ENV_DIR/root/usr/share/R/include"
export R_DOC_DIR="$R_ENV_DIR/root/usr/share/R/doc"
export R_LIBS_USER="$R_ENV_DIR/library"
export R_LIBS_SITE="$R_HOME/site-library"
export PATH="$R_ENV_DIR/bin:$R_HOME/bin:$R_ENV_DIR/root/usr/bin:$PATH"
export LD_LIBRARY_PATH="$R_HOME/lib:$R_ENV_DIR/root/usr/lib/x86_64-linux-gnu${LD_LIBRARY_PATH:+:$LD_LIBRARY_PATH}"
ACTIVATE
}

check_r() (
    source <(activation)
    "$R_HOME/bin/Rscript" --vanilla -e '
        packages <- c("jsonlite", "htmlwidgets", "DT", "renv", "Matrix")
        stopifnot(all(vapply(packages, requireNamespace, logical(1), quietly = TRUE)))
        cat(R.version.string, "\n")
    '
)

mkdir -p bin library
if [[ -x "$root/usr/lib/R/bin/Rscript" ]] && cmp -s activate.sh <(activation) && check_r; then
    printf 'To activate, run source %q\n' "$prefix/activate.sh"
    exit 0
fi

# Read the host dpkg status, but isolate APT lists, downloads and hooks.
# Proxy settings stay in the process environment and never enter the files.
mkdir -p apt/{empty,lists/partial,archives/partial}
(
    cd "$cache"
    export APT_CONFIG="$cache/apt.conf"
    export https_proxy="${https_proxy:-${HTTPS_PROXY:-}}"
    cp /var/lib/dpkg/status "$cache/status"
    cat > apt.conf <<'CONFIG'
Dir::Etc::parts "./empty";
Dir::Etc::main "-";
CONFIG
    if [[ -r /etc/apt/apt.conf.d/99-caas-apt-certificates ]]; then
        echo '#include "/etc/apt/apt.conf.d/99-caas-apt-certificates";' >> apt.conf
    fi
    echo 'deb [signed-by=/usr/share/keyrings/debian-archive-keyring.gpg] https://deb.debian.org/debian trixie main' > sources.list
    apt=(apt-get -q -o Dir::Etc::sourcelist="$cache/sources.list" -o Dir::Etc::sourceparts=-
        -o Dir::State::status="$cache/status" -o Dir::State::Lists="$cache/lists"
        -o Dir::Cache::archives="$cache/archives"
        -o Dir::Cache::pkgcache= -o Dir::Cache::srcpkgcache= -o Acquire::Languages=none
        -o Acquire::Retries=3 -o Acquire::https::Timeout=30)
    packages=(--yes --download-only --no-install-recommends --reinstall install
        r-base-core r-cran-jsonlite r-cran-htmlwidgets r-cran-dt r-cran-renv r-recommended)
    "${apt[@]}" --error-on=any update
    # Query an empty cache to get the full signed-index selection, including
    # files already downloaded. Never unpack stale or unrelated .deb files.
    "${apt[@]}" -o Dir::Cache::archives="$cache/empty" -o Acquire::ForceHash=sha256 \
        --print-uris "${packages[@]}" |
        awk '$4 ~ /^SHA256:/ && $2 ~ /^[^/]+[.]deb$/ {print substr($4, 8) "  " $2}' > selected.sha256
    "${apt[@]}" "${packages[@]}"
    cd archives
    sha256sum --check --quiet ../selected.sha256
    while read -r _ package; do
        dpkg-deb -x "$package" "$root"
    done < ../selected.sha256
)

# Debian normally installs Renviron in postinst and links the other configuration
# files into /etc/R. Relocate both launchers and their data paths into this root.
cp "$root/usr/lib/R/etc/Renviron.ucf" "$root/etc/R/Renviron"
python3 - "$root" <<'PY'
import re
import shlex
import sys
from pathlib import Path

root = Path(sys.argv[1])
for link in (root / "usr/lib/R/etc").iterdir():
    if link.is_symlink() and link.readlink().is_absolute():
        target = root / link.readlink().relative_to("/")
        if target.exists():
            link.unlink()
            link.symlink_to(target)
for name in ("usr/lib/R/bin/R", "usr/bin/R"):
    script = root / name
    # Only change assignments. The Debian multiarch probe should run only for
    # a system R_HOME_DIR, or an existing system R would override our prefix.
    script.write_text(re.sub(r"^([A-Z_]+)=(/usr/(?:lib|share)/R\S*)$",
                             lambda m: m[1] + "=" + shlex.quote(str(root) + m[2]),
                             script.read_text(), flags=re.MULTILINE))
makeconf = root / "etc/R/Makeconf"
makeconf.write_text(re.sub(r"/usr/(?:lib|share)/R", lambda m: str(root) + m[0], makeconf.read_text()))
PY

# Debian packages use relative links even for resources already supplied by
# the host and therefore omitted from the download.
for name in javascript/jquery javascript/jquery-ui common-licenses; do
    if [[ -d /usr/share/$name && ! -e "$root/usr/share/$name" ]]; then
        ln -sT "/usr/share/$name" "$root/usr/share/$name"
    fi
done
check_r
activation > activate.sh
printf 'To activate, run source %q\n' "$prefix/activate.sh"
