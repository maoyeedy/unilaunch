#!/usr/bin/env bash
# Build the unilaunch release archives and checksums.txt.
#
# Usage: scripts/release.sh <version-tag> <outdir>
#   version-tag  release tag such as v0.1.0; must start with "v"
#   outdir       directory that receives the archives and checksums.txt
#
# Archives are named unilaunch_<version>_<os>_<arch>.zip (windows) or .tar.gz
# (darwin, linux) and each holds the binary, README.md and LICENSE.
set -euo pipefail

if [[ $# -ne 2 ]]; then
  echo "usage: scripts/release.sh <version> <outdir>" >&2
  exit 2
fi

tag="$1"
outdir="$2"
case "$tag" in
  v*) ;;
  *)
    echo "error: version '$tag' must start with 'v' (for example v0.1.0)" >&2
    exit 2
    ;;
esac

# --version prints the tag without its leading v.
version="${tag#v}"
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"
mkdir -p "$outdir"
outdir="$(cd "$outdir" && pwd)"

platforms=(
  "windows amd64 zip"
  "windows arm64 zip"
  "darwin amd64 tar.gz"
  "darwin arm64 tar.gz"
  "linux amd64 tar.gz"
  "linux arm64 tar.gz"
)

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

archives=()
for entry in "${platforms[@]}"; do
  read -r goos goarch format <<< "$entry"
  name="unilaunch_${version}_${goos}_${goarch}"
  exe="unilaunch"
  if [[ "$goos" == "windows" ]]; then
    exe="unilaunch.exe"
  fi
  stage="$work/$name"
  mkdir -p "$stage"
  echo "building ${goos}/${goarch}"
  GOOS="$goos" GOARCH="$goarch" CGO_ENABLED=0 \
    go build -trimpath -ldflags "-s -w -X github.com/maoyeedy/unilaunch/internal/cli.Version=${version}" \
    -o "$stage/$exe" ./cmd/unilaunch
  cp "$root/README.md" "$root/LICENSE" "$stage/"
  case "$format" in
    zip)
      (cd "$stage" && zip -q -X "$outdir/$name.zip" "$exe" README.md LICENSE)
      archives+=("$name.zip")
      ;;
    tar.gz)
      tar -czf "$outdir/$name.tar.gz" -C "$stage" "$exe" README.md LICENSE
      archives+=("$name.tar.gz")
      ;;
  esac
done

(cd "$outdir" && sha256sum "${archives[@]}" > checksums.txt)
cat "$outdir/checksums.txt"
