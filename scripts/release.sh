#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
version=$(go run . --version | cut -d ' ' -f 2)
mkdir -p dist
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cp README.md LICENSE THIRD_PARTY_LICENSES install.sh "$tmp/"
cp -R skills "$tmp/"
for target in linux_amd64 linux_arm64 darwin_amd64 darwin_arm64; do
  echo "Building $target"
  CGO_ENABLED=0 GOOS=${target%_*} GOARCH=${target#*_} go build -trimpath -buildvcs=false -ldflags="-s -w" -o "$tmp/recv" .
  tar -czf "dist/recv_${version}_${target}.tar.gz" -C "$tmp" recv README.md LICENSE THIRD_PARTY_LICENSES install.sh skills
done
cd dist
sha256sum recv_"${version}"_*.tar.gz > SHA256SUMS
