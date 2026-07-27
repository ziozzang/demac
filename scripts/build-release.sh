#!/usr/bin/env bash
set -euo pipefail

if [[ $# -ne 1 ]]; then
  echo "usage: $0 VERSION" >&2
  exit 1
fi

version="$1"
dist_dir="dist"

rm -rf "$dist_dir"
mkdir -p "$dist_dir"

for goos in darwin linux windows; do
  for arch in arm64 amd64; do
    asset_arch="$arch"
    ext=""
    if [[ "$arch" == "amd64" ]]; then
      asset_arch="x86_64"
    fi
    if [[ "$goos" == "windows" ]]; then
      ext=".exe"
    fi

    CGO_ENABLED=0 GOOS="$goos" GOARCH="$arch" \
      go build -ldflags "-X main.version=$version" \
      -o "$dist_dir/demac_${version}_${goos}_${asset_arch}${ext}" .
  done
done

(
  cd "$dist_dir"
  shasum -a 256 demac_* > SHA256SUMS
)
