#!/usr/bin/env bash
# Crops the showcase screenshots from the 2000 px originals and writes WebP
# derivatives at 1000 and 600 px wide. See README.md ("Screenshots").
#
# usage: build/crop-screenshots.sh [--allow-empty] ORIGINALS_DIR OUT_DIR
#   --allow-empty: a run with nothing to crop is fine (a partial retake of
#   shots that have no crop), instead of the error an empty or wrong dir gets
set -euo pipefail

ALLOW_EMPTY=0
if [ "${1:-}" = --allow-empty ]; then
  ALLOW_EMPTY=1
  shift
fi
SRC=$1
OUT=$2
mkdir -p "$OUT"
PAD=56 # transparent margin around the window, for the shadow
WINDOW_RADIUS=9
CARD_RADIUS=24 # the app's panels, measured on the 2000 px originals
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT
made=0 # crops written, so an empty or wrong SRC fails

# crop NAME THEME ORIGINAL WxH+X+Y RADIUS (roundrectangle takes the corner ellipse's diameter)
# A panel's geometry is its 1 px border box, so no window background is left around it.
crop() {
  local name=$1 theme=$2 original=$3 geo=$4 radius=$5
  local w=${geo%%x*}
  local rest=${geo#*x}
  local h=${rest%%+*}
  local base="$TMP/$name-$theme"
  # a shot that wasn't retaken (SHOTS in capture-all.sh) keeps its crop as it is
  if [ ! -f "$SRC/$original" ]; then
    echo "skipping $name-$theme: $original is not in $SRC" >&2
    return 0
  fi

  magick "$SRC/$original" -crop "$geo" +repage "$base-crop.png"
  magick -size "${w}x${h}" xc:none -fill white \
    -draw "roundrectangle 0,0 $((w - 1)),$((h - 1)) $((radius * 2)) $((radius * 2))" "$base-mask.png"
  magick "$base-crop.png" "$base-mask.png" -alpha set -compose DstIn -composite -compose over \
    -background none -gravity center -extent "$((w + 2 * PAD))x$((h + 2 * PAD))" \
    \( +clone -background black -shadow 45x14+0+10 \) +swap \
    -background none -compose over -layers merge +repage "$base.png"

  for width in 1000 600; do
    magick "$base.png" -filter Lanczos -resize "${width}x" -strip \
      -define webp:method=6 -quality 85 "$OUT/$name-$theme-$width.webp"
  done
  made=$((made + 1))
}

# The panel geometry assumes the 340 px sidebar at the 915 px capture width.
for theme in light dark; do
  crop language-selector "$theme" "03-language-selector-$theme.png" 740x960+85+56 $WINDOW_RADIUS
  crop chapter-list "$theme" "04-downloading-$theme.png" 1062x787+117+405 $CARD_RADIUS
  crop finished-run "$theme" "05-done-$theme.png" 680x787+1203+405 $CARD_RADIUS
  crop volumes "$theme" "07-volumes-$theme.png" 1062x787+117+405 $CARD_RADIUS
  crop parts "$theme" "08-parts-$theme.png" 1062x787+117+405 $CARD_RADIUS
  crop skip-existing "$theme" "14-skip-existing-$theme.png" 680x787+1203+405 $CARD_RADIUS
  # the Library view has no source bar under its header, so its panels start higher and are taller
  crop library-list "$theme" "15-library-$theme.png" 1062x834+117+358 $CARD_RADIUS
  crop library-update "$theme" "17-library-updating-$theme.png" 680x834+1203+358 $CARD_RADIUS
done

if [ "$made" -eq 0 ] && [ "$ALLOW_EMPTY" -eq 0 ]; then
  echo "no crop made: none of the originals are in $SRC" >&2
  exit 1
fi
