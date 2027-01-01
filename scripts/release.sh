#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
version=$(go run . --version)
version=${version#recv }
if ! printf '%s\n' "$version" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$'; then
  echo "Invalid release version: $version" >&2
  exit 1
fi
if [ -n "${RELEASE_TAG:-}" ] && [ "$RELEASE_TAG" != "v$version" ]; then
  echo "Tag $RELEASE_TAG does not match recv v$version" >&2
  exit 1
fi
dist=${DIST_DIR:-dist}
mkdir -p "$dist"
set --
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
# The receiver uses HTTP/1.1 over TLS. Omit the unused HTTP/2 implementation.
build() {
  CGO_ENABLED=0 go build -tags nethttpomithttp2 -trimpath -buildvcs=false -ldflags="-s -w" -o "$1" .
}
cp README.md LICENSE THIRD_PARTY_LICENSES install.sh "$tmp/"
mkdir "$tmp/skills"
cp -R skills/recv "$tmp/skills/"
for target in linux_amd64 linux_arm64 darwin_amd64 darwin_arm64; do
  echo "Building $target"
  GOOS=${target%_*} GOARCH=${target#*_} build "$tmp/recv"
  archive="recv_${version}_${target}.tar.gz"
  set -- "$@" "$archive"
  tar -czf "$dist/$archive" -C "$tmp" recv README.md LICENSE THIRD_PARTY_LICENSES install.sh skills
done
for arch in amd64 arm64; do
  echo "Building windows_$arch"
  exe="recv_${version}_windows_$arch.exe"
  GOOS=windows GOARCH=$arch build "$dist/$exe"
  set -- "$@" "$exe"
done
cp install.ps1 "$dist/"
(cd "$dist" && sha256sum "$@" > SHA256SUMS)
sed -e "s/@VERSION@/$version/" -e "/^# INSERT_CHECKSUMS$/r $dist/SHA256SUMS" -e '/^# INSERT_CHECKSUMS$/d' scripts/download.sh >"$dist/install.sh"
chmod +x "$dist/install.sh"
sh -n "$dist/install.sh"
