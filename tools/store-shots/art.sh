#!/bin/bash
# Renders Google Play's icon and feature graphic from their SVG masters into
# assets/store/play/. Needs rsvg-convert and ImageMagick.
#
# usage: tools/store-shots/art.sh
set -euo pipefail
ROOT=$(cd "$(dirname "$0")/../.." && pwd)
OUT=$ROOT/assets/store/play
ICON=$ROOT/assets/brand/app/android
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# The icon is the adaptive icon as a launcher shows it: both layers, cropped to the 72dp
# viewport of the 108dp canvas (768 px -> the centre 512). Play wants a full square, 32-bit
# PNG and applies its own mask (30% radius) and shadow, so the master has neither.
rsvg-convert -w 768 -h 768 "$ICON/ic_launcher_background.svg" -o "$tmp/bg.png"
rsvg-convert -w 768 -h 768 "$ICON/ic_launcher_foreground.svg" -o "$tmp/fg.png"
magick "$tmp/bg.png" "$tmp/fg.png" -composite -gravity center -crop 512x512+0+0 +repage \
  -strip -define png:color-type=6 -define png:bit-depth=8 "$OUT/icon-512.png"

# The feature graphic: 1024x500, 24-bit PNG with no alpha
rsvg-convert -w 1024 -h 500 "$OUT/feature-1024x500.svg" -o "$tmp/feature.png"
magick "$tmp/feature.png" -background '#F6F2FF' -alpha remove -alpha off -strip \
  -define png:color-type=2 "$OUT/feature-1024x500.png"

echo "$OUT/icon-512.png"
echo "$OUT/feature-1024x500.png"
