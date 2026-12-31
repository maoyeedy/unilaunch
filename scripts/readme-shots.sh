#!/usr/bin/env bash
# Regenerate the README screenshots in docs/assets from the made-up projects.
#
# VHS draws text with colored edges. Capturing at twice the size and scaling
# down averages them out (same method as gh-extensions' readme-shots.sh).
set -eu
cd "$(dirname "${BASH_SOURCE[0]}")/.."

for tool in magick oxipng; do
  command -v "$tool" >/dev/null || { echo "readme-shots: $tool not on PATH" >&2; exit 1; }
done

out=docs/assets
tmp=$(mktemp -d)
case $(uname -s) in MINGW* | MSYS* | CYGWIN*) tmp=$(cygpath -m "$tmp") ;; esac
trap 'rm -rf "$tmp"' EXIT

for shot in main-latte main-mocha menu-latte narrow-latte pick-latte; do
  bun scripts/capture/run.ts --scene "${shot%-*}" --theme "${shot##*-}" --scale 2 --out "$tmp" >/dev/null
  # No dithering: it speckles flat areas.
  magick "$tmp/$shot.png" -filter Lanczos -resize 75% +dither -colors 256 "$out/$shot.png"
  oxipng -q -o max --strip safe "$out/$shot.png"
  echo "ok: $out/$shot.png"
done
