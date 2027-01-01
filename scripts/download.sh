#!/bin/sh
# Release template. The build inserts the version and checksums below.
set -eu

install_recv() (
    case "$(uname -s)" in
        MINGW*|MSYS*|CYGWIN*|Windows*|UWIN*)
            echo "recv for Windows has not been released yet. You can still send files from your browser." >&2
            exit 1 ;;
        Linux) os=linux ;;
        Darwin) os=darwin ;;
        *) echo "recv requires Linux or macOS." >&2; exit 1 ;;
    esac
    case "$(uname -m)" in
        x86_64|amd64) arch=amd64 ;;
        aarch64|arm64) arch=arm64 ;;
        *) echo "Unsupported processor." >&2; exit 1 ;;
    esac
    version='@VERSION@'
    archive="recv_${version}_${os}_${arch}.tar.gz"
    base="https://github.com/Arjunsharmahehe/recv/releases/download/v$version"
    tmp=$(mktemp -d)
    trap 'rm -rf "$tmp"' EXIT
    trap 'exit 1' INT TERM HUP
    echo "Downloading recv $version for $os/$arch"
    curl --proto '=https' --proto-redir '=https' -fsSL "$base/$archive" -o "$tmp/$archive"
    expected=$(awk -v name="$archive" '$2 == name { print $1 }' <<'CHECKSUMS'
# INSERT_CHECKSUMS
CHECKSUMS
    )
    if command -v sha256sum >/dev/null; then
        digest=$(sha256sum "$tmp/$archive")
    else
        digest=$(shasum -a 256 "$tmp/$archive")
    fi
    if [ -z "$expected" ] || [ "${digest%% *}" != "$expected" ]; then
        echo "Checksum mismatch. Installation stopped." >&2
        exit 1
    fi
    tar -xzf "$tmp/$archive" -C "$tmp"
    sh "$tmp/install.sh"
)

install_recv
