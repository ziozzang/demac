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

for arch in arm64 amd64; do
  asset_arch="$arch"
  if [[ "$arch" == "amd64" ]]; then
    asset_arch="x86_64"
  fi

  CGO_ENABLED=1 GOOS=darwin GOARCH="$arch" \
    go build -ldflags "-X main.version=$version" \
    -o "$dist_dir/demac_${version}_darwin_${asset_arch}" .
done

(
  cd "$dist_dir"
  shasum -a 256 demac_* > SHA256SUMS
)
